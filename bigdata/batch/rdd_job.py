from __future__ import annotations

import argparse
import json
import logging
import os
import sys
import time
from typing import Any, Dict, List, Optional, Tuple

from pyspark import SparkConf, SparkContext, StorageLevel

try:
    from bigdata.batch.parser import parse_event_line, parse_tenant_line
except ImportError:
    from parser import parse_event_line, parse_tenant_line  # type: ignore[no-redef]

logger = logging.getLogger("minicrm.batch")


def _merge_tenant_stats(
    item: Tuple[str, Tuple[Dict[str, Any], Optional[Dict[str, Any]]]]
) -> Dict[str, Any]:
    tenant_id, (metrics, meta) = item
    merged = {
        "tenant_id": tenant_id,
        "tenant_code": meta["tenant_code"] if meta else "",
        "sector": meta["sector"] if meta else "UNKNOWN",
        "plan": meta["plan"] if meta else "UNKNOWN",
        "operation_count": metrics["operation_count"],
        "total_duration_ms": metrics["total_duration_ms"],
        "avg_duration_ms": metrics["avg_duration_ms"],
    }
    return merged


def _build_tenant_metrics(item: Tuple[str, Tuple[int, int]]) -> Tuple[str, Dict[str, Any]]:
    tenant_id, (count, total_dur) = item
    return (
        tenant_id,
        {
            "tenant_id": tenant_id,
            "operation_count": count,
            "total_duration_ms": total_dur,
            "avg_duration_ms": round(total_dur / float(count), 2) if count > 0 else 0.0,
        },
    )


def analyze_events_rdd(
    sc: SparkContext,
    events_path: str,
    tenants_path: Optional[str] = None,
    *,
    num_partitions: Optional[int] = None,
    top_n: int = 5,
) -> Dict[str, Any]:
    """Execute the pure PySpark RDD parsing, deduplication, aggregation, and diagnostics pipeline."""
    start_total = time.monotonic()

    raw_lines_acc = sc.accumulator(0)
    invalid_lines_acc = sc.accumulator(0)

    raw_rdd = sc.textFile(events_path, minPartitions=num_partitions)
    input_partitions = raw_rdd.getNumPartitions()

    working_rdd = (
        raw_rdd.repartition(num_partitions)
        if num_partitions is not None and input_partitions != num_partitions
        else raw_rdd
    )

    def _parse_and_track(line: str):
        raw_lines_acc.add(1)
        parsed = parse_event_line(line)
        if parsed is None:
            invalid_lines_acc.add(1)
            return None
        return parsed

    valid_rdd = working_rdd.map(_parse_and_track).filter(lambda ev: ev is not None)

    # Deduplicate by event_id across partitions via wide shuffle (reduceByKey).
    deduped_rdd = (
        valid_rdd.map(lambda ev: (ev.event_id, ev))
        .reduceByKey(lambda a, _b: a)
        .map(lambda kv: kv[1])
    )

    # Action 1 (uncached): triggers full lineage scan from textFile and populates accumulators.
    t0 = time.monotonic()
    unique_count = deduped_rdd.count()
    uncached_stage_sec = round(time.monotonic() - t0, 4)

    # Persist deduplicated RDD in MEMORY_AND_DISK so subsequent branches avoid re-parsing JSON.
    deduped_rdd.persist(StorageLevel.MEMORY_AND_DISK)

    # Status breakdown across unique events (cached read #1).
    t1 = time.monotonic()
    status_counts_list = (
        deduped_rdd.map(lambda ev: (ev.status, 1))
        .reduceByKey(lambda a, b: a + b)
        .collect()
    )
    status_counts = {k: int(v) for k, v in status_counts_list}

    # Filter SUCCESS events with tenant_id and aggregate counts & durations per tenant.
    success_rdd = deduped_rdd.filter(
        lambda ev: ev.status == "SUCCESS" and ev.tenant_id is not None
    )
    tenant_agg_rdd = (
        success_rdd.map(lambda ev: (ev.tenant_id, (1, ev.duration_ms)))
        .reduceByKey(lambda a, b: (a[0] + b[0], a[1] + b[1]))
        .map(_build_tenant_metrics)
    )

    if tenants_path and os.path.exists(tenants_path):
        tenants_rdd = (
            sc.textFile(tenants_path, minPartitions=2)
            .map(parse_tenant_line)
            .filter(lambda item: item is not None)
        )
        final_tenants_rdd = tenant_agg_rdd.leftOuterJoin(tenants_rdd).map(
            _merge_tenant_stats
        )
    else:
        final_tenants_rdd = tenant_agg_rdd.map(
            lambda kv: {
                "tenant_id": kv[1]["tenant_id"],
                "tenant_code": "",
                "sector": "UNKNOWN",
                "plan": "UNKNOWN",
                "operation_count": kv[1]["operation_count"],
                "total_duration_ms": kv[1]["total_duration_ms"],
                "avg_duration_ms": kv[1]["avg_duration_ms"],
            }
        )

    final_tenants_rdd.persist(StorageLevel.MEMORY_AND_DISK)

    # Action: select Top-N most active tenants using distributed priority heap (takeOrdered).
    top_tenants: List[Dict[str, Any]] = final_tenants_rdd.takeOrdered(
        top_n,
        key=lambda row: (-row["operation_count"], -row["total_duration_ms"], row["tenant_id"]),
    )

    active_tenants_count = final_tenants_rdd.count()
    global_totals = final_tenants_rdd.map(
        lambda r: (r["operation_count"], r["total_duration_ms"])
    ).reduce(lambda a, b: (a[0] + b[0], a[1] + b[1])) if active_tenants_count > 0 else (0, 0)

    cached_analytics_sec = round(time.monotonic() - t1, 4)

    # Partition sizing and RDD lineage diagnostics.
    partition_sizes = deduped_rdd.glom().map(len).collect()
    lineage_debug = final_tenants_rdd.toDebugString().decode("utf-8")

    final_tenants_rdd.unpersist()
    deduped_rdd.unpersist()

    raw_count = int(raw_lines_acc.value)
    invalid_count = int(invalid_lines_acc.value)
    valid_count = max(0, raw_count - invalid_count)
    duplicate_count = max(0, valid_count - int(unique_count))
    total_elapsed_sec = round(time.monotonic() - start_total, 4)

    return {
        "input_path": events_path,
        "tenants_path": tenants_path or "",
        "spark_master": sc.master,
        "default_parallelism": sc.defaultParallelism,
        "counts": {
            "raw_lines": raw_count,
            "invalid_lines": invalid_count,
            "valid_events": valid_count,
            "unique_events": int(unique_count),
            "duplicates_removed": duplicate_count,
            "status_breakdown": status_counts,
            "active_tenants": int(active_tenants_count),
            "successful_operations": int(global_totals[0]),
            "total_success_duration_ms": int(global_totals[1]),
            "avg_success_duration_ms": (
                round(global_totals[1] / float(global_totals[0]), 2)
                if global_totals[0] > 0
                else 0.0
            ),
        },
        "top_tenants": top_tenants,
        "partitioning": {
            "input_partitions": int(input_partitions),
            "working_partitions": len(partition_sizes),
            "partition_record_counts": [int(n) for n in partition_sizes],
        },
        "performance": {
            "uncached_dedup_stage_sec": uncached_stage_sec,
            "cached_analytics_sec": cached_analytics_sec,
            "total_elapsed_sec": total_elapsed_sec,
        },
        "lineage_debug": lineage_debug,
    }


