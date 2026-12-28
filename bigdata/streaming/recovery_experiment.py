from __future__ import annotations

import argparse
import json
import logging
import os
import sys
import time
from typing import Any, Callable, Dict, List, Optional

from pyspark.sql import SparkSession, functions as F

try:
    from bigdata.streaming.bronze_to_silver import (
        start_bronze_to_silver_queries,
        summarize_silver_and_quarantine_metrics,
    )
    from bigdata.streaming.gold_aggregations import (
        create_gold_spark_session,
        start_gold_streaming_queries,
        summarize_gold_metrics,
    )
    from bigdata.streaming.pipeline import start_streaming_queries, summarize_query_progress
except ImportError:
    from bronze_to_silver import (  # type: ignore[no-redef]
        start_bronze_to_silver_queries,
        summarize_silver_and_quarantine_metrics,
    )
    from gold_aggregations import (  # type: ignore[no-redef]
        create_gold_spark_session,
        start_gold_streaming_queries,
        summarize_gold_metrics,
    )
    from pipeline import start_streaming_queries, summarize_query_progress  # type: ignore[no-redef]

logger = logging.getLogger("minicrm.streaming.recovery")


def get_topic_end_offsets(spark: SparkSession, brokers: str, topic: str) -> Dict[str, int]:
    """Read current end offsets per partition for a Kafka topic using batch read."""
    rows = (
        spark.read.format("kafka")
        .option("kafka.bootstrap.servers", brokers)
        .option("subscribe", topic)
        .option("startingOffsets", "earliest")
        .option("endingOffsets", "latest")
        .load()
        .groupBy("partition")
        .agg((F.max("offset") + 1).alias("next_off"))
        .collect()
    )
    offsets = {str(r["partition"]): int(r["next_off"]) for r in rows}
    for part in ("0", "1", "2"):
        offsets.setdefault(part, 0)
    return offsets


def _parse_offsets_json(raw_offsets: Any) -> Dict[str, int]:
    if isinstance(raw_offsets, str):
        parsed = json.loads(raw_offsets)
    elif isinstance(raw_offsets, dict):
        parsed = raw_offsets
    else:
        return {}
    if len(parsed) == 1 and isinstance(next(iter(parsed.values())), dict):
        inner = next(iter(parsed.values()))
        return {str(k): int(v) for k, v in inner.items()}
    return {str(k): int(v) for k, v in parsed.items()}


def _has_non_empty_dir(spark: SparkSession, path: str) -> bool:
    hadoop_path = spark._jvm.org.apache.hadoop.fs.Path(path)
    fs = hadoop_path.getFileSystem(spark._jsc.hadoopConfiguration())
    return bool(fs.exists(hadoop_path))


