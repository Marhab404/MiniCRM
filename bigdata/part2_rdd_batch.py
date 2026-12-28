from __future__ import annotations

import argparse
from datetime import datetime
import json
import logging
import os
from pathlib import Path
import sys
import time
from typing import Any, Dict, List, NamedTuple, Optional, Tuple
import uuid

from pyspark import SparkConf, SparkContext, StorageLevel

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from bigdata.common import REQUIRED_EVENT_FIELDS, VALID_STATUSES

logger = logging.getLogger("minicrm.part2_rdd")


class ParsedEvent(NamedTuple):
    event_id: str
    tenant_id: Optional[str]
    status: str
    duration_ms: int
    resource_type: str
    action: str
    event_time: str


def _is_valid_uuid(raw: Any) -> bool:
    if not isinstance(raw, str) or not raw.strip():
        return False
    try:
        uuid.UUID(raw.strip())
        return True
    except ValueError:
        return False


def _is_valid_iso_timestamp(raw: Any) -> bool:
    if not isinstance(raw, str) or not raw.strip():
        return False
    cleaned = raw.strip()
    if cleaned.endswith("Z"):
        cleaned = cleaned[:-1] + "+00:00"
    try:
        datetime.fromisoformat(cleaned)
        return True
    except ValueError:
        return False


def parse_event_line(raw_line: str) -> Optional[ParsedEvent]:
    """Validate and parse one JSONL ActivityEvent line; returns None for malformed records."""
    if not isinstance(raw_line, str) or not raw_line.strip():
        return None
    try:
        obj = json.loads(raw_line.strip())
    except ValueError:
        return None
    if not isinstance(obj, dict) or any(f not in obj for f in REQUIRED_EVENT_FIELDS):
        return None
    if not _is_valid_uuid(obj["event_id"]):
        return None

    tenant_id: Optional[str] = None
    if obj["tenant_id"] is not None:
        if not _is_valid_uuid(obj["tenant_id"]):
            return None
        tenant_id = str(obj["tenant_id"]).strip().lower()

    status = obj["status"]
    resource_type = obj["resource_type"]
    action = obj["action"]
    duration_ms = obj["duration_ms"]
    if (
        not isinstance(status, str)
        or status not in VALID_STATUSES
        or not isinstance(resource_type, str)
        or not resource_type.strip()
        or not isinstance(action, str)
        or not action.strip()
        or isinstance(duration_ms, bool)
        or not isinstance(duration_ms, int)
        or duration_ms < 0
        or not _is_valid_iso_timestamp(obj["event_time"])
    ):
        return None

    return ParsedEvent(
        event_id=str(obj["event_id"]).strip().lower(),
        tenant_id=tenant_id,
        status=status,
        duration_ms=duration_ms,
        resource_type=resource_type.strip(),
        action=action.strip(),
        event_time=str(obj["event_time"]).strip(),
    )


