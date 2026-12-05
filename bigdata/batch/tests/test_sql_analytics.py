from __future__ import annotations

import json
import os
from pathlib import Path
import sys
import tempfile
import unittest

REPO_ROOT = str(Path(__file__).resolve().parents[3])
if REPO_ROOT not in sys.path:
    sys.path.insert(0, REPO_ROOT)

from bigdata.batch.schemas import classify_duration_ms  # noqa: E402

try:
    from pyspark import SparkConf
    from pyspark.sql import SparkSession
    from bigdata.batch.rdd_job import analyze_events_rdd
    from bigdata.batch.sql_analytics import analyze_events_df_sql

    HAS_PYSPARK = True
except ImportError:
    HAS_PYSPARK = False


class DurationClassificationUnitTests(unittest.TestCase):
    def test_latency_boundaries(self) -> None:
        self.assertEqual(classify_duration_ms(0), "FAST")
        self.assertEqual(classify_duration_ms(199), "FAST")
        self.assertEqual(classify_duration_ms(200), "MEDIUM")
        self.assertEqual(classify_duration_ms(350), "MEDIUM")
        self.assertEqual(classify_duration_ms(500), "MEDIUM")
        self.assertEqual(classify_duration_ms(501), "SLOW")
        self.assertEqual(classify_duration_ms(1500), "SLOW")
        self.assertEqual(classify_duration_ms(None), "FAST")


