from __future__ import annotations

from datetime import datetime, timezone
import os
import tempfile
import unittest

from bigdata.common import get_bronze_read_schema
from bigdata.part5_medallion_delta import (
    build_quarantine_dataframe,
    build_silver_dataframe,
    build_windowed_kpi_dataframe,
    create_delta_spark_session,
    describe_delta_history,
    normalize_bronze_events,
    upsert_gold_microbatch,
    validate_and_classify_events,
)


class Part5DeltaTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.spark = create_delta_spark_session("local[2]", "CRM24-Part5-Tests")

    @classmethod
    def tearDownClass(cls) -> None:
        cls.spark.stop()

    def test_silver_quarantine_isolation_and_gold_delta_merge(self) -> None:
        ts1 = datetime(2026, 12, 1, 10, 1, 0, tzinfo=timezone.utc)
        ts2 = datetime(2026, 12, 1, 10, 3, 0, tzinfo=timezone.utc)
        eid = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1"
        tid = "11111111-1111-4111-8111-111111111111"
        uid = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1"
        rows = [
            (eid, tid, uid, "ADMIN", None, "deal", "deal.create", "SUCCESS", None, 100, "2026-12-01T10:01:00Z", True, "REAL", "saas_events", 0, 1, ts1, tid, "{}", ts1, ts1.date(), ts1),
            (eid, tid, uid, "ADMIN", None, "deal", "deal.create", "SUCCESS", None, 100, "2026-12-01T10:01:00Z", True, "REAL", "saas_events", 0, 2, ts1, tid, "{}", ts1, ts1.date(), ts1),
            (eid, tid, uid, "ADMIN", None, "deal", "deal.create", "FAILURE", "ERR", 200, "2026-12-01T10:03:00Z", True, "SIMULATED", "saas_events", 0, 3, ts2, tid, "{}", ts2, ts2.date(), ts2),
            ("bad-uuid", tid, uid, "ADMIN", None, "deal", "deal.create", "SUCCESS", None, 50, "2026-12-01T10:04:00Z", False, "REAL", "saas_events", 0, 4, ts2, tid, "{bad", ts2, ts2.date(), ts2),
        ]
        classified = validate_and_classify_events(normalize_bronze_events(self.spark.createDataFrame(rows, schema=get_bronze_read_schema())))
        silver = build_silver_dataframe(classified)
        quarantine = build_quarantine_dataframe(classified)
        self.assertEqual(silver.count(), 2)
        self.assertEqual(quarantine.count(), 1)

        with tempfile.TemporaryDirectory() as tmp:
            t_path = os.path.join(tmp, "gold_tumbling")
            kpi = build_windowed_kpi_dataframe(silver, window_type="tumbling_10m")
            upsert_gold_microbatch(kpi, 0, target_path=t_path, window_type="tumbling_10m", spark_session=self.spark)
            upsert_gold_microbatch(kpi, 1, target_path=t_path, window_type="tumbling_10m", spark_session=self.spark)
            self.assertEqual(self.spark.read.format("delta").load(t_path).count(), 2)
            ops = [h["operation"] for h in describe_delta_history(self.spark, t_path, limit=5)]
            self.assertIn("MERGE", ops)


if __name__ == "__main__":
    unittest.main()