def parse_tenant_line(raw_line: str) -> Optional[Tuple[str, Dict[str, Any]]]:
    """Parse one tenant reference JSONL line into (tenant_id, dimension metadata)."""
    if not isinstance(raw_line, str) or not raw_line.strip():
        return None
    try:
        obj = json.loads(raw_line)
    except ValueError:
        return None
    if not isinstance(obj, dict) or not _is_valid_uuid(obj.get("tenant_id")):
        return None
    tid = str(obj["tenant_id"]).strip().lower()
    return (
        tid,
        {
            "tenant_code": str(obj.get("tenant_code", "")),
            "sector": str(obj.get("sector", "UNKNOWN")),
            "plan": str(obj.get("plan", "UNKNOWN")),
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
    """Run Part 2 pure SparkCore RDD parsing, deduplication, enrichment, and DAG diagnostics."""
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

    def _parse(line: str) -> Optional[ParsedEvent]:
        raw_lines_acc.add(1)
        parsed = parse_event_line(line)
        if parsed is None:
            invalid_lines_acc.add(1)
        return parsed

    deduped_rdd = (
        working_rdd.map(_parse)
        .filter(lambda ev: ev is not None)
        .map(lambda ev: (ev.event_id, ev))
        .reduceByKey(lambda a, _b: a)
        .map(lambda kv: kv[1])
    )

    t0 = time.monotonic()
    unique_count = int(deduped_rdd.count())
    uncached_sec = round(time.monotonic() - t0, 4)

    deduped_rdd.persist(StorageLevel.MEMORY_AND_DISK)

    t1 = time.monotonic()
    status_counts = {
        k: int(v)
        for k, v in deduped_rdd.map(lambda ev: (ev.status, 1)).reduceByKey(lambda a, b: a + b).collect()
    }

    tenant_agg_rdd = (
        deduped_rdd.filter(lambda ev: ev.status == "SUCCESS" and ev.tenant_id is not None)
        .map(lambda ev: (ev.tenant_id, (1, ev.duration_ms)))
        .reduceByKey(lambda a, b: (a[0] + b[0], a[1] + b[1]))
        .map(
            lambda kv: (
                kv[0],
                {
                    "tenant_id": kv[0],
                    "operation_count": kv[1][0],
                    "total_duration_ms": kv[1][1],
                    "avg_duration_ms": round(kv[1][1] / float(kv[1][0]), 2) if kv[1][0] > 0 else 0.0,
                },
            )
        )
    )

    if tenants_path and os.path.exists(tenants_path):
        tenants_rdd = sc.textFile(tenants_path, minPartitions=2).map(parse_tenant_line).filter(lambda x: x is not None)
        final_tenants_rdd = tenant_agg_rdd.leftOuterJoin(tenants_rdd).map(
            lambda item: {
                "tenant_id": item[0],
                "tenant_code": item[1][1]["tenant_code"] if item[1][1] else "",
                "sector": item[1][1]["sector"] if item[1][1] else "UNKNOWN",
                "plan": item[1][1]["plan"] if item[1][1] else "UNKNOWN",
                **{k: item[1][0][k] for k in ("operation_count", "total_duration_ms", "avg_duration_ms")},
            }
        )
    else:
        final_tenants_rdd = tenant_agg_rdd.map(
            lambda kv: {"tenant_code": "", "sector": "UNKNOWN", "plan": "UNKNOWN", **kv[1]}
        )

    final_tenants_rdd.persist(StorageLevel.MEMORY_AND_DISK)
    top_tenants = final_tenants_rdd.takeOrdered(
        top_n, key=lambda r: (-r["operation_count"], -r["total_duration_ms"], r["tenant_id"])
    )
    active_tenants = int(final_tenants_rdd.count())
    global_totals = (
        final_tenants_rdd.map(lambda r: (r["operation_count"], r["total_duration_ms"])).reduce(
            lambda a, b: (a[0] + b[0], a[1] + b[1])
        )
        if active_tenants > 0
        else (0, 0)
    )
    cached_sec = round(time.monotonic() - t1, 4)

    partition_sizes = [int(n) for n in deduped_rdd.glom().map(len).collect()]
    lineage_debug = final_tenants_rdd.toDebugString().decode("utf-8")
    final_tenants_rdd.unpersist()
    deduped_rdd.unpersist()

    raw_count = int(raw_lines_acc.value)
    invalid_count = int(invalid_lines_acc.value)
    valid_count = max(0, raw_count - invalid_count)

    return {
        "input_path": events_path,
        "tenants_path": tenants_path or "",
        "spark_master": sc.master,
        "default_parallelism": sc.defaultParallelism,
        "counts": {
            "raw_lines": raw_count,
            "invalid_lines": invalid_count,
            "valid_events": valid_count,
            "unique_events": unique_count,
            "duplicates_removed": max(0, valid_count - unique_count),
            "status_breakdown": status_counts,
            "active_tenants": active_tenants,
            "successful_operations": int(global_totals[0]),
            "total_success_duration_ms": int(global_totals[1]),
            "avg_success_duration_ms": round(global_totals[1] / float(global_totals[0]), 2) if global_totals[0] > 0 else 0.0,
        },
        "top_tenants": top_tenants,
        "partitioning": {
            "input_partitions": int(input_partitions),
            "working_partitions": len(partition_sizes),
            "partition_record_counts": partition_sizes,
        },
        "performance": {
            "uncached_dedup_stage_sec": uncached_sec,
            "cached_analytics_sec": cached_sec,
            "total_elapsed_sec": round(time.monotonic() - start_total, 4),
        },
        "lineage_debug": lineage_debug,
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="minicrm-part2-rdd", description="Part 2: SparkCore & RDD batch analytics.")
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("SPARK_APP_NAME", "MiniCRM-Part2-RDD-Batch"))
    p.add_argument("--input", default=os.getenv("BATCH_INPUT_EVENTS", "/opt/minicrm/bigdata/datasets/historical_events.jsonl"))
    p.add_argument("--tenants", default=os.getenv("BATCH_INPUT_TENANTS", "/opt/minicrm/bigdata/datasets/tenants.jsonl"))
    p.add_argument("--output", default=os.getenv("BATCH_OUTPUT_SUMMARY", "/opt/minicrm/bigdata/datasets/batch_summary.json"))
    p.add_argument("--partitions", type=int, default=int(os.getenv("BATCH_PARTITIONS", "4")))
    p.add_argument("--top-n", type=int, default=int(os.getenv("BATCH_TOP_N", "5")))
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    if args.partitions < 1 or args.top_n < 1:
        raise ValueError("--partitions and --top-n must be >= 1")

    sc = SparkContext.getOrCreate(conf=SparkConf().setMaster(args.master).setAppName(args.app_name))
    sc.setLogLevel("WARN")
    for mod in ("common.py", "part2_rdd_batch.py"):
        mod_path = os.path.join(os.path.dirname(os.path.abspath(__file__)), mod)
        if os.path.exists(mod_path):
            sc.addPyFile(mod_path)
    try:
        summary = analyze_events_rdd(sc, args.input, args.tenants, num_partitions=args.partitions, top_n=args.top_n)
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
