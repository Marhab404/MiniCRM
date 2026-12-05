from __future__ import annotations

import json
import os
from pathlib import Path
import sys
import tempfile
import unittest

# Ensure repo root is on sys.path for both pytest and python3 -m unittest.
REPO_ROOT = str(Path(__file__).resolve().parents[3])
if REPO_ROOT not in sys.path:
    sys.path.insert(0, REPO_ROOT)

from bigdata.batch.parser import parse_event_line, parse_tenant_line  # noqa: E402

try:
    from pyspark import SparkConf, SparkContext
    from bigdata.batch.rdd_job import analyze_events_rdd

    HAS_PYSPARK = True
except ImportError:
    HAS_PYSPARK = False


class ParserValidationTests(unittest.TestCase):
    def test_valid_and_invalid_event_lines(self) -> None:
        valid = json.dumps(
            {
                "event_id": "11111111-1111-4111-8111-111111111111",
                "tenant_id": "22222222-2222-4222-8222-222222222222",
                "user_id": "33333333-3333-4333-8333-333333333333",
                "role_id": "ADMIN",
                "resource_id": "44444444-4444-4444-8444-444444444444",
                "resource_type": "deal",
                "action": "deal.create",
                "status": "SUCCESS",
                "error_code": None,
                "duration_ms": 42,
                "event_time": "2026-12-01T10:15:30Z",
            }
        )
        parsed = parse_event_line(valid)
        self.assertIsNotNone(parsed)
        assert parsed is not None
        self.assertEqual(parsed.event_id, "11111111-1111-4111-8111-111111111111")
        self.assertEqual(parsed.duration_ms, 42)

        # Reject malformed JSON, missing fields, negative/bool durations, invalid status, bad UUID.
        bad_cases = [
            "",
            "{not json",
            "[]",
            json.dumps({"event_id": "11111111-1111-4111-8111-111111111111"}),
            valid.replace('"SUCCESS"', '"UNKNOWN"'),
            valid.replace("42", "-5"),
            valid.replace("42", "true"),
            valid.replace("11111111-1111-4111-8111-111111111111", "not-uuid"),
            valid.replace("2026-12-01T10:15:30Z", "not-a-time"),
        ]
        for bad in bad_cases:
            self.assertIsNone(parse_event_line(bad), f"expected invalid for: {bad}")

    def test_parse_tenant_line(self) -> None:
        raw = json.dumps(
            {
                "tenant_id": "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA",
                "tenant_code": "syn-tenant-001",
                "sector": "FINTECH",
                "plan": "ENTERPRISE",
            }
        )
        parsed = parse_tenant_line(raw)
        self.assertIsNotNone(parsed)
        assert parsed is not None
        tid, meta = parsed
        self.assertEqual(tid, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
        self.assertEqual(meta["sector"], "FINTECH")
        self.assertEqual(meta["plan"], "ENTERPRISE")


@unittest.skipUnless(HAS_PYSPARK, "PySpark runtime not available on this interpreter")
class SparkRDDPipelineTests(unittest.TestCase):
    def test_rdd_deduplication_aggregation_and_top_tenants(self) -> None:
        t1 = "11111111-1111-4111-8111-111111111111"
        t2 = "22222222-2222-4222-8222-222222222222"
        t3 = "33333333-3333-4333-8333-333333333333"

        def ev(eid: str, tid: str, status: str, dur: int) -> str:
            return json.dumps(
                {
                    "event_id": eid,
                    "tenant_id": tid,
                    "user_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
                    "role_id": "ADMIN",
                    "resource_id": None,
                    "resource_type": "company",
                    "action": "company.create",
                    "status": status,
                    "error_code": "ERR" if status != "SUCCESS" else None,
                    "duration_ms": dur,
                    "event_time": "2026-12-01T09:00:00Z",
                }
            )

        with tempfile.TemporaryDirectory() as tmpdir:
            events_file = os.path.join(tmpdir, "events.jsonl")
            tenants_file = os.path.join(tmpdir, "tenants.jsonl")

            e1 = "bbbbbbbb-bbbb-4bbb-8bbb-000000000001"
            e2 = "bbbbbbbb-bbbb-4bbb-8bbb-000000000002"
            e3 = "bbbbbbbb-bbbb-4bbb-8bbb-000000000003"
            e4 = "bbbbbbbb-bbbb-4bbb-8bbb-000000000004"
            e5 = "bbbbbbbb-bbbb-4bbb-8bbb-000000000005"
            e6 = "bbbbbbbb-bbbb-4bbb-8bbb-000000000006"

            lines = [
                ev(e1, t1, "SUCCESS", 10),
                ev(e1, t1, "SUCCESS", 10),  # duplicate e1 -> must count once!
                ev(e2, t1, "SUCCESS", 30),
                ev(e3, t1, "FAILURE", 999),  # ignored in SUCCESS aggregation
                ev(e4, t2, "SUCCESS", 50),
                ev(e5, t2, "SUCCESS", 50),
                ev(e6, t3, "SUCCESS", 20),
                "{corrupt-json",  # invalid record filtered out
                ev("bad-uuid", t1, "SUCCESS", 10),  # invalid UUID filtered out
            ]
            with open(events_file, "w", encoding="utf-8") as ef:
                ef.write("\n".join(lines) + "\n")

            with open(tenants_file, "w", encoding="utf-8") as tf:
                tf.write(json.dumps({"tenant_id": t1, "tenant_code": "syn-1", "sector": "FINTECH", "plan": "GROWTH"}) + "\n")
                tf.write(json.dumps({"tenant_id": t2, "tenant_code": "syn-2", "sector": "TECH", "plan": "ENTERPRISE"}) + "\n")
                tf.write(json.dumps({"tenant_id": t3, "tenant_code": "syn-3", "sector": "RETAIL", "plan": "FREE"}) + "\n")

            master = os.getenv("SPARK_TEST_MASTER", "local[2]")
            conf = SparkConf().setMaster(master).setAppName("MiniCRM-Batch-Test")
            sc = SparkContext.getOrCreate(conf=conf)
            sc.setLogLevel("ERROR")
            parser_file = os.path.join(REPO_ROOT, "bigdata", "batch", "parser.py")
            if os.path.exists(parser_file):
                sc.addPyFile(parser_file)

            try:
                summary = analyze_events_rdd(
                    sc,
                    events_file,
                    tenants_file,
                    num_partitions=3,
                    top_n=2,
                )
            finally:
                sc.stop()

            counts = summary["counts"]
            self.assertEqual(counts["raw_lines"], 9)
            self.assertEqual(counts["invalid_lines"], 2)
            self.assertEqual(counts["valid_events"], 7)
            self.assertEqual(counts["unique_events"], 6)
            self.assertEqual(counts["duplicates_removed"], 1)
            self.assertEqual(counts["active_tenants"], 3)
            self.assertEqual(counts["successful_operations"], 5)
            # SUCCESS durations: t1=(10+30=40, cnt=2), t2=(50+50=100, cnt=2), t3=(20, cnt=1) -> total 160
            self.assertEqual(counts["total_success_duration_ms"], 160)
            self.assertEqual(counts["avg_success_duration_ms"], 32.0)

            top2 = summary["top_tenants"]
            self.assertEqual(len(top2), 2)
            # Both t1 and t2 have op_count=2; tie-break by total_duration_ms places t2 (100) ahead of t1 (40).
            self.assertEqual(top2[0]["tenant_id"], t2)
            self.assertEqual(top2[0]["sector"], "TECH")
            self.assertEqual(top2[0]["avg_duration_ms"], 50.0)
            self.assertEqual(top2[1]["tenant_id"], t1)
            self.assertEqual(top2[1]["avg_duration_ms"], 20.0)
            self.assertIn("ShuffledRDD", summary["lineage_debug"])


if __name__ == "__main__":
    unittest.main()
