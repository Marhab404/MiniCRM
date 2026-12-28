from __future__ import annotations

import json
import os
import tempfile
import unittest

from bigdata.common import create_spark_session
from bigdata.part3_sql_dataframes import analyze_events_df_sql


class Part3SqlTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.spark = create_spark_session("local[2]", "CRM24-Part3-Tests", kind="batch", shuffle_partitions=2)

    @classmethod
    def tearDownClass(cls) -> None:
        cls.spark.stop()

    def test_df_sql_parity_udf_benchmark_and_parquet(self) -> None:
        t1 = "11111111-1111-4111-8111-111111111111"
        ev1 = {
            "event_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", "tenant_id": t1, "user_id": None, "role_id": "ADMIN",
            "resource_id": None, "resource_type": "deal", "action": "deal.create",
            "status": "SUCCESS", "error_code": None, "duration_ms": 150, "event_time": "2026-12-01T10:00:00Z",
        }
        ev2 = {**ev1, "event_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2", "status": "DENIED", "duration_ms": 600}
        with tempfile.TemporaryDirectory() as tmp:
            ep = os.path.join(tmp, "events.jsonl")
            tp = os.path.join(tmp, "tenants.jsonl")
            pq_ev = os.path.join(tmp, "pq_events")
            pq_ten = os.path.join(tmp, "pq_tenants")
            with open(ep, "w", encoding="utf-8") as fh:
                for line in (json.dumps(ev1), json.dumps(ev1), json.dumps(ev2), "not-json"):
                    fh.write(line + "\n")
            with open(tp, "w", encoding="utf-8") as fh:
                fh.write(json.dumps({"tenant_id": t1, "tenant_code": "TEN-0001", "sector": "SaaS", "plan": "PRO", "monthly_price_usd": 49, "max_seats": 25}) + "\n")

            res = analyze_events_df_sql(self.spark, ep, tp, parquet_events_dir=pq_ev, parquet_tenants_dir=pq_ten)
            self.assertEqual(res["counts"]["unique_events"], 2)
            self.assertEqual(res["counts"]["duplicates_removed"], 1)
            self.assertTrue(all(res["df_sql_parity"].values()))
            self.assertTrue(res["udf_vs_native"]["identical_counts"])
            self.assertEqual(self.spark.read.parquet(pq_ev).count(), 2)
            self.assertIn("Physical Plan", res["sector_explain_extended"])


if __name__ == "__main__":
    unittest.main()
