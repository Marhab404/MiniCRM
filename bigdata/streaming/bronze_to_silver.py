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
    from bigdata.streaming.pipeline import (
        _apply_trigger,
        create_streaming_spark_session,
        summarize_query_progress,
    )
    from bigdata.streaming.schema import (
        UUID_REGEX,
        VALID_SOURCES,
        VALID_STATUSES,
        get_bronze_read_schema,
    )
except ImportError:
    from pipeline import (  # type: ignore[no-redef]
        _apply_trigger,
        create_streaming_spark_session,
        summarize_query_progress,
    )
    from schema import (  # type: ignore[no-redef]
        UUID_REGEX,
        VALID_SOURCES,
        VALID_STATUSES,
        get_bronze_read_schema,
    )

logger = logging.getLogger("minicrm.streaming.silver")


def read_bronze_stream(
    spark: SparkSession,
    *,
    bronze_path: str,
    max_files_per_trigger: int = 100,
) -> DataFrame:
    """Incrementally stream CRM-16 Raw Bronze JSON files from MinIO with partition discovery."""
    return (
        spark.readStream.format("json")
        .schema(get_bronze_read_schema())
        .option("basePath", bronze_path)
        .option("pathGlobFilter", "*.json")
        .option("maxFilesPerTrigger", str(max_files_per_trigger))
        .load(bronze_path)
    )


def normalize_bronze_events(bronze_df: DataFrame) -> DataFrame:
    """Clean, trim, standardize casing, and parse event timestamps on Bronze event records."""
    source_input = F.col("event_source") if "event_source" in bronze_df.columns else F.col("source")
    normalized_source = F.coalesce(F.nullif(F.upper(F.trim(source_input)), F.lit("")), F.lit("UNKNOWN"))
    trimmed_tenant = F.when(F.col("tenant_id").isNotNull(), F.lower(F.trim(F.col("tenant_id"))))
    parsed_event_ts = F.expr("try_to_timestamp(event_time)")

    return (
        bronze_df.withColumn("_raw_tenant_id", F.col("tenant_id"))
        .withColumn("_trimmed_tenant_id", trimmed_tenant)
        .withColumn("source", normalized_source)
        .withColumn("event_id", F.nullif(F.lower(F.trim(F.col("event_id"))), F.lit("")))
        .withColumn("tenant_id", F.coalesce(trimmed_tenant, F.lit("global")))
        .withColumn("user_id", F.nullif(F.lower(F.trim(F.col("user_id"))), F.lit("")))
        .withColumn("role_id", F.coalesce(F.nullif(F.upper(F.trim(F.col("role_id"))), F.lit("")), F.lit("UNKNOWN")))
        .withColumn("resource_id", F.nullif(F.lower(F.trim(F.col("resource_id"))), F.lit("")))
        .withColumn("resource_type", F.nullif(F.lower(F.trim(F.col("resource_type"))), F.lit("")))
        .withColumn("action", F.nullif(F.lower(F.trim(F.col("action"))), F.lit("")))
        .withColumn("status", F.nullif(F.upper(F.trim(F.col("status"))), F.lit("")))
        .withColumn("error_code", F.nullif(F.upper(F.trim(F.col("error_code"))), F.lit("")))
        .withColumn("duration_ms", F.col("duration_ms").cast("long"))
        .withColumn("event_timestamp", parsed_event_ts)
        .withColumn("event_date", F.to_date(parsed_event_ts))
        .withColumn("processed_at", F.current_timestamp())
        .withColumn("quarantine_date", F.current_date())
    )


def validate_and_classify_events(normalized_df: DataFrame) -> DataFrame:
    """Attach deterministic rejection_reason metadata; null indicates a Silver-qualified record."""
    payload_invalid = F.coalesce(F.col("is_valid_payload"), F.lit(True)) == F.lit(False)
    rejection_col = (
        F.when(payload_invalid, F.lit("corrupt_payload"))
        .when(~F.col("source").isin(*VALID_SOURCES), F.lit("invalid_source_provenance"))
        .when(F.col("event_id").isNull() | (~F.col("event_id").rlike(UUID_REGEX)), F.lit("invalid_event_id"))
        .when(
            F.col("_raw_tenant_id").isNotNull() & (~F.col("_trimmed_tenant_id").rlike(UUID_REGEX)),
            F.lit("invalid_tenant_id"),
        )
        .when(F.col("user_id").isNotNull() & (~F.col("user_id").rlike(UUID_REGEX)), F.lit("invalid_user_id"))
        .when(F.col("status").isNull() | (~F.col("status").isin(*VALID_STATUSES)), F.lit("invalid_status"))
        .when(F.col("resource_type").isNull() | F.col("action").isNull(), F.lit("missing_required_fields"))
        .when(F.col("duration_ms").isNull() | (F.col("duration_ms") < 0), F.lit("invalid_duration_ms"))
        .when(F.col("event_timestamp").isNull(), F.lit("invalid_event_time"))
        .otherwise(F.lit(None).cast("string"))
    )

    return normalized_df.withColumn("rejection_reason", rejection_col).drop("_raw_tenant_id", "_trimmed_tenant_id")


