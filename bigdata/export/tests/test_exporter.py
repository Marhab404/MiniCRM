from __future__ import annotations

from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import sys
import uuid

import pyarrow as pa
import pyarrow.parquet as pq
import psycopg
from psycopg.errors import InsufficientPrivilege
import pytest

REPO_ROOT = str(Path(__file__).resolve().parents[3])
if REPO_ROOT not in sys.path:
    sys.path.insert(0, REPO_ROOT)

from bigdata.export.contract import (  # noqa: E402
    SNAPSHOT_WINDOW_SENTINEL,
    AnalyticsSnapshot,
    ExporterConfig,
)
from bigdata.export.db import (  # noqa: E402
    deduplicate_newest,
    fetch_watermarks,
    open_connection,
    run_with_retry,
    upsert_snapshots,
)
from bigdata.export.exporter import filter_incremental_snapshots, run_export_cycle  # noqa: E402
from bigdata.export.readers import collect_all_snapshots  # noqa: E402


def _make_config(tmp_path: Path, db_url: str = "postgres://minicrm_analytics_exporter:minicrm_exporter_dev@localhost:5432/minicrm") -> ExporterConfig:
    return ExporterConfig(
        db_url=db_url,
        minio_endpoint=os.getenv("MINIO_ENDPOINT", "http://localhost:9000"),
        minio_access_key=os.getenv("MINIO_ACCESS_KEY", "minicrm"),
        minio_secret_key=os.getenv("MINIO_SECRET_KEY", "minicrm123"),
        gold_base_path=str(tmp_path / "gold"),
        graphframes_base_path=str(tmp_path / "graphframes"),
        graphx_base_path=str(tmp_path / "graphx"),
        graph_snapshot_id="test_snap",
        interval_seconds=1.0,
        batch_size=100,
        max_retries=2,
        retry_base_seconds=0.01,
        retry_max_seconds=0.05,
    )


