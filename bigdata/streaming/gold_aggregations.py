from __future__ import annotations

import argparse
import json
import logging
import os
import signal
import sys
import threading
from typing import Any, Dict, List, Optional, Tuple

from pyspark.sql import DataFrame, SparkSession, functions as F
from pyspark.sql.streaming import StreamingQuery

try:
    from bigdata.streaming.pipeline import _apply_trigger, summarize_query_progress
    from bigdata.streaming.schema import get_silver_read_schema
except ImportError:
    from pipeline import _apply_trigger, summarize_query_progress  # type: ignore[no-redef]
    from schema import get_silver_read_schema  # type: ignore[no-redef]

logger = logging.getLogger("minicrm.streaming.gold")

GOLD_WINDOW_TYPES = ("tumbling_10m", "sliding_10m_5m", "session_5m")
_DELTA_WRITE_LOCK = threading.Lock()


def detect_gold_connector_packages() -> str:
    """Return Kafka, Hadoop AWS S3A, and Delta Lake Maven coordinates matching active Spark."""
    override = os.getenv("SPARK_GOLD_PACKAGES", "").strip()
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
        return (
            "org.apache.spark:spark-sql-kafka-0-10_2.13:4.3.0,"
            "org.apache.hadoop:hadoop-aws:3.5.0,"
            "io.delta:delta-spark_2.13:4.3.1"
        )
    return (
        "org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,"
        "org.apache.hadoop:hadoop-aws:3.3.4,"
        "io.delta:delta-spark_2.12:3.3.3"
    )


def create_gold_spark_session(
    master: str,
    app_name: str,
    *,
    minio_endpoint: Optional[str] = None,
    minio_access_key: Optional[str] = None,
    minio_secret_key: Optional[str] = None,
) -> SparkSession:
    """Create a SparkSession configured for MinIO S3A, Kafka, and Delta Lake ACID tables."""
    endpoint = minio_endpoint or os.getenv("MINIO_ENDPOINT", "http://minio:9000")
    access_key = minio_access_key or os.getenv("MINIO_ACCESS_KEY", "minicrm")
    secret_key = minio_secret_key or os.getenv("MINIO_SECRET_KEY", "minicrm123")
    path_style = os.getenv("S3_PATH_STYLE_ACCESS", "true")
    packages = detect_gold_connector_packages()

    spark = (
        SparkSession.builder.master(master)
        .appName(app_name)
        .config("spark.jars.packages", packages)
        .config("spark.jars.ivy", os.getenv("SPARK_IVY_DIR", "/tmp/.ivy2"))
        .config("spark.sql.shuffle.partitions", os.getenv("STREAM_SHUFFLE_PARTITIONS", "4"))
        .config("spark.sql.extensions", "io.delta.sql.DeltaSparkSessionExtension")
        .config("spark.sql.catalog.spark_catalog", "org.apache.spark.sql.delta.catalog.DeltaCatalog")
        .config("spark.delta.logStore.s3a.impl", "io.delta.storage.S3SingleDriverLogStore")
        .config("spark.hadoop.fs.s3a.endpoint", endpoint)
        .config("spark.hadoop.fs.s3a.access.key", access_key)
        .config("spark.hadoop.fs.s3a.secret.key", secret_key)
        .config("spark.hadoop.fs.s3a.path.style.access", path_style)
        .config("spark.hadoop.fs.s3a.connection.ssl.enabled", "false")
        .config("spark.hadoop.fs.s3a.impl", "org.apache.hadoop.fs.s3a.S3AFileSystem")
        .getOrCreate()
    )
    spark.sparkContext.setLogLevel("WARN")
    for fname in ("schema.py", "pipeline.py", "bronze_to_silver.py", "gold_aggregations.py"):
        fpath = os.path.join(os.path.dirname(os.path.abspath(__file__)), fname)
        if os.path.exists(fpath):
            spark.sparkContext.addPyFile(fpath)
    return spark


