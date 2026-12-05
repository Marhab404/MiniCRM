from __future__ import annotations

import argparse
from contextlib import redirect_stdout
import io
import json
import logging
import os
import sys
import time
from typing import Any, Dict, List, Optional

from pyspark import StorageLevel
from pyspark.sql import DataFrame, SparkSession, functions as F
from pyspark.sql.types import StringType

try:
    from bigdata.batch.schemas import (
        UUID_REGEX,
        VALID_STATUSES,
        classify_duration_ms,
        get_event_read_schema,
        get_tenant_schema,
    )
except ImportError:
    from schemas import (  # type: ignore[no-redef]
        UUID_REGEX,
        VALID_STATUSES,
        classify_duration_ms,
        get_event_read_schema,
        get_tenant_schema,
    )

logger = logging.getLogger("minicrm.batch.sql")


def capture_explain(df: DataFrame, extended: bool = True) -> str:
    """Capture Spark query execution plans (parsed, analyzed, optimized, physical)."""
    buf = io.StringIO()
    with redirect_stdout(buf):
        df.explain(extended=extended)
    return buf.getvalue().strip()


def compute_group_metrics_df(df: DataFrame, group_cols: List[str]) -> DataFrame:
    """Aggregate counts, success/error rates, duration stats, and latency buckets via DataFrame API."""
    return (
        df.groupBy(*group_cols)
        .agg(
            F.count("*").cast("long").alias("total_operations"),
            F.sum(F.when(F.col("status") == "SUCCESS", 1).otherwise(0))
            .cast("long")
            .alias("success_count"),
            F.sum(F.when(F.col("status") == "FAILURE", 1).otherwise(0))
            .cast("long")
            .alias("failure_count"),
            F.sum(F.when(F.col("status") == "DENIED", 1).otherwise(0))
            .cast("long")
            .alias("denied_count"),
            F.sum(F.when(F.col("latency_bucket") == "FAST", 1).otherwise(0))
            .cast("long")
            .alias("fast_count"),
            F.sum(F.when(F.col("latency_bucket") == "MEDIUM", 1).otherwise(0))
            .cast("long")
            .alias("medium_count"),
            F.sum(F.when(F.col("latency_bucket") == "SLOW", 1).otherwise(0))
            .cast("long")
            .alias("slow_count"),
            F.round(F.avg("duration_ms"), 2).alias("avg_duration_ms"),
            F.coalesce(
                F.sum(
                    F.when(
                        F.col("status") == "SUCCESS", F.col("duration_ms")
                    ).otherwise(F.lit(0))
                ),
                F.lit(0),
            )
            .cast("long")
            .alias("total_success_duration_ms"),
            F.round(
                F.avg(F.when(F.col("status") == "SUCCESS", F.col("duration_ms"))),
                2,
            ).alias("avg_success_duration_ms"),
        )
        .withColumn(
            "success_rate_pct",
            F.round(
                F.col("success_count") * F.lit(100.0) / F.col("total_operations"), 2
            ),
        )
        .withColumn(
            "error_rate_pct",
            F.round(
                (F.col("failure_count") + F.col("denied_count"))
                * F.lit(100.0)
                / F.col("total_operations"),
                2,
            ),
        )
    )