def build_silver_dataframe(classified_df: DataFrame, *, watermark_delay: str = "10 minutes") -> DataFrame:
    """Filter valid events and apply provenance-isolated stateful deduplication on (source, event_id)."""
    valid_df = classified_df.filter(F.col("rejection_reason").isNull()).select(
        "event_id",
        "tenant_id",
        "user_id",
        "role_id",
        "resource_id",
        "resource_type",
        "action",
        "status",
        "error_code",
        "duration_ms",
        "event_time",
        "event_timestamp",
        "event_date",
        "source",
        "kafka_topic",
        "kafka_partition",
        "kafka_offset",
        "kafka_timestamp",
        "kafka_key",
        "ingest_time",
        "processed_at",
    )

    if valid_df.isStreaming:
        return valid_df.withWatermark("event_timestamp", watermark_delay).dropDuplicates(["source", "event_id"])
    return valid_df.dropDuplicates(["source", "event_id"])


def build_quarantine_dataframe(classified_df: DataFrame) -> DataFrame:
    """Isolate rejected and malformed Bronze events with rejection reasons and raw payloads."""
    return classified_df.filter(F.col("rejection_reason").isNotNull()).select(
        "source",
        "quarantine_date",
        "rejection_reason",
        F.current_timestamp().alias("quarantined_at"),
        "event_id",
        "tenant_id",
        "event_time",
        "ingest_time",
        "ingest_date",
        "kafka_topic",
        "kafka_partition",
        "kafka_offset",
        "kafka_timestamp",
        "kafka_key",
        "raw_value",
        "is_valid_payload",
    )


def start_bronze_to_silver_queries(
    spark: SparkSession,
    *,
    bronze_input_path: str,
    silver_output_path: str,
    silver_checkpoint_path: str,
    quarantine_output_path: str,
    quarantine_checkpoint_path: str,
    watermark_delay: str = "10 minutes",
    trigger_mode: str = "processing_time",
    trigger_interval: str = "5 seconds",
    max_files_per_trigger: int = 100,
) -> Tuple[StreamingQuery, StreamingQuery]:
    """Start independent Bronze->Silver Parquet and Bronze->Quarantine Parquet streaming queries."""
    bronze_silver_raw = read_bronze_stream(
        spark,
        bronze_path=bronze_input_path,
        max_files_per_trigger=max_files_per_trigger,
    )
    classified_silver_source = validate_and_classify_events(normalize_bronze_events(bronze_silver_raw))
    silver_df = build_silver_dataframe(classified_silver_source, watermark_delay=watermark_delay)

    silver_writer = (
        silver_df.writeStream.queryName("minicrm_silver_parquet")
        .outputMode("append")
        .format("parquet")
        .partitionBy("source", "tenant_id", "event_date")
        .option("path", silver_output_path)
        .option("checkpointLocation", silver_checkpoint_path)
    )
    silver_query = _apply_trigger(silver_writer, trigger_mode, trigger_interval).start()

    bronze_quarantine_raw = read_bronze_stream(
        spark,
        bronze_path=bronze_input_path,
        max_files_per_trigger=max_files_per_trigger,
    )
    classified_quarantine_source = validate_and_classify_events(normalize_bronze_events(bronze_quarantine_raw))
    quarantine_df = build_quarantine_dataframe(classified_quarantine_source)

    quarantine_writer = (
        quarantine_df.writeStream.queryName("minicrm_quarantine_parquet")
        .outputMode("append")
        .format("parquet")
        .partitionBy("source", "quarantine_date")
        .option("path", quarantine_output_path)
        .option("checkpointLocation", quarantine_checkpoint_path)
    )
    quarantine_query = _apply_trigger(quarantine_writer, trigger_mode, trigger_interval).start()

    return silver_query, quarantine_query