@unittest.skipUnless(HAS_PYSPARK, "PySpark runtime not available on this interpreter")
class SparkSQLAnalyticsTests(unittest.TestCase):
    def test_dataframe_sql_parquet_udf_parity_and_rdd_consistency(self) -> None:
        t1 = "11111111-1111-4111-8111-111111111111"
        t2 = "22222222-2222-4222-8222-222222222222"

        def ev(eid: str, tid: str, status: str, dur: int) -> str:
            return json.dumps(
                {
                    "event_id": eid,
                    "tenant_id": tid,
                    "user_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
                    "role_id": "ADMIN",
                    "resource_id": None,
                    "resource_type": "deal",
                    "action": "deal.create",
                    "status": status,
                    "error_code": "ERR" if status != "SUCCESS" else None,
                    "duration_ms": dur,
                    "event_time": "2026-12-01T10:00:00Z",
                }
            )

        with tempfile.TemporaryDirectory() as tmpdir:
            events_file = os.path.join(tmpdir, "events.jsonl")
            tenants_file = os.path.join(tmpdir, "tenants.jsonl")
            parquet_events = os.path.join(tmpdir, "parquet", "events")
            parquet_tenants = os.path.join(tmpdir, "parquet", "tenant_metrics")
            rdd_summary_file = os.path.join(tmpdir, "rdd_summary.json")

            lines = [
                ev("bbbbbbbb-bbbb-4bbb-8bbb-000000000001", t1, "SUCCESS", 100),  # FAST
                ev("bbbbbbbb-bbbb-4bbb-8bbb-000000000001", t1, "SUCCESS", 100),  # duplicate
                ev("bbbbbbbb-bbbb-4bbb-8bbb-000000000002", t1, "SUCCESS", 200),  # MEDIUM
                ev("bbbbbbbb-bbbb-4bbb-8bbb-000000000003", t1, "FAILURE", 500),  # MEDIUM
                ev("bbbbbbbb-bbbb-4bbb-8bbb-000000000004", t2, "SUCCESS", 600),  # SLOW
                ev("bbbbbbbb-bbbb-4bbb-8bbb-000000000005", t2, "DENIED", 50),    # FAST
                "{corrupt-json",                                                  # invalid
                ev("not-a-uuid", t1, "SUCCESS", 10),                              # invalid
            ]
            with open(events_file, "w", encoding="utf-8") as ef:
                ef.write("\n".join(lines) + "\n")

            with open(tenants_file, "w", encoding="utf-8") as tf:
                tf.write(json.dumps({"tenant_id": t1, "tenant_code": "syn-1", "sector": "FINTECH", "plan": "GROWTH", "monthly_price_usd": 199, "max_seats": 50}) + "\n")
                tf.write(json.dumps({"tenant_id": t2, "tenant_code": "syn-2", "sector": "TECH", "plan": "ENTERPRISE", "monthly_price_usd": 799, "max_seats": 250}) + "\n")

            master = os.getenv("SPARK_TEST_MASTER", "local[2]")
            spark = (
                SparkSession.builder.config(conf=SparkConf().setMaster(master).setAppName("MiniCRM-SQL-Test"))
                .config("spark.sql.shuffle.partitions", "2")
                .getOrCreate()
            )
            spark.sparkContext.setLogLevel("ERROR")
            for fname in ("parser.py", "schemas.py"):
                fpath = os.path.join(REPO_ROOT, "bigdata", "batch", fname)
                if os.path.exists(fpath):
                    spark.sparkContext.addPyFile(fpath)

            try:
                rdd_res = analyze_events_rdd(spark.sparkContext, events_file, tenants_file, num_partitions=2, top_n=2)
                with open(rdd_summary_file, "w", encoding="utf-8") as rfh:
                    json.dump(rdd_res, rfh)

                sql_res = analyze_events_df_sql(
                    spark,
                    events_file,
                    tenants_file,
                    parquet_events_dir=parquet_events,
                    parquet_tenants_dir=parquet_tenants,
                    rdd_summary_path=rdd_summary_file,
                    top_n=2,
                )

                # Verify DataFrame & Spark SQL parity + exact RDD consistency.
                counts = sql_res["counts"]
                self.assertEqual(counts["raw_lines"], 8)
                self.assertEqual(counts["invalid_lines"], 2)
                self.assertEqual(counts["valid_events"], 6)
                self.assertEqual(counts["unique_events"], 5)
                self.assertEqual(counts["duplicates_removed"], 1)
                self.assertEqual(counts["successful_operations"], 3)
                self.assertEqual(counts["total_success_duration_ms"], 900)

                self.assertTrue(sql_res["df_sql_parity"]["top_tenants_equal"])
                self.assertTrue(sql_res["df_sql_parity"]["sector_metrics_equal"])
                self.assertTrue(sql_res["df_sql_parity"]["plan_metrics_equal"])

                self.assertTrue(sql_res["rdd_comparison"]["unique_events_match"])
                self.assertTrue(sql_res["rdd_comparison"]["successful_ops_match"])
                self.assertTrue(sql_res["rdd_comparison"]["success_duration_match"])
                self.assertTrue(sql_res["rdd_comparison"]["top_tenants_match"])

                # Verify latency bucket classification & UDF parity.
                udf_cmp = sql_res["udf_vs_native"]
                self.assertTrue(udf_cmp["identical_counts"])
                self.assertEqual(udf_cmp["native_buckets"], {"FAST": 2, "MEDIUM": 2, "SLOW": 1})
                self.assertIn("CASE WHEN", udf_cmp["native_physical_plan"])
                self.assertNotIn("BatchEvalPython", udf_cmp["native_physical_plan"])
                self.assertIn("BatchEvalPython", udf_cmp["udf_physical_plan"])

                # Verify explain(True) captures Catalyst BroadcastHashJoin.
                self.assertIn("BroadcastHashJoin", sql_res["sector_explain_extended"])

                # Verify partitioned Parquet outputs round-trip cleanly.
                read_back_events = spark.read.parquet(parquet_events)
                self.assertEqual(read_back_events.count(), 5)
                self.assertTrue(os.path.isdir(os.path.join(parquet_events, "sector=FINTECH")))
                self.assertTrue(os.path.isdir(os.path.join(parquet_tenants, "plan=ENTERPRISE")))
            finally:
                spark.stop()


if __name__ == "__main__":
    unittest.main()