def build_group_sql(view_name: str, group_cols: List[str], order_by: str) -> str:
    select_cols = ", ".join(group_cols)
    group_by = ", ".join(group_cols)
    return f"""
        SELECT
            {select_cols},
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
        GROUP BY {group_by}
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
    """Run full DataFrames & Spark SQL analytical workflow, benchmarks, plans, and Parquet export."""
    start_total = time.monotonic()

    raw_df = (
        spark.read.schema(get_event_read_schema())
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

    # Clean, parse timestamp safely under ANSI mode, and filter invalid records.
    cleaned_df = (
        raw_df.withColumn("event_id", F.lower(F.trim(F.col("event_id"))))
        .withColumn(
            "tenant_id",
            F.when(
                F.col("tenant_id").isNotNull(), F.lower(F.trim(F.col("tenant_id")))
            ),
        )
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

    raw_count = raw_df.select("event_id", "_corrupt_record").count()
    valid_df = cleaned_df.filter(valid_filter).drop("_corrupt_record")
    valid_df.persist(StorageLevel.MEMORY_AND_DISK)
    valid_count = valid_df.count()
    invalid_count = max(0, raw_count - valid_count)

    deduped_df = valid_df.dropDuplicates(["event_id"])
    valid_df.unpersist()

    # Classify execution duration with native Catalyst expression & join tenant dimension via broadcast.
    native_classified_df = deduped_df.withColumn(
        "latency_bucket",
        F.when(F.col("duration_ms") < 200, F.lit("FAST"))
        .when(F.col("duration_ms") <= 500, F.lit("MEDIUM"))
        .otherwise(F.lit("SLOW")),
    )

    enriched_df = (
        native_classified_df.join(
            F.broadcast(
                tenants_df.select(
                    "tenant_id",
                    "tenant_code",
                    "sector",
                    "plan",
                    "monthly_price_usd",
                    "max_seats",
                )
            ),
            on="tenant_id",
            how="left",
        )
        .withColumn("sector", F.coalesce(F.col("sector"), F.lit("UNKNOWN")))
        .withColumn("plan", F.coalesce(F.col("plan"), F.lit("UNKNOWN")))
        .withColumn("tenant_code", F.coalesce(F.col("tenant_code"), F.lit("")))
    )
    enriched_df.persist(StorageLevel.MEMORY_AND_DISK)

    t_analytics_start = time.monotonic()
    unique_events = enriched_df.count()
    duplicates_removed = max(0, valid_count - unique_events)

    enriched_df.createOrReplaceTempView("events_enriched")
    tenants_df.createOrReplaceTempView("tenants")

    # DataFrame API analytical tables.
    tenant_metrics_df = compute_group_metrics_df(
        enriched_df.filter(F.col("tenant_id").isNotNull()),
        ["tenant_id", "tenant_code", "sector", "plan"],
    ).orderBy(
        F.col("success_count").desc(),
        F.col("total_success_duration_ms").desc(),
        F.col("tenant_id").asc(),
    )
    sector_metrics_df = compute_group_metrics_df(enriched_df, ["sector"]).orderBy(
        F.col("total_operations").desc(), F.col("sector").asc()
    )
    plan_metrics_df = compute_group_metrics_df(enriched_df, ["plan"]).orderBy(
        F.col("total_operations").desc(), F.col("plan").asc()
    )
    latency_df = (
        enriched_df.groupBy("latency_bucket")
        .agg(
            F.count("*").cast("long").alias("event_count"),
            F.round(F.avg("duration_ms"), 2).alias("avg_duration_ms"),
        )
        .withColumn(
            "share_pct",
            F.round(F.col("event_count") * F.lit(100.0) / F.lit(unique_events), 2),
        )
        .orderBy(F.col("event_count").desc())
    )

    top_tenants = [row.asDict(recursive=True) for row in tenant_metrics_df.limit(top_n).collect()]
    sector_metrics = [row.asDict(recursive=True) for row in sector_metrics_df.collect()]
    plan_metrics = [row.asDict(recursive=True) for row in plan_metrics_df.collect()]
    latency_dist = [row.asDict(recursive=True) for row in latency_df.collect()]

    # Spark SQL equivalent queries verified against DataFrame API.
    sql_tenant_metrics_df = spark.sql(
        build_group_sql(
            "(SELECT * FROM events_enriched WHERE tenant_id IS NOT NULL)",
            ["tenant_id", "tenant_code", "sector", "plan"],
            "success_count DESC, total_success_duration_ms DESC, tenant_id ASC",
        )
    )
    sql_sector_metrics_df = spark.sql(
        build_group_sql(
            "events_enriched",
            ["sector"],
            "total_operations DESC, sector ASC",
        )
    )
    sql_plan_metrics_df = spark.sql(
        build_group_sql(
            "events_enriched",
            ["plan"],
            "total_operations DESC, plan ASC",
        )
    )

    sql_top_tenants = [
        row.asDict(recursive=True) for row in sql_tenant_metrics_df.limit(top_n).collect()
    ]
    sql_sector_metrics = [row.asDict(recursive=True) for row in sql_sector_metrics_df.collect()]
    sql_plan_metrics = [row.asDict(recursive=True) for row in sql_plan_metrics_df.collect()]

    totals_row = (
        enriched_df.agg(
            F.sum(F.when(F.col("status") == "SUCCESS", 1).otherwise(0))
            .cast("long")
            .alias("successful_operations"),
            F.sum(
                F.when(F.col("status") == "SUCCESS", F.col("duration_ms")).otherwise(0)
            )
            .cast("long")
            .alias("total_success_duration_ms"),
            F.round(
                F.avg(F.when(F.col("status") == "SUCCESS", F.col("duration_ms"))), 2
            ).alias("avg_success_duration_ms"),
        )
        .collect()[0]
    )
    df_analytics_sec = round(time.monotonic() - t_analytics_start, 4)

    # Capture Catalyst & Tungsten explain plans.
    sector_explain = capture_explain(sector_metrics_df, extended=True)
    udf_vs_native: Dict[str, Any] = {}
    if run_udf_benchmark:
        t_nat = time.monotonic()
        native_check_df = deduped_df.withColumn(
            "bucket",
            F.when(F.col("duration_ms") < 200, F.lit("FAST"))
            .when(F.col("duration_ms") <= 500, F.lit("MEDIUM"))
            .otherwise(F.lit("SLOW")),
        ).groupBy("bucket").count()
        native_rows = {r["bucket"]: r["count"] for r in native_check_df.collect()}
        native_sec = round(time.monotonic() - t_nat, 4)

        classify_udf = F.udf(classify_duration_ms, StringType())
        t_udf = time.monotonic()
        udf_check_df = deduped_df.withColumn(
            "bucket", classify_udf(F.col("duration_ms"))
        ).groupBy("bucket").count()
        udf_rows = {r["bucket"]: r["count"] for r in udf_check_df.collect()}
        udf_sec = round(time.monotonic() - t_udf, 4)

        udf_vs_native = {
            "native_sec": native_sec,
            "python_udf_sec": udf_sec,
            "identical_counts": native_rows == udf_rows,
            "native_buckets": native_rows,
            "udf_buckets": udf_rows,
            "udf_physical_plan": capture_explain(udf_check_df, extended=False),
            "native_physical_plan": capture_explain(native_check_df, extended=False),
        }

    parquet_outputs: Dict[str, Any] = {}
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
        rdd_counts = rdd_data.get("counts", {})
        rdd_top_ids = [t["tenant_id"] for t in rdd_data.get("top_tenants", [])[:top_n]]
        df_top_ids = [t["tenant_id"] for t in top_tenants]
        rdd_comparison = {
            "rdd_total_elapsed_sec": rdd_data.get("performance", {}).get("total_elapsed_sec"),
            "df_total_elapsed_sec": round(time.monotonic() - start_total, 4),
            "unique_events_match": unique_events == rdd_counts.get("unique_events"),
            "successful_ops_match": int(totals_row["successful_operations"] or 0)
            == rdd_counts.get("successful_operations"),
            "success_duration_match": int(totals_row["total_success_duration_ms"] or 0)
            == rdd_counts.get("total_success_duration_ms"),
            "top_tenants_match": df_top_ids == rdd_top_ids,
        }

    total_elapsed_sec = round(time.monotonic() - start_total, 4)

    return {
        "spark_master": spark.sparkContext.master,
        "spark_version": spark.version,
        "counts": {
            "raw_lines": int(raw_count),
            "invalid_lines": int(invalid_count),
            "valid_events": int(valid_count),
            "unique_events": int(unique_events),
            "duplicates_removed": int(duplicates_removed),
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
        "performance": {
            "df_analytics_sec": df_analytics_sec,
            "total_elapsed_sec": total_elapsed_sec,
        },
        "rdd_comparison": rdd_comparison,
        "sector_explain_extended": sector_explain,
    }


def _create_spark_session(master: str, app_name: str) -> SparkSession:
    spark = (
        SparkSession.builder.master(master)
        .appName(app_name)
        .config("spark.sql.shuffle.partitions", os.getenv("SQL_SHUFFLE_PARTITIONS", "8"))
        .getOrCreate()
    )
    spark.sparkContext.setLogLevel("WARN")
    schemas_file = os.path.join(os.path.dirname(os.path.abspath(__file__)), "schemas.py")
    if os.path.exists(schemas_file):
        spark.sparkContext.addPyFile(schemas_file)
    return spark


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="minicrm-spark-sql-analytics",
        description="MiniCRM distributed Spark DataFrames & SQL analytics pipeline.",
    )
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("SQL_APP_NAME", "MiniCRM-SQL-Analytics"))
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
            "SQL_OUTPUT_SUMMARY",
            "/opt/minicrm/bigdata/datasets/sql_summary.json",
        ),
    )
    p.add_argument(
        "--parquet-events",
        default=os.getenv(
            "SQL_PARQUET_EVENTS",
            "/opt/minicrm/bigdata/datasets/parquet/events",
        ),
    )
    p.add_argument(
        "--parquet-tenants",
        default=os.getenv(
            "SQL_PARQUET_TENANTS",
            "/opt/minicrm/bigdata/datasets/parquet/tenant_metrics",
        ),
    )
    p.add_argument(
        "--rdd-summary",
        default=os.getenv(
            "BATCH_OUTPUT_SUMMARY",
            "/opt/minicrm/bigdata/datasets/batch_summary.json",
        ),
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
    if args.top_n < 1:
        raise ValueError("--top-n must be >= 1")

    spark = _create_spark_session(args.master, args.app_name)
    try:
        summary = analyze_events_df_sql(
            spark,
            args.input,
            args.tenants,
            parquet_events_dir=args.parquet_events,
            parquet_tenants_dir=args.parquet_tenants,
            rdd_summary_path=args.rdd_summary,
            top_n=args.top_n,
        )
    finally:
        spark.stop()

    if args.output:
        os.makedirs(os.path.dirname(os.path.abspath(args.output)), exist_ok=True)
        with open(args.output, "w", encoding="utf-8") as fh:
            json.dump(summary, fh, indent=2)
            fh.write("\n")

    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