def _write_local_gold_and_graph_datasets(tmp_path: Path, tenant_real: str, tenant_sim: str) -> None:
    ws = datetime(2026, 12, 28, 12, 0, 0, tzinfo=timezone.utc)
    we = datetime(2026, 12, 28, 12, 10, 0, tzinfo=timezone.utc)
    upd = datetime(2026, 12, 28, 12, 15, 0, tzinfo=timezone.utc)

    # Gold Delta Lake table (kpi_tumbling_10m) via deltalake
    from deltalake import write_deltalake

    gold_table = pa.table(
        {
            "window_type": ["tumbling_10m", "tumbling_10m", "tumbling_10m"],
            "window_start": pa.array([ws, ws, ws], type=pa.timestamp("us", tz="UTC")),
            "window_end": pa.array([we, we, we], type=pa.timestamp("us", tz="UTC")),
            "event_date": pa.array([ws.date(), ws.date(), ws.date()], type=pa.date32()),
            "event_count": pa.array([25, 40, 5], type=pa.int64()),
            "success_count": pa.array([23, 36, 5], type=pa.int64()),
            "failure_count": pa.array([1, 2, 0], type=pa.int64()),
            "denied_count": pa.array([1, 2, 0], type=pa.int64()),
            "success_rate_pct": pa.array([92.0, 90.0, 100.0], type=pa.float64()),
            "error_rate_pct": pa.array([8.0, 10.0, 0.0], type=pa.float64()),
            "avg_duration_ms": pa.array([24.5, 31.2, 10.0], type=pa.float64()),
            "throughput_events_per_sec": pa.array([0.0417, 0.0667, 0.0083], type=pa.float64()),
            "active_users": pa.array([4, 9, 1], type=pa.int64()),
            "updated_at": pa.array([upd, upd, upd], type=pa.timestamp("us", tz="UTC")),
            "source": ["REAL", "SIMULATED", "REAL"],
            "tenant_id": [tenant_real, tenant_sim, "global"],  # "global" must be skipped
        }
    )
    gold_dir = tmp_path / "gold" / "kpi_tumbling_10m"
    gold_dir.mkdir(parents=True, exist_ok=True)
    write_deltalake(str(gold_dir), gold_table, mode="overwrite")

    # GraphFrames Parquet outputs (analytics + vertices/edges for graph.topology)
    gf_snap_dir = tmp_path / "graphframes" / "snapshots" / "test_snap"
    gf_dir = gf_snap_dir / "analytics"
    for sub in ("vertices", "edges"):
        (gf_snap_dir / sub).mkdir(parents=True, exist_ok=True)
    for sub in ("degrees", "motifs", "anomalies"):
        (gf_dir / sub).mkdir(parents=True, exist_ok=True)

    pq.write_table(
        pa.table(
            {
                "id": [f"REAL:{tenant_real}:USER:u1", f"REAL:{tenant_real}:RESOURCE:deal:d1"],
                "vertex_type": ["USER", "RESOURCE"],
                "source": ["REAL", "REAL"],
                "tenant_id": [tenant_real, tenant_real],
                "entity_id": ["u1", "d1"],
                "resource_type": [None, "deal"],
                "label": ["u1", "deal:d1"],
            }
        ),
        gf_snap_dir / "vertices" / "part-0.parquet",
    )
    pq.write_table(
        pa.table(
            {
                "src": [f"REAL:{tenant_real}:USER:u1"],
                "dst": [f"REAL:{tenant_real}:RESOURCE:deal:d1"],
                "relationship": ["ACCESSED"],
                "source": ["REAL"],
                "tenant_id": [tenant_real],
                "is_authorized_edge": [False],
                "event_count": [3],
                "actions": [["deal.list"]],
                "allowed_actions": [[]],
            }
        ),
        gf_snap_dir / "edges" / "part-0.parquet",
    )

    pq.write_table(
        pa.table(
            {
                "id": [f"REAL:{tenant_real}:USER:u1", f"REAL:{tenant_real}:RESOURCE:deal:d1"],
                "graphx_id": [1, 2],
                "vertex_type": ["USER", "RESOURCE"],
                "source": ["REAL", "REAL"],
                "tenant_id": [tenant_real, tenant_real],
                "entity_id": ["u1", "d1"],
                "in_degree": [0, 3],
                "out_degree": [2, 0],
                "degree": [2, 3],
                "accessed_distinct_users": [0, 2],
                "assigned_role_count": [1, 0],
            }
        ),
        gf_dir / "degrees" / "part-0.parquet",
    )
    pq.write_table(
        pa.table(
            {
                "source": ["REAL"],
                "tenant_id": [tenant_real],
                "is_authorized_for_role": [True],
            }
        ),
        gf_dir / "motifs" / "part-0.parquet",
    )
    pq.write_table(
        pa.table(
            {
                "signal_id": ["sig-1"],
                "signal_type": ["MULTIPLE_ROLE_ASSIGNMENTS"],
                "classification": ["REVIEW_SIGNAL"],
                "severity": ["MEDIUM"],
                "source": ["REAL"],
                "tenant_id": [tenant_real],
                "vertex_id": [f"REAL:{tenant_real}:USER:u1"],
                "entity_id": ["u1"],
                "metric_value": [2],
                "details": ["User assigned 2 distinct roles"],
                "review_note": ["Potential anomaly signal"],
            }
        ),
        gf_dir / "anomalies" / "part-0.parquet",
    )

    # GraphX Parquet outputs
    gx_dir = tmp_path / "graphx" / "snapshots" / "test_snap" / "analytics"
    for sub in ("degrees", "connected_components", "pagerank", "anomalies", "comparison", "benchmarks"):
        (gx_dir / sub).mkdir(parents=True, exist_ok=True)

    pq.write_table(
        pa.table(
            {
                "id": [f"REAL:{tenant_real}:USER:u1", f"REAL:{tenant_real}:RESOURCE:deal:d1"],
                "vertex_id": [1, 2],
                "vertex_type": ["USER", "RESOURCE"],
                "source": ["REAL", "REAL"],
                "tenant_id": [tenant_real, tenant_real],
                "entity_id": ["u1", "d1"],
                "in_degree": [0, 3],
                "out_degree": [2, 0],
                "degree": [2, 3],
                "accessed_distinct_users": [0, 2],
                "assigned_role_count": [1, 0],
            }
        ),
        gx_dir / "degrees" / "part-0.parquet",
    )
    pq.write_table(
        pa.table(
            {
                "id": [f"REAL:{tenant_real}:USER:u1", f"REAL:{tenant_real}:RESOURCE:deal:d1"],
                "vertex_id": [1, 2],
                "component_id": [1, 1],
                "component_size": [2, 2],
                "vertex_type": ["USER", "RESOURCE"],
                "source": ["REAL", "REAL"],
                "tenant_id": [tenant_real, tenant_real],
                "entity_id": ["u1", "d1"],
            }
        ),
        gx_dir / "connected_components" / "part-0.parquet",
    )
    pq.write_table(
        pa.table(
            {
                "id": [f"REAL:{tenant_real}:RESOURCE:deal:d1"],
                "vertex_id": [2],
                "pagerank_score": [1.85],
                "rank_in_tenant_type": [1],
                "vertex_type": ["RESOURCE"],
                "source": ["REAL"],
                "tenant_id": [tenant_real],
                "entity_id": ["d1"],
            }
        ),
        gx_dir / "pagerank" / "part-0.parquet",
    )
    pq.write_table(
        pa.table(
            {
                "signal_id": ["sig-1"],
                "signal_type": ["MULTIPLE_ROLE_ASSIGNMENTS"],
                "classification": ["REVIEW_SIGNAL"],
                "severity": ["MEDIUM"],
                "source": ["REAL"],
                "tenant_id": [tenant_real],
                "vertex_id": [f"REAL:{tenant_real}:USER:u1"],
                "entity_id": ["u1"],
                "metric_value": [2],
                "details": ["User assigned 2 distinct roles"],
                "review_note": ["Potential anomaly signal"],
            }
        ),
        gx_dir / "anomalies" / "part-0.parquet",
    )
    pq.write_table(
        pa.table(
            {
                "id": [f"REAL:{tenant_real}:USER:u1"],
                "source": ["REAL"],
                "tenant_id": [tenant_real],
                "degree_match": [True],
            }
        ),
        gx_dir / "comparison" / "part-0.parquet",
    )
    pq.write_table(
        pa.table({"partition_strategy": ["EdgePartition2D"]}),
        gx_dir / "benchmarks" / "part-0.parquet",
    )


