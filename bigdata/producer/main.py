from __future__ import annotations

import argparse
from dataclasses import replace
import json
import logging
from pathlib import Path
import signal
import sys
import threading

# Allow running both `python -m producer.main` and `python bigdata/producer/main.py`.
if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from producer.batch import write_batch_dataset
from producer.config import load_config, parse_utc_timestamp, validate_config_values
from producer.kafka_stream import KafkaProducerAdapter, stream_events


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="minicrm-event-producer",
        description="Generic SaaS synthetic event generator & Kafka publisher for MiniCRM Big Data.",
    )
    sub = parser.add_subparsers(dest="command", required=True)

    batch_p = sub.add_parser("batch", help="Generate reference tenants and historical JSONL events.")
    batch_p.add_argument("--seed", type=int, default=None, help="Random seed for reproducibility.")
    batch_p.add_argument("--tenants", type=int, default=None, help="Number of synthetic tenants (default: 200).")
    batch_p.add_argument("--events", type=int, default=None, help="Historical event count (default: 50000).")
    batch_p.add_argument("--days", type=int, default=None, help="Historical time window in days (default: 30).")
    batch_p.add_argument("--late-rate", type=float, default=None, help="Fraction of late events (default: 0.05).")
    batch_p.add_argument("--duplicate-rate", type=float, default=None, help="Fraction of duplicate events (default: 0.02).")
    batch_p.add_argument("--output-dir", type=Path, default=None, help="Dataset output directory.")
    batch_p.add_argument("--reference-time", type=str, default=None, help="UTC ISO-8601 end timestamp.")

    stream_p = sub.add_parser("stream", help="Continuously publish simulated SaaS events to Kafka.")
    stream_p.add_argument("--brokers", type=str, default=None, help="Comma-separated Kafka bootstrap servers.")
    stream_p.add_argument("--topic", type=str, default=None, help="Target Kafka topic (default: saas_events).")
    stream_p.add_argument("--rate", type=float, default=None, help="Events per second (default: 20).")
    stream_p.add_argument("--seed", type=int, default=None, help="Random seed.")
    stream_p.add_argument("--tenants", type=int, default=None, help="Synthetic tenant count (default: 200).")
    stream_p.add_argument("--late-rate", type=float, default=None, help="Fraction of late events (default: 0.05).")
    stream_p.add_argument("--duplicate-rate", type=float, default=None, help="Fraction of duplicate events (default: 0.02).")
    stream_p.add_argument("--max-events", type=int, default=None, help="Optional maximum events before stopping.")
    stream_p.add_argument("--duration", type=float, default=None, help="Optional duration in seconds before stopping.")

    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    cfg = load_config()

    logging.basicConfig(
        level=getattr(logging, cfg.log_level, logging.INFO),
        format="%(asctime)s %(levelname)s %(name)s %(message)s",
    )

    if args.command == "batch":
        cfg = replace(
            cfg,
            seed=args.seed if args.seed is not None else cfg.seed,
            tenant_count=args.tenants if args.tenants is not None else cfg.tenant_count,
            batch_events=args.events if args.events is not None else cfg.batch_events,
            batch_days=args.days if args.days is not None else cfg.batch_days,
            late_rate=args.late_rate if args.late_rate is not None else cfg.late_rate,
            duplicate_rate=args.duplicate_rate if args.duplicate_rate is not None else cfg.duplicate_rate,
            output_dir=args.output_dir if args.output_dir is not None else cfg.output_dir,
            reference_time=(
                parse_utc_timestamp(args.reference_time)
                if args.reference_time is not None
                else cfg.reference_time
            ),
        )
        validate_config_values(
            tenant_count=cfg.tenant_count,
            batch_events=cfg.batch_events,
            batch_days=cfg.batch_days,
            rate_eps=cfg.rate_eps,
            late_rate=cfg.late_rate,
            duplicate_rate=cfg.duplicate_rate,
        )
        summary = write_batch_dataset(cfg)
        print(
            json.dumps(
                {
                    "tenants_file": str(summary.tenants_file),
                    "events_file": str(summary.events_file),
                    "manifest_file": str(summary.manifest_file),
                    "tenant_count": summary.tenant_count,
                    "event_count": summary.event_count,
                    "late_events": summary.late_events,
                    "duplicate_events": summary.duplicate_events,
                }
            )
        )
        return 0

    if args.command == "stream":
        brokers = (
            tuple(b.strip() for b in args.brokers.split(",") if b.strip())
            if args.brokers is not None
            else cfg.kafka_brokers
        )
        cfg = replace(
            cfg,
            kafka_brokers=brokers,
            kafka_topic=args.topic.strip() if args.topic is not None else cfg.kafka_topic,
            rate_eps=args.rate if args.rate is not None else cfg.rate_eps,
            seed=args.seed if args.seed is not None else cfg.seed,
            tenant_count=args.tenants if args.tenants is not None else cfg.tenant_count,
            late_rate=args.late_rate if args.late_rate is not None else cfg.late_rate,
            duplicate_rate=args.duplicate_rate if args.duplicate_rate is not None else cfg.duplicate_rate,
        )
        validate_config_values(
            tenant_count=cfg.tenant_count,
            batch_events=cfg.batch_events,
            batch_days=cfg.batch_days,
            rate_eps=cfg.rate_eps,
            late_rate=cfg.late_rate,
            duplicate_rate=cfg.duplicate_rate,
        )

        stop_event = threading.Event()

        def handle_signal(_signum: int, _frame: object) -> None:
            stop_event.set()

        signal.signal(signal.SIGINT, handle_signal)
        signal.signal(signal.SIGTERM, handle_signal)

        adapter = KafkaProducerAdapter(cfg.kafka_brokers)
        summary = stream_events(
            cfg,
            adapter,
            stop_event=stop_event,
            max_events=args.max_events,
            duration_seconds=args.duration,
        )
        print(
            json.dumps(
                {
                    "sent_events": summary.sent_events,
                    "late_events": summary.late_events,
                    "duplicate_events": summary.duplicate_events,
                    "elapsed_seconds": round(summary.elapsed_seconds, 3),
                }
            )
        )
        return 0

    return 1


if __name__ == "__main__":
    raise SystemExit(main())
