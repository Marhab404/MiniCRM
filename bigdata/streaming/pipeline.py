from __future__ import annotations

import argparse
import json
import logging
import os
import signal
import sys
from typing import Any, Dict, List, Optional, Tuple

from pyspark.sql import DataFrame, SparkSession, functions as F
from pyspark.sql.streaming import StreamingQuery

try:
    from bigdata.streaming.schema import SOURCE_HEADER_EXPR, get_activity_event_schema
except ImportError:
    from schema import SOURCE_HEADER_EXPR, get_activity_event_schema  # type: ignore[no-redef]

logger = logging.getLogger("minicrm.streaming")


def detect_connector_packages() -> str:
    """Select Spark Kafka and Hadoop AWS connector coordinates matching the active Spark runtime."""
    override = os.getenv("SPARK_STREAMING_PACKAGES", "").strip()
    if override:
        return override

    release_paths = (
        os.path.join(os.getenv("SPARK_HOME", "/opt/spark"), "RELEASE"),
        "/opt/spark/RELEASE",
        "/usr/local/spark/RELEASE",
    )
    release_text = ""
    for rp in release_paths:
        if os.path.exists(rp):
            with open(rp, "r", encoding="utf-8") as fh:
                release_text = fh.read()
            break

    if "Spark 4.3.0" in release_text:
        return "org.apache.spark:spark-sql-kafka-0-10_2.13:4.3.0,org.apache.hadoop:hadoop-aws:3.5.0"
    return "org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4"


def create_streaming_spark_session(
    master: str,
    app_name: str,
    *,
    minio_endpoint: Optional[str] = None,
    minio_access_key: Optional[str] = None,
    minio_secret_key: Optional[str] = None,
) -> SparkSession:
    """Create a SparkSession configured with Kafka Structured Streaming and MinIO S3A support."""
    endpoint = minio_endpoint or os.getenv("MINIO_ENDPOINT", "http://minio:9000")
    access_key = minio_access_key or os.getenv("MINIO_ACCESS_KEY", "minicrm")
    secret_key = minio_secret_key or os.getenv("MINIO_SECRET_KEY", "minicrm123")
    path_style = os.getenv("S3_PATH_STYLE_ACCESS", "true")
    packages = detect_connector_packages()

    spark = (
        SparkSession.builder.master(master)
        .appName(app_name)
        .config("spark.jars.packages", packages)
        .config("spark.jars.ivy", os.getenv("SPARK_IVY_DIR", "/tmp/.ivy2"))
        .config("spark.sql.shuffle.partitions", os.getenv("STREAM_SHUFFLE_PARTITIONS", "4"))
        .config("spark.hadoop.fs.s3a.endpoint", endpoint)
        .config("spark.hadoop.fs.s3a.access.key", access_key)
        .config("spark.hadoop.fs.s3a.secret.key", secret_key)
        .config("spark.hadoop.fs.s3a.path.style.access", path_style)
        .config("spark.hadoop.fs.s3a.connection.ssl.enabled", "false")
        .config("spark.hadoop.fs.s3a.impl", "org.apache.hadoop.fs.s3a.S3AFileSystem")
        .getOrCreate()
    )
    spark.sparkContext.setLogLevel("WARN")
    schema_file = os.path.join(os.path.dirname(os.path.abspath(__file__)), "schema.py")
    if os.path.exists(schema_file):
        spark.sparkContext.addPyFile(schema_file)
    return spark