def test_snapshot_contract_and_config_validation() -> None:
    tid = str(uuid.uuid4()).upper()
    ws = datetime(2026, 12, 28, 10, 0, 0, tzinfo=timezone.utc)
    we = datetime(2026, 12, 28, 10, 10, 0, tzinfo=timezone.utc)
    snap = AnalyticsSnapshot(
        tenant_id=tid,
        source="real",
        metric_key=" gold.kpi_tumbling_10m ",
        window_start=ws,
        window_end=we,
        metric_value={"event_count": 10},
        generated_at=we,
    )
    assert snap.tenant_id == tid.lower()
    assert snap.source == "REAL"
    assert snap.metric_key == "gold.kpi_tumbling_10m"

    with pytest.raises(ValueError):
        AnalyticsSnapshot("global", "REAL", "k", ws, we, {}, we)
    with pytest.raises(ValueError):
        AnalyticsSnapshot(tid, "UNKNOWN", "k", ws, we, {}, we)
    with pytest.raises(ValueError):
        AnalyticsSnapshot(tid, "REAL", "k", we, ws, {}, we)

    prev = os.environ.pop("ANALYTICS_DB_URL", None)
    try:
        with pytest.raises(ValueError):
            ExporterConfig.from_env()
    finally:
        if prev is not None:
            os.environ["ANALYTICS_DB_URL"] = prev


def test_collect_all_snapshots_from_gold_graphframes_and_graphx(tmp_path: Path) -> None:
    t_real = str(uuid.uuid4())
    t_sim = str(uuid.uuid4())
    _write_local_gold_and_graph_datasets(tmp_path, t_real, t_sim)

    cfg = _make_config(tmp_path)
    snaps, stats = collect_all_snapshots(cfg)

    assert stats["gold_loaded"] == 2
    assert stats["graphframes_loaded"] == 2
    assert stats["graphx_loaded"] == 2
    assert stats["graph_topology_loaded"] == 1
    assert stats["skipped_invalid_source_rows"] == 1

    keys = {(s.source, s.tenant_id, s.metric_key) for s in snaps}
    assert ("REAL", t_real, "gold.kpi_tumbling_10m") in keys
    assert ("SIMULATED", t_sim, "gold.kpi_tumbling_10m") in keys
    assert ("REAL", t_real, "graphframes.summary") in keys
    assert ("REAL", t_real, "graphframes.anomalies") in keys
    assert ("REAL", t_real, "graphx.summary") in keys
    assert ("REAL", t_real, "graphx.anomalies") in keys
    assert ("REAL", t_real, "graph.topology") in keys


