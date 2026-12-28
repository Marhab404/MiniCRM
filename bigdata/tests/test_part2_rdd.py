from __future__ import annotations

import json
import os
from pathlib import Path
import tempfile
import unittest

from pyspark import SparkConf, SparkContext

from bigdata.part2_rdd_batch import analyze_events_rdd, parse_event_line, parse_tenant_line


class Part2RddTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.sc = SparkContext.getOrCreate(conf=SparkConf().setMaster("local[2]").setAppName("CRM24-Part2-Tests"))
        cls.sc.setLogLevel("WARN")
        root = Path(__file__).resolve().parent.parent
        for f in ("common.py", "part2_rdd_batch.py"):
            cls.sc.addPyFile(str(root / f))

    @classmethod
    def tearDownClass(cls) -> None:
        cls.sc.stop()

    def test_parsers_and_rdd_pipeline(self) -> None:
        t1 = "11111111-1111-4111-8111-111111111111"
        e1 = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1"
        e2 = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2"
        ev1 = {
            "event_id": e1, "tenant_id": t1, "user_id": None, "role_id": "ADMIN",
            "resource_id": None, "resource_type": "deal", "action": "deal.create",
            "status": "SUCCESS", "error_code": None, "duration_ms": 120, "event_time": "2026-12-01T10:00:00Z",
        }
        ev2 = {**ev1, "event_id": e2, "status": "FAILURE", "duration_ms": 300}
        self.assertIsNotNone(parse_event_line(json.dumps(ev1)))
        self.assertIsNone(parse_event_line("{bad json"))
        self.assertEqual(parse_tenant_line(json.dumps({"tenant_id": t1, "sector": "FinTech", "plan": "PRO"}))[1]["sector"], "FinTech")

        with tempfile.TemporaryDirectory() as tmp:
            ep = os.path.join(tmp, "events.jsonl")
            tp = os.path.join(tmp, "tenants.jsonl")
            with open(ep, "w", encoding="utf-8") as fh:
                for row in (json.dumps(ev1), json.dumps(ev1), json.dumps(ev2), "{corrupt"):
                    fh.write(row + "\n")
            with open(tp, "w", encoding="utf-8") as fh:
                fh.write(json.dumps({"tenant_id": t1, "tenant_code": "TEN-0001", "sector": "FinTech", "plan": "PRO"}) + "\n")

            res = analyze_events_rdd(self.sc, ep, tp, num_partitions=2, top_n=5)
            self.assertEqual(res["counts"]["raw_lines"], 4)
            self.assertEqual(res["counts"]["invalid_lines"], 1)
            self.assertEqual(res["counts"]["unique_events"], 2)
            self.assertEqual(res["counts"]["duplicates_removed"], 1)
            self.assertEqual(res["counts"]["successful_operations"], 1)
            self.assertEqual(res["top_tenants"][0]["sector"], "FinTech")
            self.assertIn("PythonRDD", res["lineage_debug"])


if __name__ == "__main__":
    unittest.main()