def transform_kafka_stream(
    raw_kafka_df: DataFrame,
    *,
    watermark_delay: str = "10 minutes",
) -> DataFrame:
    """Parse Kafka records with explicit CRM-8 schema, provenance metadata, and watermark."""
    schema = get_activity_event_schema()
    has_headers = "headers" in raw_kafka_df.columns
    source_col = F.expr(SOURCE_HEADER_EXPR) if has_headers else F.lit("UNKNOWN")

    with_raw = (
        raw_kafka_df.withColumn("raw_value", F.col("value").cast("string"))
        .withColumn("kafka_key", F.col("key").cast("string"))
        .withColumn("event_source", source_col)
        .withColumn("parsed", F.from_json(F.col("raw_value"), schema))
    )

    projected = with_raw.select(
        F.col("parsed.event_id").alias("event_id"),
        F.col("parsed.tenant_id").alias("tenant_id"),
        F.col("parsed.user_id").alias("user_id"),
        F.col("parsed.role_id").alias("role_id"),
        F.col("parsed.resource_id").alias("resource_id"),
        F.col("parsed.resource_type").alias("resource_type"),
        F.col("parsed.action").alias("action"),
        F.col("parsed.status").alias("status"),
        F.col("parsed.error_code").alias("error_code"),
        F.col("parsed.duration_ms").alias("duration_ms"),
        F.col("parsed.event_time").alias("event_time"),
        F.col("parsed").isNotNull().alias("is_valid_payload"),
        F.col("event_source"),
        F.col("topic").alias("kafka_topic"),
        F.col("partition").alias("kafka_partition"),
        F.col("offset").alias("kafka_offset"),
        F.col("timestamp").alias("kafka_timestamp"),
        F.col("kafka_key"),
        F.col("raw_value"),
    )

    # Derive event-time cleanly (falling back to broker timestamp if corrupt JSON lacks event_time).
    with_time = (
        projected.withColumn("parsed_ts", F.expr("try_to_timestamp(event_time)"))
        .withColumn("is_valid_payload", F.col("is_valid_payload") & F.col("parsed_ts").isNotNull())
        .withColumn("event_timestamp", F.coalesce(F.col("parsed_ts"), F.col("kafka_timestamp")))
        .withColumn("ingest_date", F.to_date(F.col("event_timestamp")))
        .withColumn("ingest_time", F.current_timestamp())
        .drop("parsed_ts")
    )

    if with_time.isStreaming:
        return with_time.withWatermark("event_timestamp", watermark_delay)
    return with_time


def read_kafka_stream(
    spark: SparkSession,
    *,
    bootstrap_servers: str,
    topic: str,
    starting_offsets: str = "earliest",
) -> DataFrame:
    """Open Structured Streaming source DataFrame from Apache Kafka with headers enabled."""
    return (
        spark.readStream.format("kafka")
        .option("kafka.bootstrap.servers", bootstrap_servers)
        .option("subscribe", topic)
        .option("startingOffsets", starting_offsets)
        .option("includeHeaders", "true")
        .option("failOnDataLoss", "false")
        .load()
    )


def _apply_trigger(writer: Any, trigger_mode: str, trigger_interval: str) -> Any:
    if trigger_mode == "available_now":
        return writer.trigger(availableNow=True)
    return writer.trigger(processingTime=trigger_interval)


def start_streaming_queries(
    spark: SparkSession,
    *,
    bootstrap_servers: str,
    topic: str,
    bronze_output_path: str,
    bronze_checkpoint_path: str,
    console_checkpoint_path: str,
    starting_offsets: str = "earliest",
    watermark_delay: str = "10 minutes",
    trigger_mode: str = "processing_time",
    trigger_interval: str = "5 seconds",
    enable_console: bool = True,
) -> Tuple[StreamingQuery, Optional[StreamingQuery]]:
    """Launch independent Bronze MinIO JSON and Console Structured Streaming sinks."""
    raw_df = read_kafka_stream(
        spark,
        bootstrap_servers=bootstrap_servers,
        topic=topic,
        starting_offsets=starting_offsets,
    )
    bronze_df = transform_kafka_stream(raw_df, watermark_delay=watermark_delay)

    bronze_writer = (
        bronze_df.writeStream.queryName("minicrm_bronze_json")
        .outputMode("append")
        .format("json")
        .partitionBy("event_source", "ingest_date")
        .option("path", bronze_output_path)
        .option("checkpointLocation", bronze_checkpoint_path)
    )
    bronze_query = _apply_trigger(bronze_writer, trigger_mode, trigger_interval).start()

    console_query: Optional[StreamingQuery] = None
    if enable_console:
        console_df = bronze_df.select(
            "event_source",
            "kafka_partition",
            "kafka_offset",
            "tenant_id",
            "action",
            "status",
            "duration_ms",
            "event_timestamp",
        )
        console_writer = (
            console_df.writeStream.queryName("minicrm_console")
            .outputMode("append")
            .format("console")
            .option("truncate", "false")
            .option("numRows", "10")
            .option("checkpointLocation", console_checkpoint_path)
        )
        console_query = _apply_trigger(console_writer, trigger_mode, trigger_interval).start()

    return bronze_query, console_query


