from __future__ import annotations

from datetime import datetime, timezone
import os
import tempfile
import unittest

from bigdata.part6_graphframes import (
    analyze_degrees,
    analyze_motifs,
    build_graph,
    create_graphframes_spark_session,
    detect_anomalies,
    run_graph_analytics,
)


class Part6GraphFramesTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.spark = create_graphframes_spark_session("local[2]", "CRM24-Part6-Tests")

    @classmethod
    def tearDownClass(cls) -> None:
        cls.spark.stop()

    def test_graph_construction_motifs_anomalies_and_export(self) -> None:
        t1, t2 = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
        u1, u2 = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2"
        r1 = "cccccccc-cccc-4ccc-8ccc-ccccccccccc1"
        r2 = "dddddddd-dddd-4ddd-8ddd-ddddddddddd1"
        ts = datetime(2026, 12, 26, 18, 0, 0, tzinfo=timezone.utc)
        rows = [
            # Multi-role u1 accessing company r1 (allowed as ADMIN)
            ("e1", t1, u1, "ADMIN", r1, "company", "company.create", "SUCCESS", 100, ts, "REAL"),
            ("e2", t1, u1, "MEMBER", r1, "company", "company.list", "SUCCESS", 80, ts, "REAL"),
            # u2 MEMBER accessing audit r2 (UNAUTHORIZED)
            ("e3", t1, u2, "MEMBER", r2, "audit", "audit.list", "SUCCESS", 90, ts, "REAL"),
            # auth.login must NOT create ACCESSED edge
            ("e4", t1, u2, "MEMBER", None, "auth", "auth.login", "SUCCESS", 40, ts, "REAL"),
            # Same raw resource UUID in t2 under REAL (cross-tenant resource signal)
            ("e5", t2, u1, "ADMIN", r1, "company", "company.list", "SUCCESS", 70, ts, "REAL"),
        ]
        df = self.spark.createDataFrame(
            [(r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7], r[8], "2026-12-26T18:00:00Z", r[9], r[10]) for r in rows],
            schema=["event_id", "tenant_id", "user_id", "role_id", "resource_id", "resource_type", "action", "status", "duration_ms", "event_time", "event_timestamp", "source"],
        )

        with tempfile.TemporaryDirectory() as tmp:
            silver_dir = os.path.join(tmp, "silver")
            out_base = os.path.join(tmp, "graphs")
            df.write.mode("overwrite").parquet(silver_dir)
            summary = run_graph_analytics(self.spark, silver_input_path=silver_dir, output_base=out_base, snapshot_id="v1", high_fanin_threshold=10)
            self.assertEqual(summary["counts"]["edges"], 11)
            anomalies = set(summary["anomaly_breakdown"].keys())
            self.assertEqual(anomalies, {"MULTIPLE_ROLE_ASSIGNMENTS", "UNAUTHORIZED_RESOURCE_ACCESS", "CROSS_TENANT_RELATIONSHIP"})
            built = build_graph(self.spark, df)
            self.assertEqual(analyze_degrees(built["graph"]).count(), summary["counts"]["vertices"])
            self.assertGreater(analyze_motifs(built["graph"]).count(), 0)
            anom_df = detect_anomalies(
                self.spark, graph=built["graph"], degrees_df=analyze_degrees(built["graph"]),
                motifs_df=analyze_motifs(built["graph"]), rejected_relationships_df=built["rejected_relationships"],
                permission_scope_df=built["permission_scope"],
            )
            self.assertEqual(anom_df.filter(anom_df.classification != "REVIEW_SIGNAL").count(), 0)


if __name__ == "__main__":
    unittest.main()