def read_silver_stream(
    spark: SparkSession,
    *,
    silver_path: str,
    max_files_per_trigger: int = 100,
) -> DataFrame:
    """Incrementally read validated and deduplicated CRM-17 Silver Parquet partitions."""
    return (
        spark.readStream.format("parquet")
        .schema(get_silver_read_schema())
        .option("basePath", silver_path)
        .option("pathGlobFilter", "*.parquet")
        .option("maxFilesPerTrigger", str(max_files_per_trigger))
        .load(silver_path)
    )


def build_windowed_kpi_dataframe(
    silver_df: DataFrame,
    *,
    window_type: str,
    watermark_delay: str = "10 minutes",
) -> DataFrame:
    """Aggregate Silver events into Gold analytical KPIs across tumbling, sliding, or session windows."""
    if window_type not in GOLD_WINDOW_TYPES:
        raise ValueError(f"Unsupported window_type {window_type!r}; expected one of {GOLD_WINDOW_TYPES}")

    if window_type == "tumbling_10m":
        window_expr = F.window(F.col("event_timestamp"), "10 minutes")
    elif window_type == "sliding_10m_5m":
        window_expr = F.window(F.col("event_timestamp"), "10 minutes", "5 minutes")
    else:
        window_expr = F.session_window(F.col("event_timestamp"), "5 minutes")

    watermarked_df = (
        silver_df.withWatermark("event_timestamp", watermark_delay)
        if silver_df.isStreaming
        else silver_df
    )

    agg_df = (
        watermarked_df.groupBy(F.col("source"), F.col("tenant_id"), window_expr.alias("win"))
        .agg(
            F.count("*").cast("long").alias("event_count"),
            F.sum(F.when(F.col("status") == "SUCCESS", 1).otherwise(0)).cast("long").alias("success_count"),
            F.sum(F.when(F.col("status") == "FAILURE", 1).otherwise(0)).cast("long").alias("failure_count"),
            F.sum(F.when(F.col("status") == "DENIED", 1).otherwise(0)).cast("long").alias("denied_count"),
            F.round(F.avg("duration_ms"), 2).cast("double").alias("avg_duration_ms"),
            F.approx_count_distinct("user_id", rsd=0.01).cast("long").alias("active_users"),
        )
        .withColumn("window_type", F.lit(window_type))
        .withColumn("window_start", F.col("win.start"))
        .withColumn("window_end", F.col("win.end"))
        .drop("win")
        .withColumn("event_date", F.to_date(F.col("window_start")))
        .withColumn(
            "success_rate_pct",
            F.round(F.col("success_count") * F.lit(100.0) / F.col("event_count"), 2).cast("double"),
        )
        .withColumn(
            "error_rate_pct",
            F.round(
                (F.col("failure_count") + F.col("denied_count")) * F.lit(100.0) / F.col("event_count"),
                2,
            ).cast("double"),
        )
        .withColumn(
            "throughput_events_per_sec",
            F.round(
                F.col("event_count").cast("double")
                / F.greatest(
                    F.col("window_end").cast("double") - F.col("window_start").cast("double"),
                    F.lit(1.0),
                ),
                4,
            ).cast("double"),
        )
        .withColumn("updated_at", F.current_timestamp())
    )

    return agg_df.select(
        "window_type",
        "window_start",
        "window_end",
        "event_date",
        "event_count",
        "success_count",
        "failure_count",
        "denied_count",
        "success_rate_pct",
        "error_rate_pct",
        "avg_duration_ms",
        "throughput_events_per_sec",
        "active_users",
        "updated_at",
        "source",
        "tenant_id",
    )


def _is_delta_table(spark: SparkSession, target_path: str) -> bool:
    delta_log = f"{target_path.rstrip('/')}/_delta_log"
    hadoop_path = spark._jvm.org.apache.hadoop.fs.Path(delta_log)
    fs = hadoop_path.getFileSystem(spark._jsc.hadoopConfiguration())
    return bool(fs.exists(hadoop_path))


