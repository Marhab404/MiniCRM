from __future__ import annotations

from datetime import datetime
import logging
import time
from typing import Any, Callable, Dict, Iterable, List, Optional, Tuple, TypeVar

import psycopg

from bigdata.export.contract import AnalyticsSnapshot

logger = logging.getLogger("minicrm.export.db")

T = TypeVar("T")

UPSERT_SNAPSHOT_SQL = """
INSERT INTO analytics_snapshots (
    tenant_id,
    source,
    metric_key,
    window_start,
    window_end,
    metric_value,
    generated_at,
    exported_at
) VALUES (%s, %s, %s, %s, %s, %s::jsonb, %s, CURRENT_TIMESTAMP)
ON CONFLICT (tenant_id, source, metric_key, window_start, window_end)
DO UPDATE SET
    metric_value = EXCLUDED.metric_value,
    generated_at = EXCLUDED.generated_at,
    exported_at = CURRENT_TIMESTAMP
WHERE EXCLUDED.generated_at > analytics_snapshots.generated_at
RETURNING id::text;
"""


def run_with_retry(
    operation: Callable[[], T],
    *,
    max_retries: int = 3,
    base_delay_seconds: float = 1.0,
    max_delay_seconds: float = 15.0,
    retryable_exceptions: Tuple[type[BaseException], ...] = (psycopg.OperationalError, OSError),
    sleep_fn: Callable[[float], None] = time.sleep,
) -> T:
    """Execute operation with capped exponential backoff on transient failures."""
    attempt = 0
    while True:
        try:
            return operation()
        except retryable_exceptions as exc:
            if attempt >= max_retries:
                raise
            delay = min(max_delay_seconds, base_delay_seconds * (2**attempt))
            logger.warning(
                "Transient error on attempt %d/%d (%s); retrying in %.2fs",
                attempt + 1,
                max_retries,
                exc,
                delay,
            )
            sleep_fn(delay)
            attempt += 1


def fetch_watermarks(conn: psycopg.Connection[Any]) -> Dict[Tuple[str, str], datetime]:
    """Query latest persisted generated_at per (metric_key, source) for incremental exports."""
    watermarks: Dict[Tuple[str, str], datetime] = {}
    with conn.cursor() as cur:
        cur.execute(
            """
            SELECT metric_key, source, MAX(generated_at)
            FROM analytics_snapshots
            GROUP BY metric_key, source
            """
        )
        for metric_key, source, max_gen in cur.fetchall():
            if max_gen is not None:
                watermarks[(str(metric_key), str(source))] = max_gen
    return watermarks


def deduplicate_newest(snapshots: Iterable[AnalyticsSnapshot]) -> List[AnalyticsSnapshot]:
    """Keep only the freshest snapshot per natural conflict key within a batch."""
    by_key: Dict[tuple[str, str, str, datetime, datetime], AnalyticsSnapshot] = {}
    for snap in snapshots:
        key = snap.conflict_key
        existing = by_key.get(key)
        if existing is None or snap.generated_at > existing.generated_at:
            by_key[key] = snap
    return [by_key[k] for k in sorted(by_key.keys())]


def filter_synthetic_workspace_collisions(
    conn: psycopg.Connection[Any],
    snapshots: List[AnalyticsSnapshot],
) -> Tuple[List[AnalyticsSnapshot], List[AnalyticsSnapshot]]:
    """Reject SIMULATED snapshots whose tenant_id matches any real workspace in tenants."""
    simulated_tenants = sorted({s.tenant_id for s in snapshots if s.source == "SIMULATED"})
    if not simulated_tenants:
        return snapshots, []

    with conn.cursor() as cur:
        cur.execute(
            "SELECT id::text FROM tenants WHERE id = ANY(%s::uuid[])",
            (simulated_tenants,),
        )
        real_tenant_ids = {row[0] for row in cur.fetchall()}

    if not real_tenant_ids:
        return snapshots, []

    accepted: List[AnalyticsSnapshot] = []
    rejected: List[AnalyticsSnapshot] = []
    for snap in snapshots:
        if snap.source == "SIMULATED" and snap.tenant_id in real_tenant_ids:
            rejected.append(snap)
        else:
            accepted.append(snap)
    return accepted, rejected


def upsert_snapshots(
    conn: psycopg.Connection[Any],
    snapshots: Iterable[AnalyticsSnapshot],
    *,
    batch_size: int = 500,
) -> Dict[str, int]:
    """Idempotently upsert analytics snapshots with freshness and synthetic-isolation guards."""
    deduped = deduplicate_newest(snapshots)
    if not deduped:
        return {
            "attempted": 0,
            "upserted": 0,
            "stale_or_unchanged": 0,
            "rejected_synthetic_collision": 0,
        }

    accepted, rejected = filter_synthetic_workspace_collisions(conn, deduped)
    if rejected:
        logger.warning(
            "Rejected %d SIMULATED snapshot(s) colliding with real workspace IDs",
            len(rejected),
        )

    upserted = 0
    with conn.transaction():
        with conn.cursor() as cur:
            for start in range(0, len(accepted), batch_size):
                chunk = accepted[start : start + batch_size]
                for snap in chunk:
                    cur.execute(
                        UPSERT_SNAPSHOT_SQL,
                        (
                            snap.tenant_id,
                            snap.source,
                            snap.metric_key,
                            snap.window_start,
                            snap.window_end,
                            snap.metric_json(),
                            snap.generated_at,
                        ),
                    )
                    if cur.fetchone() is not None:
                        upserted += 1

    return {
        "attempted": len(accepted),
        "upserted": upserted,
        "stale_or_unchanged": len(accepted) - upserted,
        "rejected_synthetic_collision": len(rejected),
    }


def open_connection(db_url: str, *, connect_timeout: int = 5) -> psycopg.Connection[Any]:
    """Open a PostgreSQL connection using dedicated least-privilege credentials."""
    return psycopg.connect(db_url, connect_timeout=connect_timeout)
