from __future__ import annotations

import argparse
from contextlib import redirect_stdout
import io
import json
import logging
import os
from pathlib import Path
import sys
import time
from typing import Any, Dict, List, Optional

from pyspark import StorageLevel
from pyspark.sql import DataFrame, SparkSession, functions as F
from pyspark.sql.types import StringType

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from bigdata.common import (
    UUID_REGEX,
    VALID_STATUSES,
    classify_duration_ms,
    create_spark_session,
    get_activity_event_schema,
    get_tenant_schema,
)

logger = logging.getLogger("minicrm.part3_sql")


def capture_explain(df: DataFrame, extended: bool = True) -> str:
    """Capture Spark Catalyst & Tungsten query execution plans."""
    buf = io.StringIO()
    with redirect_stdout(buf):
        df.explain(extended=extended)
    return buf.getvalue().strip()


def compute_group_metrics_df(df: DataFrame, group_cols: List[str]) -> DataFrame:
    """Aggregate KPI counts, rates, durations, and latency buckets with the DataFrame API."""
    return (
        df.groupBy(*group_cols)
        .agg(
            F.count("*").cast("long").alias("total_operations"),
            F.sum(F.when(F.col("status") == "SUCCESS", 1).otherwise(0)).cast("long").alias("success_count"),
            F.sum(F.when(F.col("status") == "FAILURE", 1).otherwise(0)).cast("long").alias("failure_count"),
            F.sum(F.when(F.col("status") == "DENIED", 1).otherwise(0)).cast("long").alias("denied_count"),
            F.sum(F.when(F.col("latency_bucket") == "FAST", 1).otherwise(0)).cast("long").alias("fast_count"),
            F.sum(F.when(F.col("latency_bucket") == "MEDIUM", 1).otherwise(0)).cast("long").alias("medium_count"),
            F.sum(F.when(F.col("latency_bucket") == "SLOW", 1).otherwise(0)).cast("long").alias("slow_count"),
            F.round(F.avg("duration_ms"), 2).alias("avg_duration_ms"),
            F.coalesce(
                F.sum(F.when(F.col("status") == "SUCCESS", F.col("duration_ms")).otherwise(F.lit(0))), F.lit(0)
            )
            .cast("long")
            .alias("total_success_duration_ms"),
            F.round(F.avg(F.when(F.col("status") == "SUCCESS", F.col("duration_ms"))), 2).alias(
                "avg_success_duration_ms"
            ),
        )
        .withColumn("success_rate_pct", F.round(F.col("success_count") * F.lit(100.0) / F.col("total_operations"), 2))
        .withColumn(
            "error_rate_pct",
            F.round((F.col("failure_count") + F.col("denied_count")) * F.lit(100.0) / F.col("total_operations"), 2),
        )
    )


def build_group_sql(view_name: str, group_cols: List[str], order_by: str) -> str:
    cols = ", ".join(group_cols)
    return f"""
        SELECT {cols},
            COUNT(*) AS total_operations,
            SUM(CASE WHEN status = 'SUCCESS' THEN 1 ELSE 0 END) AS success_count,
            SUM(CASE WHEN status = 'FAILURE' THEN 1 ELSE 0 END) AS failure_count,
            SUM(CASE WHEN status = 'DENIED' THEN 1 ELSE 0 END) AS denied_count,
            SUM(CASE WHEN latency_bucket = 'FAST' THEN 1 ELSE 0 END) AS fast_count,
            SUM(CASE WHEN latency_bucket = 'MEDIUM' THEN 1 ELSE 0 END) AS medium_count,
            SUM(CASE WHEN latency_bucket = 'SLOW' THEN 1 ELSE 0 END) AS slow_count,
            ROUND(CAST(AVG(duration_ms) AS DOUBLE), 2) AS avg_duration_ms,
            COALESCE(SUM(CASE WHEN status = 'SUCCESS' THEN duration_ms ELSE 0 END), 0) AS total_success_duration_ms,
            ROUND(CAST(AVG(CASE WHEN status = 'SUCCESS' THEN duration_ms END) AS DOUBLE), 2) AS avg_success_duration_ms,
            CAST(ROUND(SUM(CASE WHEN status = 'SUCCESS' THEN 1 ELSE 0 END) * 100.0 / COUNT(*), 2) AS DOUBLE) AS success_rate_pct,
            CAST(ROUND(SUM(CASE WHEN status IN ('FAILURE', 'DENIED') THEN 1 ELSE 0 END) * 100.0 / COUNT(*), 2) AS DOUBLE) AS error_rate_pct
        FROM {view_name}
        GROUP BY {cols}
        ORDER BY {order_by}
    """