def _run_pipeline_cycle(
    spark: SparkSession,
    *,
    brokers: str,
    topic: str,
    starting_offsets: str,
    paths: Dict[str, str],
    watermark_delay: str,
) -> Dict[str, Any]:
    """Run Bronze -> Silver -> Gold availableNow pass using persistent checkpoints."""
    t_cycle_start = time.monotonic()

    bronze_q, _ = start_streaming_queries(
        spark,
        bootstrap_servers=brokers,
        topic=topic,
        bronze_output_path=paths["bronze_out"],
        bronze_checkpoint_path=paths["bronze_ckpt"],
        console_checkpoint_path=paths["console_ckpt"],
        starting_offsets=starting_offsets,
        watermark_delay=watermark_delay,
        trigger_mode="available_now",
        enable_console=False,
    )
    bronze_q.awaitTermination()
    bronze_prog = summarize_query_progress(bronze_q)

    silver_metrics: Dict[str, Any] = {}
    if _has_non_empty_dir(spark, paths["bronze_out"]):
        silver_q, quarantine_q = start_bronze_to_silver_queries(
            spark,
            bronze_input_path=paths["bronze_out"],
            silver_output_path=paths["silver_out"],
            silver_checkpoint_path=paths["silver_ckpt"],
            quarantine_output_path=paths["quarantine_out"],
            quarantine_checkpoint_path=paths["quarantine_ckpt"],
            watermark_delay=watermark_delay,
            trigger_mode="available_now",
        )
        silver_q.awaitTermination()
        quarantine_q.awaitTermination()
        silver_metrics = summarize_silver_and_quarantine_metrics(silver_q, quarantine_q)

    gold_configs = {
        "tumbling_10m": (paths["gold_tumbling_out"], paths["gold_tumbling_ckpt"]),
        "sliding_10m_5m": (paths["gold_sliding_out"], paths["gold_sliding_ckpt"]),
        "session_5m": (paths["gold_session_out"], paths["gold_session_ckpt"]),
    }
    gold_metrics: Dict[str, Any] = {}
    if _has_non_empty_dir(spark, paths["silver_out"]):
        gold_queries = start_gold_streaming_queries(
            spark,
            silver_input_path=paths["silver_out"],
            gold_configs=gold_configs,
            watermark_delay=watermark_delay,
            trigger_mode="available_now",
        )
        for q in gold_queries.values():
            q.awaitTermination()
        gold_metrics = summarize_gold_metrics(spark, gold_queries, gold_configs)

    cycle_sec = round(time.monotonic() - t_cycle_start, 2)
    return {
        "cycle_elapsed_sec": cycle_sec,
        "bronze": bronze_prog,
        "silver_quarantine": silver_metrics,
        "gold": gold_metrics,
    }