def _create_spark_context(master: str, app_name: str) -> SparkContext:
    conf = SparkConf().setMaster(master).setAppName(app_name)
    sc = SparkContext.getOrCreate(conf=conf)
    sc.setLogLevel("WARN")
    parser_file = os.path.join(os.path.dirname(os.path.abspath(__file__)), "parser.py")
    if os.path.exists(parser_file):
        sc.addPyFile(parser_file)
    return sc


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="minicrm-spark-rdd-batch",
        description="MiniCRM distributed Spark RDD batch analytics over JSONL SaaS events.",
    )
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("SPARK_APP_NAME", "MiniCRM-RDD-Batch"))
    p.add_argument(
        "--input",
        default=os.getenv(
            "BATCH_INPUT_EVENTS",
            "/opt/minicrm/bigdata/datasets/historical_events.jsonl",
        ),
    )
    p.add_argument(
        "--tenants",
        default=os.getenv(
            "BATCH_INPUT_TENANTS",
            "/opt/minicrm/bigdata/datasets/tenants.jsonl",
        ),
    )
    p.add_argument(
        "--output",
        default=os.getenv(
            "BATCH_OUTPUT_SUMMARY",
            "/opt/minicrm/bigdata/datasets/batch_summary.json",
        ),
    )
    p.add_argument(
        "--partitions",
        type=int,
        default=int(os.getenv("BATCH_PARTITIONS", "4")),
    )
    p.add_argument(
        "--top-n",
        type=int,
        default=int(os.getenv("BATCH_TOP_N", "5")),
    )
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    if args.partitions < 1:
        raise ValueError("--partitions must be >= 1")
    if args.top_n < 1:
        raise ValueError("--top-n must be >= 1")

    sc = _create_spark_context(args.master, args.app_name)
    try:
        summary = analyze_events_rdd(
            sc,
            args.input,
            args.tenants,
            num_partitions=args.partitions,
            top_n=args.top_n,
        )
    finally:
        sc.stop()

    if args.output:
        os.makedirs(os.path.dirname(os.path.abspath(args.output)), exist_ok=True)
        with open(args.output, "w", encoding="utf-8") as fh:
            json.dump(summary, fh, indent=2)
            fh.write("\n")

    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