def test_dedup_incremental_watermark_and_retry_recovery() -> None:
    tid = str(uuid.uuid4())
    t_old = datetime(2026, 12, 28, 10, 0, 0, tzinfo=timezone.utc)
    t_new = datetime(2026, 12, 28, 11, 0, 0, tzinfo=timezone.utc)

    s_old = AnalyticsSnapshot(tid, "REAL", "graphx.summary", SNAPSHOT_WINDOW_SENTINEL, SNAPSHOT_WINDOW_SENTINEL, {"v": 1}, t_old)
    s_new = AnalyticsSnapshot(tid, "REAL", "graphx.summary", SNAPSHOT_WINDOW_SENTINEL, SNAPSHOT_WINDOW_SENTINEL, {"v": 2}, t_new)

    deduped = deduplicate_newest([s_old, s_new])
    assert len(deduped) == 1
    assert deduped[0].metric_value == {"v": 2}

    filtered, skipped = filter_incremental_snapshots([s_old, s_new], {("graphx.summary", "REAL"): t_old})
    assert skipped == 1
    assert filtered == [s_new]

    attempts = {"count": 0}
    sleeps: list[float] = []

    def _flaky() -> str:
        attempts["count"] += 1
        if attempts["count"] < 3:
            raise psycopg.OperationalError("transient disconnect")
        return "recovered"

    result = run_with_retry(_flaky, max_retries=3, base_delay_seconds=0.5, max_delay_seconds=2.0, sleep_fn=sleeps.append)
    assert result == "recovered"
    assert sleeps == [0.5, 1.0]


ADMIN_DB_URL = os.getenv("ANALYTICS_TEST_ADMIN_URL", "").strip()
EXPORTER_DB_URL = os.getenv("ANALYTICS_DB_URL", "").strip()