def verify_layer_consistency(spark: SparkSession, paths: Dict[str, str]) -> Dict[str, Any]:
    """Verify Kafka->Bronze->Silver->Gold invariants: dedup uniqueness, isolation, and KPI totals."""
    silver_df = spark.read.parquet(paths["silver_out"])
    silver_total = int(silver_df.count())
    silver_unique = int(silver_df.select("source", "event_id").distinct().count())
    sources = sorted(r["source"] for r in silver_df.select("source").distinct().collect())

    tumbling_sum = int(
        spark.read.format("delta").load(paths["gold_tumbling_out"]).agg(F.coalesce(F.sum("event_count"), F.lit(0))).collect()[0][0]
    )
    sliding_sum = int(
        spark.read.format("delta").load(paths["gold_sliding_out"]).agg(F.coalesce(F.sum("event_count"), F.lit(0))).collect()[0][0]
    )
    session_sum = int(
        spark.read.format("delta").load(paths["gold_session_out"]).agg(F.coalesce(F.sum("event_count"), F.lit(0))).collect()[0][0]
    )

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
    """Execute 3-phase Kafka->Bronze->Silver->Gold checkpoint recovery experiment under outage."""
    base = experiment_base.rstrip("/")
    paths = {
        "bronze_out": f"{base}/bronze",
        "bronze_ckpt": f"{base}/checkpoints/bronze",
        "console_ckpt": f"/tmp/minicrm-recovery-console-{os.getpid()}",
        "silver_out": f"{base}/silver",
        "silver_ckpt": f"{base}/checkpoints/silver",
        "quarantine_out": f"{base}/quarantine",
        "quarantine_ckpt": f"{base}/checkpoints/quarantine",
        "gold_tumbling_out": f"{base}/gold/kpi_tumbling_10m",
        "gold_tumbling_ckpt": f"{base}/checkpoints/gold/kpi_tumbling_10m",
        "gold_sliding_out": f"{base}/gold/kpi_sliding_10m_5m",
        "gold_sliding_ckpt": f"{base}/checkpoints/gold/kpi_sliding_10m_5m",
        "gold_session_out": f"{base}/gold/kpi_session_5m",
        "gold_session_ckpt": f"{base}/checkpoints/gold/kpi_session_5m",
    }

    initial_offsets = get_topic_end_offsets(spark, brokers, topic)
    starting_offsets = json.dumps({topic: initial_offsets})

    if baseline_callback is not None:
        baseline_callback()

    if baseline_warmup_seconds > 0:
        logger.info("Allowing producer warmup for %ss before Phase 1 baseline pass", baseline_warmup_seconds)
        time.sleep(baseline_warmup_seconds)

    phase1_kafka_end = get_topic_end_offsets(spark, brokers, topic)
    phase1 = _run_pipeline_cycle(
        spark,
        brokers=brokers,
        topic=topic,
        starting_offsets=starting_offsets,
        paths=paths,
        watermark_delay=watermark_delay,
    )

    logger.info("Phase 2: Stopping all streaming queries for %ss while producer continues", outage_seconds)
    outage_start = time.monotonic()
    if outage_callback is not None:
        outage_callback()
    if outage_seconds > 0:
        time.sleep(outage_seconds)
    actual_outage_sec = round(time.monotonic() - outage_start, 2)
    outage_kafka_end = get_topic_end_offsets(spark, brokers, topic)

    logger.info("Phase 3: Restarting Bronze, Silver, and Gold from existing checkpoints")
    phase3 = _run_pipeline_cycle(
        spark,
        brokers=brokers,
        topic=topic,
        starting_offsets=starting_offsets,
        paths=paths,
        watermark_delay=watermark_delay,
    )

    consistency = verify_layer_consistency(spark, paths)
    p1_offsets = _parse_offsets_json(phase1["bronze"].get("latest_end_offsets"))
    p3_offsets = _parse_offsets_json(phase3["bronze"].get("latest_end_offsets"))

    expected_p1_rows = sum(max(0, p1_offsets.get(p, 0) - initial_offsets.get(p, 0)) for p in ("0", "1", "2"))
    expected_p3_rows = sum(max(0, p3_offsets.get(p, 0) - p1_offsets.get(p, 0)) for p in ("0", "1", "2"))

    return {
        "experiment_base": base,
        "initial_kafka_offsets": initial_offsets,
        "phase1_kafka_offsets_before_run": phase1_kafka_end,
        "phase1_committed_offsets": p1_offsets,
        "outage_seconds_configured": outage_seconds,
        "outage_seconds_actual": actual_outage_sec,
        "outage_kafka_end_offsets": outage_kafka_end,
        "phase3_committed_offsets": p3_offsets,
        "kafka_offset_recovery": {
            "phase1_expected_rows": expected_p1_rows,
            "phase1_bronze_input_rows": phase1["bronze"]["total_input_rows"],
            "phase3_catchup_expected_rows": expected_p3_rows,
            "phase3_bronze_catchup_rows": phase3["bronze"]["total_input_rows"],
            "exact_offset_continuity": (
                phase1["bronze"]["total_input_rows"] == expected_p1_rows
                and phase3["bronze"]["total_input_rows"] == expected_p3_rows
            ),
        },
        "phase1": phase1,
        "phase3_recovery": phase3,
        "consistency": consistency,
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="minicrm-recovery-experiment",
        description="Run CRM-18 2-minute outage & checkpoint recovery experiment across Bronze, Silver, and Gold.",
    )
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--brokers", default=os.getenv("KAFKA_BOOTSTRAP_SERVERS", "kafka:9092"))
    p.add_argument("--topic", default=os.getenv("KAFKA_TOPIC", "saas_events"))
    p.add_argument("--experiment-base", default="s3a://minicrm-datalake/experiments/crm18_recovery")
    p.add_argument("--outage-seconds", type=int, default=120)
    p.add_argument("--warmup-seconds", type=int, default=10)
    p.add_argument("--watermark", default=os.getenv("STREAM_WATERMARK_DELAY", "10 minutes"))
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    spark = create_gold_spark_session(args.master, "MiniCRM-CRM18-Recovery-Experiment")
    try:
        report = run_recovery_experiment(
            spark,
            brokers=args.brokers,
            topic=args.topic,
            experiment_base=args.experiment_base,
            outage_seconds=args.outage_seconds,
            baseline_warmup_seconds=args.warmup_seconds,
            watermark_delay=args.watermark,
        )
        print(json.dumps(report, indent=2))
    finally:
        spark.stop()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