def upsert_gold_microbatch(
    batch_df: DataFrame,
    _batch_id: int,
    *,
    target_path: str,
    window_type: str,
    spark_session: Optional[SparkSession] = None,
) -> None:
    """Atomically upsert a micro-batch of windowed KPIs into a partitioned Delta Lake table."""
    session = spark_session or SparkSession.getActiveSession() or batch_df.sparkSession
    # Serialize Delta driver writes & clear nested streaming execution id so metrics register cleanly.
    with _DELTA_WRITE_LOCK:
        sc = session.sparkContext
        prev_exec_id = sc.getLocalProperty("spark.sql.execution.id")
        sc.setLocalProperty("spark.sql.execution.id", None)
        mat_df = session.createDataFrame(batch_df.rdd, batch_df.schema)
        try:
            if mat_df.isEmpty():
                return

            if not _is_delta_table(session, target_path):
                (
                    mat_df.write.format("delta")
                    .mode("append")
                    .partitionBy("source", "tenant_id")
                    .save(target_path)
                )
                return

            if window_type == "session_5m":
                (
                    mat_df.write.format("delta")
                    .mode("overwrite")
                    .partitionBy("source", "tenant_id")
                    .save(target_path)
                )
                return

            view_name = f"gold_batch_{window_type}_{_batch_id}"
            mat_df.createOrReplaceTempView(view_name)
            join_condition = (
                "t.source = s.source AND t.tenant_id = s.tenant_id "
                "AND t.window_start = s.window_start AND t.window_end = s.window_end"
            )
            session.sql(
                f"""
                MERGE INTO delta.`{target_path}` t
                USING {view_name} s
                ON {join_condition}
                WHEN MATCHED THEN UPDATE SET *
                WHEN NOT MATCHED THEN INSERT *
                """
            )
        finally:
            sc.setLocalProperty("spark.sql.execution.id", prev_exec_id)


def start_gold_streaming_queries(
    spark: SparkSession,
    *,
    silver_input_path: str,
    gold_configs: Dict[str, Tuple[str, str]],
    watermark_delay: str = "10 minutes",
    trigger_mode: str = "processing_time",
    trigger_interval: str = "5 seconds",
    max_files_per_trigger: int = 100,
) -> Dict[str, StreamingQuery]:
    """Start independent streaming Gold Delta queries with dedicated checkpoints per window type."""
    queries: Dict[str, StreamingQuery] = {}
    for window_type, (output_path, checkpoint_path) in gold_configs.items():
        silver_stream = read_silver_stream(
            spark,
            silver_path=silver_input_path,
            max_files_per_trigger=max_files_per_trigger,
        )
        kpi_df = build_windowed_kpi_dataframe(
            silver_stream,
            window_type=window_type,
            watermark_delay=watermark_delay,
        )

        def _make_batch_writer(out_path: str, wtype: str):
            def _write_batch(batch_df: DataFrame, batch_id: int) -> None:
                upsert_gold_microbatch(
                    batch_df,
                    batch_id,
                    target_path=out_path,
                    window_type=wtype,
                    spark_session=spark,
                )

            return _write_batch

        output_mode = "complete" if window_type == "session_5m" else "update"
        writer = (
            kpi_df.writeStream.queryName(f"minicrm_gold_{window_type}")
            .outputMode(output_mode)
            .option("checkpointLocation", checkpoint_path)
            .foreachBatch(_make_batch_writer(output_path, window_type))
        )
        queries[window_type] = _apply_trigger(writer, trigger_mode, trigger_interval).start()
    return queries


def describe_delta_history(spark: SparkSession, delta_path: str, limit: int = 10) -> List[Dict[str, Any]]:
    """Return structured Delta Lake transaction log history entries for a table path."""
    rows = spark.sql(f"DESCRIBE HISTORY delta.`{delta_path}` LIMIT {int(limit)}").collect()
    history: List[Dict[str, Any]] = []
    for r in rows:
        d = r.asDict(recursive=True)
        history.append(
            {
                "version": int(d["version"]),
                "timestamp": str(d["timestamp"]),
                "operation": d.get("operation"),
                "operationMetrics": d.get("operationMetrics"),
            }
        )
    return history