def summarize_silver_and_quarantine_metrics(
    silver_query: StreamingQuery,
    quarantine_query: StreamingQuery,
) -> Dict[str, Any]:
    """Extract throughput, stateful deduplication, watermark drop, and quarantine quality metrics."""
    silver_base = summarize_query_progress(silver_query)
    quarantine_base = summarize_query_progress(quarantine_query)

    silver_progress = list(silver_query.recentProgress or [])
    unique_emitted = 0
    late_dropped = 0
    duplicates_dropped = 0
    state_rows_total = 0

    for item in silver_progress:
        state_ops = item.get("stateOperators", []) or []
        if state_ops:
            state_op = state_ops[0]
            unique_emitted += int(state_op.get("numRowsUpdated", 0) or 0)
            late_dropped += int(state_op.get("numRowsDroppedByWatermark", 0) or 0)
            state_rows_total = int(state_op.get("numRowsTotal", state_rows_total) or state_rows_total)
            custom = state_op.get("customMetrics", {}) or {}
            duplicates_dropped += int(custom.get("numDroppedDuplicateRows", 0) or 0)

    total_evaluated = int(silver_base["total_input_rows"])
    valid_before_dedup = unique_emitted + duplicates_dropped + late_dropped
    quarantined_rows = max(0, total_evaluated - valid_before_dedup)
    rejection_rate_pct = round((quarantined_rows * 100.0) / total_evaluated, 2) if total_evaluated else 0.0

    return {
        "silver": {
            **silver_base,
            "unique_emitted_rows": unique_emitted,
            "duplicates_dropped": duplicates_dropped,
            "late_events_dropped": late_dropped,
            "state_rows_total": state_rows_total,
        },
        "quarantine": {
            **quarantine_base,
            "quarantined_rows": quarantined_rows,
        },
        "quality_summary": {
            "total_evaluated_rows": total_evaluated,
            "valid_rows_before_dedup": valid_before_dedup,
            "silver_unique_rows": unique_emitted,
            "duplicates_dropped": duplicates_dropped,
            "late_events_dropped": late_dropped,
            "quarantined_rows": quarantined_rows,
            "rejection_rate_pct": rejection_rate_pct,
        },
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="minicrm-bronze-to-silver",
        description="MiniCRM Bronze JSON -> Silver & Quarantine Parquet Structured Streaming pipeline.",
    )
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("SILVER_APP_NAME", "MiniCRM-Bronze-To-Silver"))
    p.add_argument("--bronze-input", default=os.getenv("BRONZE_INPUT_PATH", "s3a://minicrm-datalake/bronze/saas_events"))
    p.add_argument("--silver-output", default=os.getenv("SILVER_OUTPUT_PATH", "s3a://minicrm-datalake/silver/saas_events"))
    p.add_argument(
        "--silver-checkpoint",
        default=os.getenv("SILVER_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/silver/saas_events"),
    )
    p.add_argument(
        "--quarantine-output",
        default=os.getenv("QUARANTINE_OUTPUT_PATH", "s3a://minicrm-datalake/quarantine/saas_events"),
    )
    p.add_argument(
        "--quarantine-checkpoint",
        default=os.getenv("QUARANTINE_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/quarantine/saas_events"),
    )
    p.add_argument("--watermark", default=os.getenv("STREAM_WATERMARK_DELAY", "10 minutes"))
    p.add_argument("--trigger-interval", default=os.getenv("STREAM_TRIGGER_INTERVAL", "5 seconds"))
    p.add_argument(
        "--max-files-per-trigger",
        type=int,
        default=int(os.getenv("STREAM_MAX_FILES_PER_TRIGGER", "100")),
    )
    p.add_argument(
        "--available-now",
        action="store_true",
        help="Process all currently available Bronze files incrementally and stop cleanly.",
    )
    p.add_argument("--timeout", type=int, default=0, help="Optional run timeout in seconds (0 = until signal).")
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)

    spark = create_streaming_spark_session(args.master, args.app_name)
    bronze_silver_file = os.path.abspath(__file__)
    if os.path.exists(bronze_silver_file):
        spark.sparkContext.addPyFile(bronze_silver_file)

    trigger_mode = "available_now" if args.available_now else "processing_time"
    silver_q: Optional[StreamingQuery] = None
    quarantine_q: Optional[StreamingQuery] = None

    def _stop_queries(_signum: Optional[int] = None, _frame: Any = None) -> None:
        for q in (silver_q, quarantine_q):
            if q is not None and q.isActive:
                q.stop()

    signal.signal(signal.SIGINT, _stop_queries)
    signal.signal(signal.SIGTERM, _stop_queries)

    try:
        silver_q, quarantine_q = start_bronze_to_silver_queries(
            spark,
            bronze_input_path=args.bronze_input,
            silver_output_path=args.silver_output,
            silver_checkpoint_path=args.silver_checkpoint,
            quarantine_output_path=args.quarantine_output,
            quarantine_checkpoint_path=args.quarantine_checkpoint,
            watermark_delay=args.watermark,
            trigger_mode=trigger_mode,
            trigger_interval=args.trigger_interval,
            max_files_per_trigger=args.max_files_per_trigger,
        )

        if args.available_now:
            silver_q.awaitTermination()
            quarantine_q.awaitTermination()
        elif args.timeout > 0:
            silver_q.awaitTermination(timeout=args.timeout)
            _stop_queries()
        else:
            spark.streams.awaitAnyTermination()

        metrics = summarize_silver_and_quarantine_metrics(silver_q, quarantine_q)
        print(json.dumps(metrics, indent=2))
    finally:
        _stop_queries()
        spark.stop()

    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
