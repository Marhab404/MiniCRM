from __future__ import annotations

import argparse
import json
import logging
import os
from pathlib import Path
import signal
import sys
from typing import Any, Dict, List, Optional, Tuple

from pyspark.sql import DataFrame, SparkSession, functions as F
from pyspark.sql.streaming import StreamingQuery

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from bigdata.common import SOURCE_HEADER_EXPR, create_spark_session, get_activity_event_schema

logger = logging.getLogger("minicrm.part4_streaming")


def create_streaming_spark_session(master: str, app_name: str, **kwargs: Any) -> SparkSession:
    return create_spark_session(
        master,
        app_name,
        kind="streaming",
        shuffle_partitions=int(os.getenv("STREAM_SHUFFLE_PARTITIONS", "4")),
        **kwargs,
    )


def apply_trigger(writer: Any, trigger_mode: str, trigger_interval: str) -> Any:
    return writer.trigger(availableNow=True) if trigger_mode == "available_now" else writer.trigger(processingTime=trigger_interval)


def read_kafka_stream(spark: SparkSession, *, bootstrap_servers: str, topic: str, starting_offsets: str = "earliest") -> DataFrame:
    return (
        spark.readStream.format("kafka")
        .option("kafka.bootstrap.servers", bootstrap_servers)
        .option("subscribe", topic)
        .option("startingOffsets", starting_offsets)
        .option("includeHeaders", "true")
        .option("failOnDataLoss", "false")
        .load()
    )


def transform_kafka_stream(raw_kafka_df: DataFrame, *, watermark_delay: str = "10 minutes") -> DataFrame:
    """Parse Kafka JSON payloads with explicit ActivityEvent schema, provenance headers, and watermark."""
    source_col = F.expr(SOURCE_HEADER_EXPR) if "headers" in raw_kafka_df.columns else F.lit("UNKNOWN")
    projected = (
        raw_kafka_df.withColumn("raw_value", F.col("value").cast("string"))
        .withColumn("kafka_key", F.col("key").cast("string"))
        .withColumn("event_source", source_col)
        .withColumn("parsed", F.from_json(F.col("raw_value"), get_activity_event_schema()))
        .select(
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
        .withColumn("parsed_ts", F.expr("try_to_timestamp(event_time)"))
        .withColumn("is_valid_payload", F.col("is_valid_payload") & F.col("parsed_ts").isNotNull())
        .withColumn("event_timestamp", F.coalesce(F.col("parsed_ts"), F.col("kafka_timestamp")))
        .withColumn("ingest_date", F.to_date(F.col("event_timestamp")))
        .withColumn("ingest_time", F.current_timestamp())
        .drop("parsed_ts")
    )
    return projected.withWatermark("event_timestamp", watermark_delay) if projected.isStreaming else projected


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
    """Start Raw Bronze JSON sink (MinIO) and optional Console debug sink from Kafka."""
    raw_df = read_kafka_stream(spark, bootstrap_servers=bootstrap_servers, topic=topic, starting_offsets=starting_offsets)
    bronze_df = transform_kafka_stream(raw_df, watermark_delay=watermark_delay)

    bronze_writer = (
        bronze_df.writeStream.queryName("minicrm_bronze_json")
        .outputMode("append")
        .format("json")
        .partitionBy("event_source", "ingest_date")
        .option("path", bronze_output_path)
        .option("checkpointLocation", bronze_checkpoint_path)
    )
    bronze_query = apply_trigger(bronze_writer, trigger_mode, trigger_interval).start()

    console_query: Optional[StreamingQuery] = None
    if enable_console:
        console_writer = (
            bronze_df.select(
                "event_source", "kafka_partition", "kafka_offset", "tenant_id", "action", "status", "duration_ms", "event_timestamp"
            )
            .writeStream.queryName("minicrm_console")
            .outputMode("append")
            .format("console")
            .option("truncate", "false")
            .option("numRows", "10")
            .option("checkpointLocation", console_checkpoint_path)
        )
        console_query = apply_trigger(console_writer, trigger_mode, trigger_interval).start()
    return bronze_query, console_query


def summarize_query_progress(query: StreamingQuery) -> Dict[str, Any]:
    """Summarize throughput, batch duration, watermark, and Kafka offset progress from recentProgress."""
    progresses = list(query.recentProgress or [])
    non_empty = [p for p in progresses if p.get("numInputRows", 0) > 0]
    total_rows = sum(int(p.get("numInputRows", 0)) for p in progresses)
    rates = [float(p.get("inputRowsPerSecond", 0.0) or 0.0) for p in non_empty]
    durations = [int((p.get("durationMs") or {}).get("triggerExecution", 0)) for p in non_empty]
    last_prog = progresses[-1] if progresses else {}
    sources = last_prog.get("sources") or []
    return {
        "query_name": query.name,
        "micro_batches": len(progresses),
        "non_empty_batches": len(non_empty),
        "total_input_rows": total_rows,
        "avg_input_rows_per_sec": round(sum(rates) / len(rates), 2) if rates else 0.0,
        "avg_batch_duration_ms": round(sum(durations) / len(durations), 2) if durations else 0.0,
        "latest_watermark": (last_prog.get("eventTime") or {}).get("watermark"),
        "latest_end_offsets": sources[-1].get("endOffset") if sources else None,
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="minicrm-part4-streaming", description="Part 4: Kafka -> Raw Bronze + Console Structured Streaming.")
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("STREAM_APP_NAME", "MiniCRM-Part4-Kafka-Streaming"))
    p.add_argument("--brokers", default=os.getenv("KAFKA_BOOTSTRAP_SERVERS", "kafka:9092"))
    p.add_argument("--topic", default=os.getenv("KAFKA_TOPIC", "saas_events"))
    p.add_argument("--starting-offsets", default=os.getenv("KAFKA_STARTING_OFFSETS", "earliest"))
    p.add_argument("--bronze-output", default=os.getenv("BRONZE_OUTPUT_PATH", "s3a://minicrm-datalake/bronze/saas_events"))
    p.add_argument("--bronze-checkpoint", default=os.getenv("BRONZE_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/bronze/saas_events"))
    p.add_argument("--console-checkpoint", default=os.getenv("CONSOLE_CHECKPOINT_PATH", "/tmp/minicrm-checkpoints/console"))
    p.add_argument("--watermark", default=os.getenv("STREAM_WATERMARK_DELAY", "10 minutes"))
    p.add_argument("--trigger-interval", default=os.getenv("STREAM_TRIGGER_INTERVAL", "5 seconds"))
    p.add_argument("--available-now", action="store_true")
    p.add_argument("--no-console", action="store_true")
    p.add_argument("--timeout", type=int, default=0)
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    spark = create_streaming_spark_session(args.master, args.app_name)
    trigger_mode = "available_now" if args.available_now else "processing_time"
    bronze_q = console_q = None

    def _stop(*_args: Any) -> None:
        for q in (bronze_q, console_q):
            if q is not None and q.isActive:
                q.stop()

    signal.signal(signal.SIGINT, _stop)
    signal.signal(signal.SIGTERM, _stop)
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
            _stop()
        else:
            spark.streams.awaitAnyTermination()
        print(json.dumps(summarize_query_progress(bronze_q), indent=2))
    finally:
        _stop()
        spark.stop()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