@pytest.mark.skipif(
    not (ADMIN_DB_URL and EXPORTER_DB_URL),
    reason="ANALYTICS_TEST_ADMIN_URL and ANALYTICS_DB_URL required for live PostgreSQL tests",
)
def test_live_postgres_idempotency_freshness_isolation_and_least_privilege(tmp_path: Path) -> None:
    real_tenant_id = str(uuid.uuid4())
    sim_tenant_id = str(uuid.uuid4())
    user_id = str(uuid.uuid4())

    # Seed a real workspace in tenants via admin connection
    with open_connection(ADMIN_DB_URL) as admin_conn:
        with admin_conn.transaction():
            with admin_conn.cursor() as cur:
                cur.execute(
                    "INSERT INTO users (id, name, email, password_hash) VALUES (%s, %s, %s, %s)",
                    (user_id, "Analytics Owner", f"owner-{user_id}@example.com", "hash"),
                )
                cur.execute(
                    "INSERT INTO tenants (id, name, slug) VALUES (%s, %s, %s)",
                    (real_tenant_id, "Real Workspace", f"real-{real_tenant_id[:8]}"),
                )

    try:
        with open_connection(EXPORTER_DB_URL) as exp_conn:
            # 1. Verify least privilege: cannot read users/deals/tenants.slug or DELETE analytics_snapshots
            for forbidden_sql in (
                "SELECT id FROM users LIMIT 1",
                "SELECT id FROM deals LIMIT 1",
                "SELECT slug FROM tenants LIMIT 1",
                "DELETE FROM analytics_snapshots",
            ):
                with pytest.raises(InsufficientPrivilege):
                    with exp_conn.transaction():
                        with exp_conn.cursor() as cur:
                            cur.execute(forbidden_sql)

            t1 = datetime(2026, 12, 28, 12, 0, 0, tzinfo=timezone.utc)
            t2 = t1 + timedelta(minutes=10)
            t3 = t1 + timedelta(minutes=20)

            real_v2 = AnalyticsSnapshot(
                real_tenant_id,
                "REAL",
                "gold.kpi_tumbling_10m",
                t1,
                t2,
                {"event_count": 20, "version": "t2"},
                t2,
            )
            sim_valid = AnalyticsSnapshot(
                sim_tenant_id,
                "SIMULATED",
                "gold.kpi_tumbling_10m",
                t1,
                t2,
                {"event_count": 50},
                t2,
            )
            # Synthetic snapshot colliding with a real workspace ID must be rejected
            sim_collision = AnalyticsSnapshot(
                real_tenant_id,
                "SIMULATED",
                "gold.kpi_tumbling_10m",
                t1,
                t2,
                {"event_count": 999},
                t3,
            )

            # 2. First export
            res1 = upsert_snapshots(exp_conn, [real_v2, sim_valid, sim_collision])
            assert res1["upserted"] == 2
            assert res1["rejected_synthetic_collision"] == 1

            # 3. Idempotent replay (exact same generated_at -> 0 updates, no duplicates)
            res2 = upsert_snapshots(exp_conn, [real_v2, sim_valid])
            assert res2["upserted"] == 0
            assert res2["stale_or_unchanged"] == 2

            # 4. Stale snapshot (t1 < t2) must NOT overwrite t2
            real_stale = AnalyticsSnapshot(
                real_tenant_id,
                "REAL",
                "gold.kpi_tumbling_10m",
                t1,
                t2,
                {"event_count": 1, "version": "stale"},
                t1,
            )
            res_stale = upsert_snapshots(exp_conn, [real_stale])
            assert res_stale["upserted"] == 0

            # 5. Newer snapshot (t3 > t2) DOES overwrite t2
            real_v3 = AnalyticsSnapshot(
                real_tenant_id,
                "REAL",
                "gold.kpi_tumbling_10m",
                t1,
                t2,
                {"event_count": 30, "version": "t3"},
                t3,
            )
            res_newer = upsert_snapshots(exp_conn, [real_v3])
            assert res_newer["upserted"] == 1

            with exp_conn.cursor() as cur:
                cur.execute(
                    """
                    SELECT source, metric_value, generated_at
                    FROM analytics_snapshots
                    WHERE tenant_id IN (%s::uuid, %s::uuid)
                    ORDER BY source
                    """,
                    (real_tenant_id, sim_tenant_id),
                )
                rows = cur.fetchall()
                assert len(rows) == 2
                assert rows[0][0] == "REAL"
                assert rows[0][1]["version"] == "t3"
                assert rows[1][0] == "SIMULATED"

            watermarks = fetch_watermarks(exp_conn)
            assert ("gold.kpi_tumbling_10m", "REAL") in watermarks
    finally:
        with open_connection(ADMIN_DB_URL) as admin_conn:
            with admin_conn.transaction():
                with admin_conn.cursor() as cur:
                    cur.execute(
                        "DELETE FROM analytics_snapshots WHERE tenant_id IN (%s::uuid, %s::uuid)",
                        (real_tenant_id, sim_tenant_id),
                    )
                    cur.execute("DELETE FROM tenants WHERE id = %s::uuid", (real_tenant_id,))
                    cur.execute("DELETE FROM users WHERE id = %s::uuid", (user_id,))


@pytest.mark.skipif(
    not (EXPORTER_DB_URL and os.getenv("RUN_LIVE_MINIO_EXPORT_TEST") == "1"),
    reason="EXPORTER_DB_URL and RUN_LIVE_MINIO_EXPORT_TEST=1 required for live MinIO -> PostgreSQL export test",
)
def test_live_minio_graphframes_and_graphx_export(tmp_path: Path) -> None:
    cfg = ExporterConfig.from_env({"gold_base_path": str(tmp_path / "empty_gold")})
    summary = run_export_cycle(cfg, incremental=False)
    assert summary["graphframes_loaded"] > 0
    assert summary["graphx_loaded"] > 0
    assert summary["attempted"] > 0
