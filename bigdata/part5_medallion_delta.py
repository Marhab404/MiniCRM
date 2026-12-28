from __future__ import annotations

import argparse
import json
import logging
import os
from pathlib import Path
import signal
import sys
import threading
import time
from typing import Any, Callable, Dict, List, Optional, Tuple

from pyspark.sql import DataFrame, SparkSession, functions as F
from pyspark.sql.streaming import StreamingQuery

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from bigdata.common import (
    GOLD_WINDOW_TYPES,
    UUID_REGEX,
    VALID_SOURCES,
    VALID_STATUSES,
    create_spark_session,
    get_bronze_read_schema,
    get_silver_read_schema,
)
from bigdata.part4_kafka_streaming import apply_trigger, start_streaming_queries, summarize_query_progress

logger = logging.getLogger("minicrm.part5_medallion")
_DELTA_WRITE_LOCK = threading.Lock()


def create_delta_spark_session(master: str, app_name: str, **kwargs: Any) -> SparkSession:
    return create_spark_session(
        master,
        app_name,
        kind="delta",
        shuffle_partitions=int(os.getenv("GOLD_SHUFFLE_PARTITIONS", "4")),
        **kwargs,
    )


def _path_exists(spark: SparkSession, target_path: str) -> bool:
    hadoop_path = spark._jvm.org.apache.hadoop.fs.Path(target_path)
    return bool(hadoop_path.getFileSystem(spark._jsc.hadoopConfiguration()).exists(hadoop_path))


# ── Bronze -> Silver & Quarantine Parquet ────────────────────────────────────

def normalize_bronze_events(bronze_df: DataFrame) -> DataFrame:
    source_input = F.col("event_source") if "event_source" in bronze_df.columns else F.col("source")
    trimmed_tenant = F.when(F.col("tenant_id").isNotNull(), F.lower(F.trim(F.col("tenant_id"))))
    parsed_ts = F.expr("try_to_timestamp(event_time)")
    return (
        bronze_df.withColumn("_raw_tenant_id", F.col("tenant_id"))
        .withColumn("_trimmed_tenant_id", trimmed_tenant)
        .withColumn("source", F.coalesce(F.nullif(F.upper(F.trim(source_input)), F.lit("")), F.lit("UNKNOWN")))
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
        .withColumn("event_timestamp", parsed_ts)
        .withColumn("event_date", F.to_date(parsed_ts))
        .withColumn("processed_at", F.current_timestamp())
        .withColumn("quarantine_date", F.current_date())
    )


def validate_and_classify_events(normalized_df: DataFrame) -> DataFrame:
    payload_invalid = F.coalesce(F.col("is_valid_payload"), F.lit(True)) == F.lit(False)
    reason = (
        F.when(payload_invalid, F.lit("corrupt_payload"))
        .when(~F.col("source").isin(*VALID_SOURCES), F.lit("invalid_source_provenance"))
        .when(F.col("event_id").isNull() | (~F.col("event_id").rlike(UUID_REGEX)), F.lit("invalid_event_id"))
        .when(F.col("_raw_tenant_id").isNotNull() & (~F.col("_trimmed_tenant_id").rlike(UUID_REGEX)), F.lit("invalid_tenant_id"))
        .when(F.col("user_id").isNotNull() & (~F.col("user_id").rlike(UUID_REGEX)), F.lit("invalid_user_id"))
        .when(F.col("status").isNull() | (~F.col("status").isin(*VALID_STATUSES)), F.lit("invalid_status"))
        .when(F.col("resource_type").isNull() | F.col("action").isNull(), F.lit("missing_required_fields"))
        .when(F.col("duration_ms").isNull() | (F.col("duration_ms") < 0), F.lit("invalid_duration_ms"))
        .when(F.col("event_timestamp").isNull(), F.lit("invalid_event_time"))
        .otherwise(F.lit(None).cast("string"))
    )
    return normalized_df.withColumn("rejection_reason", reason).drop("_raw_tenant_id", "_trimmed_tenant_id")