def summarize_gold_metrics(
    spark: SparkSession,
    queries: Dict[str, StreamingQuery],
    gold_configs: Dict[str, Tuple[str, str]],
) -> Dict[str, Any]:
    """Collect streaming throughput, latency, Delta row counts, and latest table versions."""
    summary: Dict[str, Any] = {}
    for window_type, query in queries.items():
        output_path, _ = gold_configs[window_type]
        prog = summarize_query_progress(query)
        delta_exists = _is_delta_table(spark, output_path)
        table_rows = spark.read.format("delta").load(output_path).count() if delta_exists else 0
        history = describe_delta_history(spark, output_path, limit=5) if delta_exists else []
        summary[window_type] = {
            **prog,
            "delta_table_exists": delta_exists,
            "gold_window_rows": int(table_rows),
            "latest_delta_version": history[0]["version"] if history else None,
            "recent_history_ops": [h["operation"] for h in history],
        }
    return summary


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="minicrm-gold-aggregations",
        description="MiniCRM Silver Parquet -> Gold Windowed Delta Lake Structured Streaming pipeline.",
    )
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("GOLD_APP_NAME", "MiniCRM-Gold-Delta"))
    p.add_argument("--silver-input", default=os.getenv("SILVER_INPUT_PATH", "s3a://minicrm-datalake/silver/saas_events"))
    p.add_argument("--tumbling-output", default=os.getenv("GOLD_TUMBLING_OUTPUT_PATH", "s3a://minicrm-datalake/gold/kpi_tumbling_10m"))
    p.add_argument("--tumbling-checkpoint", default=os.getenv("GOLD_TUMBLING_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/gold/kpi_tumbling_10m"))
    p.add_argument("--sliding-output", default=os.getenv("GOLD_SLIDING_OUTPUT_PATH", "s3a://minicrm-datalake/gold/kpi_sliding_10m_5m"))
    p.add_argument("--sliding-checkpoint", default=os.getenv("GOLD_SLIDING_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/gold/kpi_sliding_10m_5m"))
    p.add_argument("--session-output", default=os.getenv("GOLD_SESSION_OUTPUT_PATH", "s3a://minicrm-datalake/gold/kpi_session_5m"))
    p.add_argument("--session-checkpoint", default=os.getenv("GOLD_SESSION_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/gold/kpi_session_5m"))
    p.add_argument("--watermark", default=os.getenv("STREAM_WATERMARK_DELAY", "10 minutes"))
    p.add_argument("--trigger-interval", default=os.getenv("STREAM_TRIGGER_INTERVAL", "5 seconds"))
    p.add_argument("--max-files-per-trigger", type=int, default=int(os.getenv("STREAM_MAX_FILES_PER_TRIGGER", "100")))
    p.add_argument("--available-now", action="store_true", help="Process all available Silver files and stop cleanly.")
    p.add_argument("--timeout", type=int, default=0, help="Optional timeout in seconds (0 = until signal).")
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)

    spark = create_gold_spark_session(args.master, args.app_name)
    gold_configs = {
        "tumbling_10m": (args.tumbling_output, args.tumbling_checkpoint),
        "sliding_10m_5m": (args.sliding_output, args.sliding_checkpoint),
        "session_5m": (args.session_output, args.session_checkpoint),
    }

    trigger_mode = "available_now" if args.available_now else "processing_time"
    queries: Dict[str, StreamingQuery] = {}

    def _stop_queries(_signum: Optional[int] = None, _frame: Any = None) -> None:
        for q in queries.values():
            if q.isActive:
                q.stop()

    signal.signal(signal.SIGINT, _stop_queries)
    signal.signal(signal.SIGTERM, _stop_queries)

    try:
        queries = start_gold_streaming_queries(
            spark,
            silver_input_path=args.silver_input,
            gold_configs=gold_configs,
            watermark_delay=args.watermark,
            trigger_mode=trigger_mode,
            trigger_interval=args.trigger_interval,
            max_files_per_trigger=args.max_files_per_trigger,
        )
        if args.available_now:
            for q in queries.values():
                q.awaitTermination()
        elif args.timeout > 0:
            for q in queries.values():
                q.awaitTermination(timeout=args.timeout)
            _stop_queries()
        else:
            spark.streams.awaitAnyTermination()

        print(json.dumps(summarize_gold_metrics(spark, queries, gold_configs), indent=2))
    finally:
        _stop_queries()
        spark.stop()

    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
