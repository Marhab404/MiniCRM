from __future__ import annotations

import argparse
import json
import logging
import signal
import sys
import time
from typing import Any, Callable, Dict, List, Optional

from bigdata.export.contract import AnalyticsSnapshot, ExporterConfig
from bigdata.export.db import fetch_watermarks, open_connection, run_with_retry, upsert_snapshots
from bigdata.export.readers import collect_all_snapshots

logger = logging.getLogger("minicrm.export")


def filter_incremental_snapshots(
    snapshots: List[AnalyticsSnapshot],
    watermarks: Dict[tuple[str, str], Any],
) -> tuple[List[AnalyticsSnapshot], int]:
    """Filter out snapshots not newer than the latest exported watermark per (metric_key, source)."""
    selected: List[AnalyticsSnapshot] = []
    skipped = 0
    for snap in snapshots:
        wm = watermarks.get((snap.metric_key, snap.source))
        if wm is not None and snap.generated_at <= wm:
            skipped += 1
        else:
            selected.append(snap)
    return selected, skipped


def run_export_cycle(
    config: ExporterConfig,
    *,
    incremental: bool = True,
    collector: Callable[[ExporterConfig], tuple[List[AnalyticsSnapshot], Dict[str, Any]]] = collect_all_snapshots,
    sleep_fn: Callable[[float], None] = time.sleep,
) -> Dict[str, Any]:
    """Execute one resilient, idempotent export cycle from MinIO analytics datasets to PostgreSQL."""
    snapshots, read_stats = run_with_retry(
        lambda: collector(config),
        max_retries=config.max_retries,
        base_delay_seconds=config.retry_base_seconds,
        max_delay_seconds=config.retry_max_seconds,
        sleep_fn=sleep_fn,
    )

    def _persist() -> Dict[str, Any]:
        with open_connection(config.db_url) as conn:
            skipped_by_watermark = 0
            to_export = snapshots
            if incremental:
                watermarks = fetch_watermarks(conn)
                to_export, skipped_by_watermark = filter_incremental_snapshots(snapshots, watermarks)

            db_stats = upsert_snapshots(conn, to_export, batch_size=config.batch_size)
            return {
                **db_stats,
                "skipped_by_watermark": skipped_by_watermark,
            }

    persist_stats = run_with_retry(
        _persist,
        max_retries=config.max_retries,
        base_delay_seconds=config.retry_base_seconds,
        max_delay_seconds=config.retry_max_seconds,
        sleep_fn=sleep_fn,
    )

    return {
        "snapshot_id": config.graph_snapshot_id,
        "incremental": incremental,
        **read_stats,
        **persist_stats,
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="minicrm-analytics-exporter",
        description="MiniCRM independent Big Data -> PostgreSQL analytics_snapshots exporter.",
    )
    p.add_argument("--db-url", default=None, help="Override ANALYTICS_DB_URL.")
    p.add_argument("--minio-endpoint", default=None, help="Override MINIO_ENDPOINT.")
    p.add_argument("--gold-base", default=None, help="Override GOLD_BASE_PATH.")
    p.add_argument("--graphframes-base", default=None, help="Override GRAPHFRAMES_BASE_PATH.")
    p.add_argument("--graphx-base", default=None, help="Override GRAPHX_BASE_PATH.")
    p.add_argument("--snapshot-id", default=None, help="Override GRAPH_SNAPSHOT_ID.")
    p.add_argument("--interval-seconds", type=float, default=None, help="Polling interval in seconds.")
    p.add_argument("--batch-size", type=int, default=None, help="Upsert batch size.")
    p.add_argument("--max-retries", type=int, default=None, help="Max transient retries.")
    p.add_argument("--once", action="store_true", help="Run a single export cycle and exit.")
    p.add_argument(
        "--full-refresh",
        action="store_true",
        help="Evaluate all discovered snapshots without skipping via DB watermark (still freshness-guarded).",
    )
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    config = ExporterConfig.from_env(
        {
            "db_url": args.db_url,
            "minio_endpoint": args.minio_endpoint,
            "gold_base_path": args.gold_base,
            "graphframes_base_path": args.graphframes_base,
            "graphx_base_path": args.graphx_base,
            "graph_snapshot_id": args.snapshot_id,
            "interval_seconds": args.interval_seconds,
            "batch_size": args.batch_size,
            "max_retries": args.max_retries,
        }
    )

    stop_requested = False

    def _handle_stop(_signum: int, _frame: Any) -> None:
        nonlocal stop_requested
        stop_requested = True

    signal.signal(signal.SIGINT, _handle_stop)
    signal.signal(signal.SIGTERM, _handle_stop)

    incremental = not args.full_refresh
    while not stop_requested:
        summary = run_export_cycle(config, incremental=incremental)
        print(json.dumps(summary, indent=2))
        if args.once or stop_requested:
            break
        remaining = config.interval_seconds
        while remaining > 0 and not stop_requested:
            step = min(1.0, remaining)
            time.sleep(step)
            remaining -= step

    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