def build_silver_dataframe(classified_df: DataFrame, *, watermark_delay: str = "10 minutes") -> DataFrame:
    valid_df = classified_df.filter(F.col("rejection_reason").isNull()).select(
        "event_id", "tenant_id", "user_id", "role_id", "resource_id", "resource_type", "action",
        "status", "error_code", "duration_ms", "event_time", "event_timestamp", "event_date",
        "source", "kafka_topic", "kafka_partition", "kafka_offset", "kafka_timestamp", "kafka_key",
        "ingest_time", "processed_at",
    )
    if valid_df.isStreaming:
        return valid_df.withWatermark("event_timestamp", watermark_delay).dropDuplicates(["source", "event_id"])
    return valid_df.dropDuplicates(["source", "event_id"])


def build_quarantine_dataframe(classified_df: DataFrame) -> DataFrame:
    return classified_df.filter(F.col("rejection_reason").isNotNull()).select(
        "source", "quarantine_date", "rejection_reason", F.current_timestamp().alias("quarantined_at"),
        "event_id", "tenant_id", "event_time", "ingest_time", "ingest_date",
        "kafka_topic", "kafka_partition", "kafka_offset", "kafka_timestamp", "kafka_key",
        "raw_value", "is_valid_payload",
    )


def _read_bronze_stream(spark: SparkSession, *, bronze_path: str, max_files_per_trigger: int = 100) -> DataFrame:
    return (
        spark.readStream.format("json")
        .schema(get_bronze_read_schema())
        .option("basePath", bronze_path)
        .option("pathGlobFilter", "*.json")
        .option("maxFilesPerTrigger", str(max_files_per_trigger))
        .load(bronze_path)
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
    silver_classified = validate_and_classify_events(
        normalize_bronze_events(_read_bronze_stream(spark, bronze_path=bronze_input_path, max_files_per_trigger=max_files_per_trigger))
    )
    silver_q = apply_trigger(
        build_silver_dataframe(silver_classified, watermark_delay=watermark_delay)
        .writeStream.queryName("minicrm_silver_parquet")
        .outputMode("append")
        .format("parquet")
        .partitionBy("source", "tenant_id", "event_date")
        .option("path", silver_output_path)
        .option("checkpointLocation", silver_checkpoint_path),
        trigger_mode,
        trigger_interval,
    ).start()

    quarantine_classified = validate_and_classify_events(
        normalize_bronze_events(_read_bronze_stream(spark, bronze_path=bronze_input_path, max_files_per_trigger=max_files_per_trigger))
    )
    quarantine_q = apply_trigger(
        build_quarantine_dataframe(quarantine_classified)
        .writeStream.queryName("minicrm_quarantine_parquet")
        .outputMode("append")
        .format("parquet")
        .partitionBy("source", "quarantine_date")
        .option("path", quarantine_output_path)
        .option("checkpointLocation", quarantine_checkpoint_path),
        trigger_mode,
        trigger_interval,
    ).start()
    return silver_q, quarantine_q


def summarize_silver_and_quarantine_metrics(silver_query: StreamingQuery, quarantine_query: StreamingQuery) -> Dict[str, Any]:
    silver_base = summarize_query_progress(silver_query)
    quarantine_base = summarize_query_progress(quarantine_query)
    unique_emitted = late_dropped = duplicates_dropped = state_rows = 0
    for item in list(silver_query.recentProgress or []):
        ops = item.get("stateOperators") or []
        if ops:
            op = ops[0]
            unique_emitted += int(op.get("numRowsUpdated", 0) or 0)
            late_dropped += int(op.get("numRowsDroppedByWatermark", 0) or 0)
            state_rows = int(op.get("numRowsTotal", state_rows) or state_rows)
            duplicates_dropped += int((op.get("customMetrics") or {}).get("numDroppedDuplicateRows", 0) or 0)
    total_eval = int(silver_base["total_input_rows"])
    valid_before = unique_emitted + duplicates_dropped + late_dropped
    quarantined = max(0, total_eval - valid_before)
    return {
        "silver": {**silver_base, "unique_emitted_rows": unique_emitted, "duplicates_dropped": duplicates_dropped, "late_events_dropped": late_dropped, "state_rows_total": state_rows},
        "quarantine": {**quarantine_base, "quarantined_rows": quarantined},
        "quality_summary": {
            "total_evaluated_rows": total_eval,
            "valid_rows_before_dedup": valid_before,
            "silver_unique_rows": unique_emitted,
            "duplicates_dropped": duplicates_dropped,
            "late_events_dropped": late_dropped,
            "quarantined_rows": quarantined,
            "rejection_rate_pct": round((quarantined * 100.0) / total_eval, 2) if total_eval else 0.0,
        },
    }


# ── Silver -> Gold Windowed Delta Lake ───────────────────────────────────────

def build_windowed_kpi_dataframe(silver_df: DataFrame, *, window_type: str, watermark_delay: str = "10 minutes") -> DataFrame:
    """Compute tumbling (10m), sliding (10m/5m), or session (5m) KPIs isolated by (source, tenant_id)."""
    if window_type not in GOLD_WINDOW_TYPES:
        raise ValueError(f"Unsupported window_type {window_type!r}; expected one of {GOLD_WINDOW_TYPES}")

    if window_type == "tumbling_10m":
        win_expr = F.window(F.col("event_timestamp"), "10 minutes")
    elif window_type == "sliding_10m_5m":
        win_expr = F.window(F.col("event_timestamp"), "10 minutes", "5 minutes")
    else:
        win_expr = F.session_window(F.col("event_timestamp"), "5 minutes")

    scoped = silver_df.withWatermark("event_timestamp", watermark_delay) if silver_df.isStreaming else silver_df
    return (
        scoped.groupBy(F.col("source"), F.col("tenant_id"), win_expr.alias("win"))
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
        .withColumn("success_rate_pct", F.round(F.col("success_count") * F.lit(100.0) / F.col("event_count"), 2).cast("double"))
        .withColumn(
            "error_rate_pct",
            F.round((F.col("failure_count") + F.col("denied_count")) * F.lit(100.0) / F.col("event_count"), 2).cast("double"),
        )
        .withColumn(
            "throughput_events_per_sec",
            F.round(
                F.col("event_count").cast("double")
                / F.greatest(F.col("window_end").cast("double") - F.col("window_start").cast("double"), F.lit(1.0)),
                4,
            ).cast("double"),
        )
        .withColumn("updated_at", F.current_timestamp())
        .select(
            "window_type", "window_start", "window_end", "event_date", "event_count", "success_count",
            "failure_count", "denied_count", "success_rate_pct", "error_rate_pct", "avg_duration_ms",
            "throughput_events_per_sec", "active_users", "updated_at", "source", "tenant_id",
        )
    )


def upsert_gold_microbatch(
    batch_df: DataFrame, _batch_id: int, *, target_path: str, window_type: str, spark_session: Optional[SparkSession] = None
) -> None:
    session = spark_session or SparkSession.getActiveSession() or batch_df.sparkSession
    with _DELTA_WRITE_LOCK:
        sc = session.sparkContext
        prev_id = sc.getLocalProperty("spark.sql.execution.id")
        sc.setLocalProperty("spark.sql.execution.id", None)
        mat_df = session.createDataFrame(batch_df.rdd, batch_df.schema)
        try:
            if mat_df.isEmpty():
                return
            if not _path_exists(session, f"{target_path.rstrip('/')}/_delta_log"):
                mat_df.write.format("delta").mode("append").partitionBy("source", "tenant_id").save(target_path)
                return
            if window_type == "session_5m":
                mat_df.write.format("delta").mode("overwrite").partitionBy("source", "tenant_id").save(target_path)
                return
            view = f"gold_batch_{window_type}_{_batch_id}"
            mat_df.createOrReplaceTempView(view)
            session.sql(
                f"MERGE INTO delta.`{target_path}` t USING {view} s "
                "ON t.source = s.source AND t.tenant_id = s.tenant_id "
                "AND t.window_start = s.window_start AND t.window_end = s.window_end "
                "WHEN MATCHED THEN UPDATE SET * WHEN NOT MATCHED THEN INSERT *"
            )
        finally:
            sc.setLocalProperty("spark.sql.execution.id", prev_id)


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
    queries: Dict[str, StreamingQuery] = {}
    for wtype, (out_path, ckpt_path) in gold_configs.items():
        silver_stream = (
            spark.readStream.format("parquet")
            .schema(get_silver_read_schema())
            .option("basePath", silver_input_path)
            .option("pathGlobFilter", "*.parquet")
            .option("maxFilesPerTrigger", str(max_files_per_trigger))
            .load(silver_input_path)
        )
        kpi_df = build_windowed_kpi_dataframe(silver_stream, window_type=wtype, watermark_delay=watermark_delay)

        def _make_writer(p: str, wt: str):
            return lambda bdf, bid: upsert_gold_microbatch(bdf, bid, target_path=p, window_type=wt, spark_session=spark)

        mode = "complete" if wtype == "session_5m" else "update"
        queries[wtype] = apply_trigger(
            kpi_df.writeStream.queryName(f"minicrm_gold_{wtype}").outputMode(mode).option("checkpointLocation", ckpt_path).foreachBatch(_make_writer(out_path, wtype)),
            trigger_mode,
            trigger_interval,
        ).start()
    return queries


def describe_delta_history(spark: SparkSession, delta_path: str, limit: int = 10) -> List[Dict[str, Any]]:
    rows = spark.sql(f"DESCRIBE HISTORY delta.`{delta_path}` LIMIT {int(limit)}").collect()
    return [
        {"version": int(r["version"]), "timestamp": str(r["timestamp"]), "operation": r["operation"], "operationMetrics": r["operationMetrics"]}
        for r in (row.asDict(recursive=True) for row in rows)
    ]


def summarize_gold_metrics(spark: SparkSession, queries: Dict[str, StreamingQuery], gold_configs: Dict[str, Tuple[str, str]]) -> Dict[str, Any]:
    out: Dict[str, Any] = {}
    for wtype, query in queries.items():
        path, _ = gold_configs[wtype]
        exists = _path_exists(spark, f"{path.rstrip('/')}/_delta_log")
        rows = spark.read.format("delta").load(path).count() if exists else 0
        hist = describe_delta_history(spark, path, limit=5) if exists else []
        out[wtype] = {
            **summarize_query_progress(query),
            "delta_table_exists": exists,
            "gold_window_rows": int(rows),
            "latest_delta_version": hist[0]["version"] if hist else None,
            "recent_history_ops": [h["operation"] for h in hist],
        }
    return out


# ── Fault-Tolerance & Checkpoint Recovery Experiment ─────────────────────────

def verify_layer_consistency(spark: SparkSession, paths: Dict[str, str]) -> Dict[str, Any]:
    silver_df = spark.read.parquet(paths["silver_out"])
    silver_total = int(silver_df.count())
    silver_unique = int(silver_df.select("source", "event_id").distinct().count())
    sources = sorted(r["source"] for r in silver_df.select("source").distinct().collect())
    tumbling_sum = int(spark.read.format("delta").load(paths["gold_tumbling_out"]).agg(F.coalesce(F.sum("event_count"), F.lit(0))).collect()[0][0])
    sliding_sum = int(spark.read.format("delta").load(paths["gold_sliding_out"]).agg(F.coalesce(F.sum("event_count"), F.lit(0))).collect()[0][0])
    session_sum = int(spark.read.format("delta").load(paths["gold_session_out"]).agg(F.coalesce(F.sum("event_count"), F.lit(0))).collect()[0][0])
    return {
        "silver_total_rows": silver_total,
        "silver_distinct_source_event_id": silver_unique,
        "silver_duplicate_leak_count": silver_total - silver_unique,
        "sources_isolated": sources,
        "gold_tumbling_event_sum": tumbling_sum,
        "gold_sliding_event_sum": sliding_sum,
        "gold_session_event_sum": session_sum,
        "tumbling_matches_silver": tumbling_sum == silver_total,
        "sliding_is_double_tumbling": sliding_sum == 2 * tumbling_sum,
        "session_matches_silver": session_sum == silver_total,
    }


def _parse_offsets(raw: Any) -> Dict[str, int]:
    parsed = json.loads(raw) if isinstance(raw, str) else (raw if isinstance(raw, dict) else {})
    if len(parsed) == 1 and isinstance(next(iter(parsed.values())), dict):
        parsed = next(iter(parsed.values()))
    return {str(k): int(v) for k, v in parsed.items()}


def run_recovery_experiment(
    spark: SparkSession,
    *,
    brokers: str,
    topic: str,
    experiment_base: str,
    outage_seconds: int = 120,
    baseline_warmup_seconds: int = 10,
    watermark_delay: str = "10 minutes",
    baseline_callback: Optional[Callable[[], None]] = None,
    outage_callback: Optional[Callable[[], None]] = None,
) -> Dict[str, Any]:
    """Execute 3-phase Kafka -> Bronze -> Silver -> Gold checkpoint outage & recovery verification."""
    base = experiment_base.rstrip("/")
    paths = {
        "bronze_out": f"{base}/bronze", "bronze_ckpt": f"{base}/checkpoints/bronze",
        "console_ckpt": f"/tmp/minicrm-recovery-console-{os.getpid()}",
        "silver_out": f"{base}/silver", "silver_ckpt": f"{base}/checkpoints/silver",
        "quarantine_out": f"{base}/quarantine", "quarantine_ckpt": f"{base}/checkpoints/quarantine",
        "gold_tumbling_out": f"{base}/gold/kpi_tumbling_10m", "gold_tumbling_ckpt": f"{base}/checkpoints/gold/kpi_tumbling_10m",
        "gold_sliding_out": f"{base}/gold/kpi_sliding_10m_5m", "gold_sliding_ckpt": f"{base}/checkpoints/gold/kpi_sliding_10m_5m",
        "gold_session_out": f"{base}/gold/kpi_session_5m", "gold_session_ckpt": f"{base}/checkpoints/gold/kpi_session_5m",
    }
    rows = (
        spark.read.format("kafka").option("kafka.bootstrap.servers", brokers).option("subscribe", topic)
        .option("startingOffsets", "earliest").option("endingOffsets", "latest").load()
        .groupBy("partition").agg((F.max("offset") + 1).alias("next_off")).collect()
    )
    initial_offsets = {**{"0": 0, "1": 0, "2": 0}, **{str(r["partition"]): int(r["next_off"]) for r in rows}}
    start_json = json.dumps({topic: initial_offsets})

    def _run_cycle() -> Dict[str, Any]:
        t0 = time.monotonic()
        bq, _ = start_streaming_queries(
            spark, bootstrap_servers=brokers, topic=topic, bronze_output_path=paths["bronze_out"],
            bronze_checkpoint_path=paths["bronze_ckpt"], console_checkpoint_path=paths["console_ckpt"],
            starting_offsets=start_json, watermark_delay=watermark_delay, trigger_mode="available_now", enable_console=False,
        )
        bq.awaitTermination()
        s_metrics: Dict[str, Any] = {}
        if _path_exists(spark, paths["bronze_out"]):
            sq, qq = start_bronze_to_silver_queries(
                spark, bronze_input_path=paths["bronze_out"], silver_output_path=paths["silver_out"],
                silver_checkpoint_path=paths["silver_ckpt"], quarantine_output_path=paths["quarantine_out"],
                quarantine_checkpoint_path=paths["quarantine_ckpt"], watermark_delay=watermark_delay, trigger_mode="available_now",
            )
            sq.awaitTermination()
            qq.awaitTermination()
            s_metrics = summarize_silver_and_quarantine_metrics(sq, qq)
        g_cfgs = {
            "tumbling_10m": (paths["gold_tumbling_out"], paths["gold_tumbling_ckpt"]),
            "sliding_10m_5m": (paths["gold_sliding_out"], paths["gold_sliding_ckpt"]),
            "session_5m": (paths["gold_session_out"], paths["gold_session_ckpt"]),
        }
        g_metrics: Dict[str, Any] = {}
        if _path_exists(spark, paths["silver_out"]):
            gqs = start_gold_streaming_queries(spark, silver_input_path=paths["silver_out"], gold_configs=g_cfgs, watermark_delay=watermark_delay, trigger_mode="available_now")
            for q in gqs.values():
                q.awaitTermination()
            g_metrics = summarize_gold_metrics(spark, gqs, g_cfgs)
        return {"cycle_elapsed_sec": round(time.monotonic() - t0, 2), "bronze": summarize_query_progress(bq), "silver_quarantine": s_metrics, "gold": g_metrics}

    if baseline_callback:
        baseline_callback()
    if baseline_warmup_seconds > 0:
        time.sleep(baseline_warmup_seconds)
    phase1 = _run_cycle()

    t_out = time.monotonic()
    if outage_callback:
        outage_callback()
    if outage_seconds > 0:
        time.sleep(outage_seconds)
    actual_outage = round(time.monotonic() - t_out, 2)
    phase3 = _run_cycle()

    p1_off = _parse_offsets(phase1["bronze"].get("latest_end_offsets"))
    p3_off = _parse_offsets(phase3["bronze"].get("latest_end_offsets"))
    exp1 = sum(max(0, p1_off.get(p, 0) - initial_offsets.get(p, 0)) for p in ("0", "1", "2"))
    exp3 = sum(max(0, p3_off.get(p, 0) - p1_off.get(p, 0)) for p in ("0", "1", "2"))
    return {
        "experiment_base": base,
        "initial_kafka_offsets": initial_offsets,
        "phase1_committed_offsets": p1_off,
        "outage_seconds_configured": outage_seconds,
        "outage_seconds_actual": actual_outage,
        "phase3_committed_offsets": p3_off,
        "kafka_offset_recovery": {
            "phase1_expected_rows": exp1,
            "phase1_bronze_input_rows": phase1["bronze"]["total_input_rows"],
            "phase3_catchup_expected_rows": exp3,
            "phase3_bronze_catchup_rows": phase3["bronze"]["total_input_rows"],
            "exact_offset_continuity": phase1["bronze"]["total_input_rows"] == exp1 and phase3["bronze"]["total_input_rows"] == exp3,
        },
        "phase1": phase1,
        "phase3_recovery": phase3,
        "consistency": verify_layer_consistency(spark, paths),
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="minicrm-part5-medallion", description="Part 5: Medallion Silver/Gold Delta & recovery.")
    sub = p.add_subparsers(dest="stage", required=True)

    sp = sub.add_parser("silver", help="Run Bronze -> Silver + Quarantine Parquet.")
    sp.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    sp.add_argument("--bronze-input", default=os.getenv("BRONZE_INPUT_PATH", "s3a://minicrm-datalake/bronze/saas_events"))
    sp.add_argument("--silver-output", default=os.getenv("SILVER_OUTPUT_PATH", "s3a://minicrm-datalake/silver/saas_events"))
    sp.add_argument("--silver-checkpoint", default=os.getenv("SILVER_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/silver/saas_events"))
    sp.add_argument("--quarantine-output", default=os.getenv("QUARANTINE_OUTPUT_PATH", "s3a://minicrm-datalake/quarantine/saas_events"))
    sp.add_argument("--quarantine-checkpoint", default=os.getenv("QUARANTINE_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/quarantine/saas_events"))
    sp.add_argument("--watermark", default=os.getenv("STREAM_WATERMARK_DELAY", "10 minutes"))
    sp.add_argument("--trigger-interval", default=os.getenv("STREAM_TRIGGER_INTERVAL", "5 seconds"))
    sp.add_argument("--available-now", action="store_true")
    sp.add_argument("--timeout", type=int, default=0)

    gp = sub.add_parser("gold", help="Run Silver -> Gold Windowed Delta Lake tables.")
    gp.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    gp.add_argument("--silver-input", default=os.getenv("SILVER_INPUT_PATH", "s3a://minicrm-datalake/silver/saas_events"))
    gp.add_argument("--tumbling-output", default=os.getenv("GOLD_TUMBLING_OUTPUT_PATH", "s3a://minicrm-datalake/gold/kpi_tumbling_10m"))
    gp.add_argument("--tumbling-checkpoint", default=os.getenv("GOLD_TUMBLING_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/gold/kpi_tumbling_10m"))
    gp.add_argument("--sliding-output", default=os.getenv("GOLD_SLIDING_OUTPUT_PATH", "s3a://minicrm-datalake/gold/kpi_sliding_10m_5m"))
    gp.add_argument("--sliding-checkpoint", default=os.getenv("GOLD_SLIDING_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/gold/kpi_sliding_10m_5m"))
    gp.add_argument("--session-output", default=os.getenv("GOLD_SESSION_OUTPUT_PATH", "s3a://minicrm-datalake/gold/kpi_session_5m"))
    gp.add_argument("--session-checkpoint", default=os.getenv("GOLD_SESSION_CHECKPOINT_PATH", "s3a://minicrm-datalake/checkpoints/gold/kpi_session_5m"))
    gp.add_argument("--watermark", default=os.getenv("STREAM_WATERMARK_DELAY", "10 minutes"))
    gp.add_argument("--trigger-interval", default=os.getenv("STREAM_TRIGGER_INTERVAL", "5 seconds"))
    gp.add_argument("--available-now", action="store_true")
    gp.add_argument("--timeout", type=int, default=0)

    rp = sub.add_parser("recover", help="Run outage checkpoint recovery harness.")
    rp.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    rp.add_argument("--brokers", default=os.getenv("KAFKA_BOOTSTRAP_SERVERS", "kafka:9092"))
    rp.add_argument("--topic", default=os.getenv("KAFKA_TOPIC", "saas_events"))
    rp.add_argument("--experiment-base", default="s3a://minicrm-datalake/experiments/crm18_recovery")
    rp.add_argument("--outage-seconds", type=int, default=120)
    rp.add_argument("--warmup-seconds", type=int, default=10)
    rp.add_argument("--watermark", default=os.getenv("STREAM_WATERMARK_DELAY", "10 minutes"))
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    kind = "streaming" if args.stage == "silver" else "delta"
    spark = create_spark_session(args.master, f"MiniCRM-Part5-{args.stage.title()}", kind=kind)
    part_file = os.path.abspath(__file__)
    if os.path.exists(part_file):
        spark.sparkContext.addPyFile(part_file)

    active: List[StreamingQuery] = []

    def _stop(*_args: Any) -> None:
        for q in active:
            if q.isActive:
                q.stop()

    signal.signal(signal.SIGINT, _stop)
    signal.signal(signal.SIGTERM, _stop)
    try:
        if args.stage == "recover":
            print(json.dumps(run_recovery_experiment(spark, brokers=args.brokers, topic=args.topic, experiment_base=args.experiment_base, outage_seconds=args.outage_seconds, baseline_warmup_seconds=args.warmup_seconds, watermark_delay=args.watermark), indent=2))
            return 0

        mode = "available_now" if args.available_now else "processing_time"
        if args.stage == "silver":
            sq, qq = start_bronze_to_silver_queries(
                spark, bronze_input_path=args.bronze_input, silver_output_path=args.silver_output,
                silver_checkpoint_path=args.silver_checkpoint, quarantine_output_path=args.quarantine_output,
                quarantine_checkpoint_path=args.quarantine_checkpoint, watermark_delay=args.watermark,
                trigger_mode=mode, trigger_interval=args.trigger_interval,
            )
            active.extend([sq, qq])
            if args.available_now:
                sq.awaitTermination()
                qq.awaitTermination()
            elif args.timeout > 0:
                sq.awaitTermination(timeout=args.timeout)
                _stop()
            else:
                spark.streams.awaitAnyTermination()
            print(json.dumps(summarize_silver_and_quarantine_metrics(sq, qq), indent=2))
        else:
            g_cfgs = {"tumbling_10m": (args.tumbling_output, args.tumbling_checkpoint), "sliding_10m_5m": (args.sliding_output, args.sliding_checkpoint), "session_5m": (args.session_output, args.session_checkpoint)}
            gqs = start_gold_streaming_queries(
                spark, silver_input_path=args.silver_input, gold_configs=g_cfgs, watermark_delay=args.watermark,
                trigger_mode=mode, trigger_interval=args.trigger_interval,
            )
            active.extend(gqs.values())
            if args.available_now:
                for q in gqs.values():
                    q.awaitTermination()
            elif args.timeout > 0:
                for q in gqs.values():
                    q.awaitTermination(timeout=args.timeout)
                _stop()
            else:
                spark.streams.awaitAnyTermination()
            print(json.dumps(summarize_gold_metrics(spark, gqs, g_cfgs), indent=2))
    finally:
        _stop()
        spark.stop()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