def summarize_query_progress(query: StreamingQuery) -> Dict[str, Any]:
    """Summarize throughput, batch duration, watermark, and Kafka offset progress from recentProgress."""
    progresses = list(query.recentProgress or [])
    total_rows = 0
    batch_durations: List[int] = []
    input_rates: List[float] = []
    processed_rates: List[float] = []
    watermarks: List[str] = []
    latest_end_offsets: Any = None

    for item in progresses:
        total_rows += int(item.get("numInputRows", 0) or 0)
        durations = item.get("durationMs", {}) or {}
        if "triggerExecution" in durations:
            batch_durations.append(int(durations["triggerExecution"]))
        in_rps = item.get("inputRowsPerSecond")
        proc_rps = item.get("processedRowsPerSecond")
        if in_rps is not None:
            input_rates.append(float(in_rps))
        if proc_rps is not None:
            processed_rates.append(float(proc_rps))
        ev_time = item.get("eventTime", {}) or {}
        if ev_time.get("watermark"):
            watermarks.append(str(ev_time["watermark"]))
        sources = item.get("sources", []) or []
        if sources:
            latest_end_offsets = sources[0].get("endOffset")

    return {
        "query_name": query.name,
        "batches_observed": len(progresses),
        "total_input_rows": total_rows,
        "batch_durations_ms": batch_durations,
        "avg_input_rows_per_sec": round(sum(input_rates) / len(input_rates), 2) if input_rates else 0.0,
        "avg_processed_rows_per_sec": (
            round(sum(processed_rates) / len(processed_rates), 2) if processed_rates else 0.0
        ),
        "latest_watermark": watermarks[-1] if watermarks else None,
        "latest_end_offsets": latest_end_offsets,
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="minicrm-structured-streaming",
        description="MiniCRM Kafka -> Spark Structured Streaming Bronze ingestion pipeline.",
    )
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("STREAM_APP_NAME", "MiniCRM-Structured-Streaming"))
    p.add_argument("--brokers", default=os.getenv("KAFKA_BOOTSTRAP_SERVERS", "kafka:9092"))
    p.add_argument("--topic", default=os.getenv("KAFKA_TOPIC", "saas_events"))
    p.add_argument("--starting-offsets", default=os.getenv("KAFKA_STARTING_OFFSETS", "earliest"))
    p.add_argument("--watermark", default=os.getenv("STREAM_WATERMARK_DELAY", "10 minutes"))
    p.add_argument("--trigger-interval", default=os.getenv("STREAM_TRIGGER_INTERVAL", "5 seconds"))
    p.add_argument(
        "--available-now",
        action="store_true",
        help="Process all currently available Kafka offsets cleanly then stop.",
    )
    p.add_argument("--bronze-output", default=os.getenv("BRONZE_OUTPUT_PATH", "s3a://minicrm-datalake/bronze/saas_events"))
    p.add_argument(
        "--bronze-checkpoint",
        default=os.getenv("BRONZE_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/bronze/saas_events"),
    )
    p.add_argument(
        "--console-checkpoint",
        default=os.getenv("CONSOLE_CHECKPOINT_PATH", "/tmp/minicrm-checkpoints/console"),
    )
    p.add_argument("--no-console", action="store_true", help="Disable independent console sink.")
    p.add_argument("--timeout", type=int, default=0, help="Optional run timeout in seconds (0 = until signal).")
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)

    spark = create_streaming_spark_session(args.master, args.app_name)
    trigger_mode = "available_now" if args.available_now else "processing_time"
    bronze_q: Optional[StreamingQuery] = None
    console_q: Optional[StreamingQuery] = None

    def _stop_queries(_signum: Optional[int] = None, _frame: Any = None) -> None:
        for q in (bronze_q, console_q):
            if q is not None and q.isActive:
                q.stop()

    signal.signal(signal.SIGINT, _stop_queries)
    signal.signal(signal.SIGTERM, _stop_queries)

    try:
        bronze_q, console_q = start_streaming_queries(
            spark,
            bootstrap_servers=args.brokers,
            topic=args.topic,
            bronze_output_path=args.bronze_output,
            bronze_checkpoint_path=args.bronze_checkpoint,
            console_checkpoint_path=args.console_checkpoint,
            starting_offsets=args.starting_offsets,
            watermark_delay=args.watermark,
            trigger_mode=trigger_mode,
            trigger_interval=args.trigger_interval,
            enable_console=not args.no_console,
        )

        if args.available_now:
            bronze_q.awaitTermination()
            if console_q is not None:
                console_q.awaitTermination()
        elif args.timeout > 0:
            bronze_q.awaitTermination(timeout=args.timeout)
            _stop_queries()
        else:
            spark.streams.awaitAnyTermination()

        telemetry = {
            "bronze": summarize_query_progress(bronze_q),
            "console": summarize_query_progress(console_q) if console_q is not None else None,
        }
        print(json.dumps(telemetry, indent=2))
    finally:
        _stop_queries()
        spark.stop()

    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
