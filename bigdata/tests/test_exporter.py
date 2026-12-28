from __future__ import annotations

from datetime import datetime, timedelta, timezone
import os
import tempfile
import unittest

import pyarrow as pa
import pyarrow.parquet as pq

from bigdata.exporter import (
    AnalyticsSnapshot,
    ExporterConfig,
    SNAPSHOT_WINDOW_SENTINEL,
    collect_all_snapshots,
    deduplicate_newest,
    filter_incremental_snapshots,
    filter_synthetic_workspace_collisions,
    run_export_cycle,
    run_with_retry,
)


class _DummyCursor:
    def __init__(self, rows=None):
        self._rows = rows or []
        self.executed = []

    def execute(self, sql, params=None):
        self.executed.append((sql, params))

    def fetchall(self):
        return self._rows

    def __enter__(self):
        return self

    def __exit__(self, *args):
        return False


class _DummyConn:
    def __init__(self, real_ids=None):
        self._real = [(rid,) for rid in (real_ids or [])]

    def cursor(self):
        return _DummyCursor(self._real)


class ExporterTests(unittest.TestCase):
    def test_snapshot_contract_dedup_and_collision_guard(self) -> None:
        t1 = "11111111-1111-4111-8111-111111111111"
        t2 = "22222222-2222-4222-8222-222222222222"
        now = datetime(2026, 12, 26, 18, 0, 0, tzinfo=timezone.utc)
        s_old = AnalyticsSnapshot(t1, "REAL", "gold.kpi_tumbling_10m", now, now + timedelta(minutes=10), {"event_count": 1}, now)
        s_new = AnalyticsSnapshot(t1, "REAL", "gold.kpi_tumbling_10m", now, now + timedelta(minutes=10), {"event_count": 5}, now + timedelta(minutes=1))
        s_sim_collide = AnalyticsSnapshot(t1, "SIMULATED", "graphx.summary", SNAPSHOT_WINDOW_SENTINEL, SNAPSHOT_WINDOW_SENTINEL, {"x": 1}, now)
        s_sim_ok = AnalyticsSnapshot(t2, "SIMULATED", "graphx.summary", SNAPSHOT_WINDOW_SENTINEL, SNAPSHOT_WINDOW_SENTINEL, {"x": 2}, now)

        self.assertEqual(deduplicate_newest([s_old, s_new])[0].metric_value["event_count"], 5)
        acc, rej = filter_synthetic_workspace_collisions(_DummyConn([t1]), [s_sim_collide, s_sim_ok])
        self.assertEqual([s.tenant_id for s in acc], [t2])
        self.assertEqual([s.tenant_id for s in rej], [t1])
        with self.assertRaises(ValueError):
            AnalyticsSnapshot(t1, "BAD", "k", now, now, {}, now)

        sel, skip = filter_incremental_snapshots([s_old, s_new], {("gold.kpi_tumbling_10m", "REAL"): now})
        self.assertEqual(len(sel), 1)
        self.assertEqual(skip, 1)

    def test_retry_and_local_parquet_collection(self) -> None:
        calls = {"n": 0}

        def _flaky():
            calls["n"] += 1
            if calls["n"] < 2:
                raise RuntimeError("transient")
            return "ok"

        self.assertEqual(run_with_retry(_flaky, max_retries=2, sleep_fn=lambda _d: None), "ok")
        t1 = "11111111-1111-4111-8111-111111111111"
        with tempfile.TemporaryDirectory() as tmp:
            gf_base = os.path.join(tmp, "gf")
            gx_base = os.path.join(tmp, "gx")
            os.makedirs(f"{gf_base}/snapshots/v1/analytics/degrees", exist_ok=True)
            os.makedirs(f"{gx_base}/snapshots/v1/analytics/degrees", exist_ok=True)
            pq.write_table(
                pa.table({"id": [f"REAL:{t1}:USER:u1"], "vertex_type": ["USER"], "source": ["REAL"], "tenant_id": [t1], "degree": [2], "accessed_distinct_users": [0]}),
                f"{gf_base}/snapshots/v1/analytics/degrees/part-0.parquet",
            )
            pq.write_table(
                pa.table({"id": [f"REAL:{t1}:USER:u1"], "vertex_type": ["USER"], "source": ["REAL"], "tenant_id": [t1], "degree": [2]}),
                f"{gx_base}/snapshots/v1/analytics/degrees/part-0.parquet",
            )
            cfg = ExporterConfig(db_url="postgres://u:p@localhost:5433/db", gold_base_path=os.path.join(tmp, "gold"), graphframes_base_path=gf_base, graphx_base_path=gx_base, graph_snapshot_id="v1")
            snaps, stats = collect_all_snapshots(cfg)
            self.assertEqual(stats["graphframes_loaded"], 1)
            self.assertEqual(stats["graphx_loaded"], 1)
            self.assertTrue(any(s.metric_key == "graphframes.summary" for s in snaps))


if __name__ == "__main__":
    unittest.main()