def analyze_events_df_sql(
    spark: SparkSession,
    events_path: str,
    tenants_path: str,
    *,
    parquet_events_dir: Optional[str] = None,
    parquet_tenants_dir: Optional[str] = None,
    rdd_summary_path: Optional[str] = None,
    top_n: int = 5,
    run_udf_benchmark: bool = True,
) -> Dict[str, Any]:
    """Run Part 3 DataFrames & Spark SQL analytics, explain(True), native vs UDF benchmark, and Parquet export."""
    start_total = time.monotonic()

    raw_schema = get_activity_event_schema().add("_corrupt_record", StringType(), True)
    raw_df = (
        spark.read.schema(raw_schema)
        .option("mode", "PERMISSIVE")
        .option("columnNameOfCorruptRecord", "_corrupt_record")
        .json(events_path)
    )
    tenants_df = (
        spark.read.schema(get_tenant_schema())
        .json(tenants_path)
        .withColumn("tenant_id", F.lower(F.trim(F.col("tenant_id"))))
        .filter(F.col("tenant_id").rlike(UUID_REGEX))
        .dropDuplicates(["tenant_id"])
    )

    cleaned_df = (
        raw_df.withColumn("event_id", F.lower(F.trim(F.col("event_id"))))
        .withColumn("tenant_id", F.when(F.col("tenant_id").isNotNull(), F.lower(F.trim(F.col("tenant_id")))))
        .withColumn("event_timestamp", F.expr("try_to_timestamp(event_time)"))
        .withColumn("event_date", F.to_date(F.col("event_timestamp")))
    )
    valid_filter = (
        F.col("_corrupt_record").isNull()
        & F.col("event_id").rlike(UUID_REGEX)
        & (F.col("tenant_id").isNull() | F.col("tenant_id").rlike(UUID_REGEX))
        & F.col("status").isin(*VALID_STATUSES)
        & F.col("resource_type").isNotNull()
        & (F.length(F.trim(F.col("resource_type"))) > 0)
        & F.col("action").isNotNull()
        & (F.length(F.trim(F.col("action"))) > 0)
        & F.col("duration_ms").isNotNull()
        & (F.col("duration_ms") >= 0)
        & F.col("event_timestamp").isNotNull()
    )

    raw_count = int(raw_df.select("event_id", "_corrupt_record").count())
    valid_df = cleaned_df.filter(valid_filter).drop("_corrupt_record").persist(StorageLevel.MEMORY_AND_DISK)
    valid_count = int(valid_df.count())
    deduped_df = valid_df.dropDuplicates(["event_id"])
    valid_df.unpersist()

    enriched_df = (
        deduped_df.withColumn(
            "latency_bucket",
            F.when(F.col("duration_ms") < 200, F.lit("FAST"))
            .when(F.col("duration_ms") <= 500, F.lit("MEDIUM"))
            .otherwise(F.lit("SLOW")),
        )
        .join(
            F.broadcast(tenants_df.select("tenant_id", "tenant_code", "sector", "plan", "monthly_price_usd", "max_seats")),
            on="tenant_id",
            how="left",
        )
        .withColumn("sector", F.coalesce(F.col("sector"), F.lit("UNKNOWN")))
        .withColumn("plan", F.coalesce(F.col("plan"), F.lit("UNKNOWN")))
        .withColumn("tenant_code", F.coalesce(F.col("tenant_code"), F.lit("")))
        .persist(StorageLevel.MEMORY_AND_DISK)
    )

    t_analytics = time.monotonic()
    unique_events = int(enriched_df.count())
    enriched_df.createOrReplaceTempView("events_enriched")
    tenants_df.createOrReplaceTempView("tenants")

    tenant_metrics_df = compute_group_metrics_df(
        enriched_df.filter(F.col("tenant_id").isNotNull()), ["tenant_id", "tenant_code", "sector", "plan"]
    ).orderBy(F.col("success_count").desc(), F.col("total_success_duration_ms").desc(), F.col("tenant_id").asc())
    sector_metrics_df = compute_group_metrics_df(enriched_df, ["sector"]).orderBy(
        F.col("total_operations").desc(), F.col("sector").asc()
    )
    plan_metrics_df = compute_group_metrics_df(enriched_df, ["plan"]).orderBy(
        F.col("total_operations").desc(), F.col("plan").asc()
    )
    latency_df = (
        enriched_df.groupBy("latency_bucket")
        .agg(F.count("*").cast("long").alias("event_count"), F.round(F.avg("duration_ms"), 2).alias("avg_duration_ms"))
        .withColumn("share_pct", F.round(F.col("event_count") * F.lit(100.0) / F.lit(unique_events), 2))
        .orderBy(F.col("event_count").desc())
    )

    top_tenants = [r.asDict(recursive=True) for r in tenant_metrics_df.limit(top_n).collect()]
    sector_metrics = [r.asDict(recursive=True) for r in sector_metrics_df.collect()]
    plan_metrics = [r.asDict(recursive=True) for r in plan_metrics_df.collect()]
    latency_dist = [r.asDict(recursive=True) for r in latency_df.collect()]

    sql_top_tenants = [
        r.asDict(recursive=True)
        for r in spark.sql(
            build_group_sql(
                "(SELECT * FROM events_enriched WHERE tenant_id IS NOT NULL)",
                ["tenant_id", "tenant_code", "sector", "plan"],
                "success_count DESC, total_success_duration_ms DESC, tenant_id ASC",
            )
        )
        .limit(top_n)
        .collect()
    ]
    sql_sector_metrics = [
        r.asDict(recursive=True)
        for r in spark.sql(build_group_sql("events_enriched", ["sector"], "total_operations DESC, sector ASC")).collect()
    ]
    sql_plan_metrics = [
        r.asDict(recursive=True)
        for r in spark.sql(build_group_sql("events_enriched", ["plan"], "total_operations DESC, plan ASC")).collect()
    ]

    totals_row = enriched_df.agg(
        F.sum(F.when(F.col("status") == "SUCCESS", 1).otherwise(0)).cast("long").alias("successful_operations"),
        F.sum(F.when(F.col("status") == "SUCCESS", F.col("duration_ms")).otherwise(0))
        .cast("long")
        .alias("total_success_duration_ms"),
        F.round(F.avg(F.when(F.col("status") == "SUCCESS", F.col("duration_ms"))), 2).alias("avg_success_duration_ms"),
    ).collect()[0]
    df_analytics_sec = round(time.monotonic() - t_analytics, 4)

    sector_explain = capture_explain(sector_metrics_df, extended=True)
    udf_vs_native: Dict[str, Any] = {}
    if run_udf_benchmark:
        t0 = time.monotonic()
        native_df = deduped_df.withColumn(
            "bucket",
            F.when(F.col("duration_ms") < 200, F.lit("FAST"))
            .when(F.col("duration_ms") <= 500, F.lit("MEDIUM"))
            .otherwise(F.lit("SLOW")),
        ).groupBy("bucket").count()
        native_rows = {r["bucket"]: r["count"] for r in native_df.collect()}
        native_sec = round(time.monotonic() - t0, 4)

        t1 = time.monotonic()
        udf_df = deduped_df.withColumn("bucket", F.udf(classify_duration_ms, StringType())(F.col("duration_ms"))).groupBy("bucket").count()
        udf_rows = {r["bucket"]: r["count"] for r in udf_df.collect()}
        udf_sec = round(time.monotonic() - t1, 4)
        udf_vs_native = {
            "native_sec": native_sec,
            "python_udf_sec": udf_sec,
            "identical_counts": native_rows == udf_rows,
            "native_buckets": native_rows,
            "udf_buckets": udf_rows,
            "udf_physical_plan": capture_explain(udf_df, extended=False),
            "native_physical_plan": capture_explain(native_df, extended=False),
        }

    parquet_outputs: Dict[str, str] = {}
    if parquet_events_dir:
        enriched_df.write.mode("overwrite").partitionBy("sector").parquet(parquet_events_dir)
        parquet_outputs["events_dir"] = parquet_events_dir
    if parquet_tenants_dir:
        tenant_metrics_df.write.mode("overwrite").partitionBy("plan").parquet(parquet_tenants_dir)
        parquet_outputs["tenant_metrics_dir"] = parquet_tenants_dir
    enriched_df.unpersist()

    rdd_comparison: Dict[str, Any] = {}
    if rdd_summary_path and os.path.exists(rdd_summary_path):
        with open(rdd_summary_path, "r", encoding="utf-8") as rfh:
            rdd_data = json.load(rfh)
        rc = rdd_data.get("counts", {})
        rdd_comparison = {
            "rdd_total_elapsed_sec": rdd_data.get("performance", {}).get("total_elapsed_sec"),
            "df_total_elapsed_sec": round(time.monotonic() - start_total, 4),
            "unique_events_match": unique_events == rc.get("unique_events"),
            "successful_ops_match": int(totals_row["successful_operations"] or 0) == rc.get("successful_operations"),
            "success_duration_match": int(totals_row["total_success_duration_ms"] or 0) == rc.get("total_success_duration_ms"),
            "top_tenants_match": [t["tenant_id"] for t in top_tenants] == [t["tenant_id"] for t in rdd_data.get("top_tenants", [])[:top_n]],
        }

    return {
        "spark_master": spark.sparkContext.master,
        "spark_version": spark.version,
        "counts": {
            "raw_lines": raw_count,
            "invalid_lines": max(0, raw_count - valid_count),
            "valid_events": valid_count,
            "unique_events": unique_events,
            "duplicates_removed": max(0, valid_count - unique_events),
            "successful_operations": int(totals_row["successful_operations"] or 0),
            "total_success_duration_ms": int(totals_row["total_success_duration_ms"] or 0),
            "avg_success_duration_ms": float(totals_row["avg_success_duration_ms"] or 0.0),
        },
        "df_sql_parity": {
            "top_tenants_equal": top_tenants == sql_top_tenants,
            "sector_metrics_equal": sector_metrics == sql_sector_metrics,
            "plan_metrics_equal": plan_metrics == sql_plan_metrics,
        },
        "top_tenants": top_tenants,
        "sector_metrics": sector_metrics,
        "plan_metrics": plan_metrics,
        "latency_distribution": latency_dist,
        "udf_vs_native": udf_vs_native,
        "parquet_outputs": parquet_outputs,
        "performance": {"df_analytics_sec": df_analytics_sec, "total_elapsed_sec": round(time.monotonic() - start_total, 4)},
        "rdd_comparison": rdd_comparison,
        "sector_explain_extended": sector_explain,
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="minicrm-part3-sql", description="Part 3: Spark SQL & DataFrames analytics.")
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("SQL_APP_NAME", "MiniCRM-Part3-SQL-Analytics"))
    p.add_argument("--events", default=os.getenv("BATCH_INPUT_EVENTS", "/opt/minicrm/bigdata/datasets/historical_events.jsonl"))
    p.add_argument("--tenants", default=os.getenv("BATCH_INPUT_TENANTS", "/opt/minicrm/bigdata/datasets/tenants.jsonl"))
    p.add_argument("--parquet-events", default=os.getenv("SQL_PARQUET_EVENTS_DIR", "/opt/minicrm/bigdata/datasets/parquet/events_enriched"))
    p.add_argument("--parquet-tenants", default=os.getenv("SQL_PARQUET_TENANTS_DIR", "/opt/minicrm/bigdata/datasets/parquet/tenant_metrics"))
    p.add_argument("--rdd-summary", default=os.getenv("BATCH_OUTPUT_SUMMARY", "/opt/minicrm/bigdata/datasets/batch_summary.json"))
    p.add_argument("--output", default=os.getenv("SQL_OUTPUT_SUMMARY", "/opt/minicrm/bigdata/datasets/sql_summary.json"))
    p.add_argument("--top-n", type=int, default=int(os.getenv("BATCH_TOP_N", "5")))
    p.add_argument("--skip-udf-benchmark", action="store_true")
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    spark = create_spark_session(
        args.master, args.app_name, kind="batch", shuffle_partitions=int(os.getenv("SQL_SHUFFLE_PARTITIONS", "8"))
    )
    try:
        summary = analyze_events_df_sql(
            spark,
            args.events,
            args.tenants,
            parquet_events_dir=args.parquet_events,
            parquet_tenants_dir=args.parquet_tenants,
            rdd_summary_path=args.rdd_summary,
            top_n=args.top_n,
            run_udf_benchmark=not args.skip_udf_benchmark,
        )
    finally:
        spark.stop()

    if args.output:
        os.makedirs(os.path.dirname(os.path.abspath(args.output)), exist_ok=True)
        with open(args.output, "w", encoding="utf-8") as fh:
            json.dump(summary, fh, indent=2)
            fh.write("\n")
    print(json.dumps({k: v for k, v in summary.items() if k != "sector_explain_extended"}, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
