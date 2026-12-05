from __future__ import annotations

from dataclasses import dataclass
import json
from pathlib import Path

from .config import ProducerConfig
from .generator import (
    SaaSEventGenerator,
    generate_historical_stream,
    generate_tenants,
)


@dataclass(frozen=True)
class BatchSummary:
    tenants_file: Path
    events_file: Path
    manifest_file: Path
    tenant_count: int
    event_count: int
    late_events: int
    duplicate_events: int


def write_batch_dataset(cfg: ProducerConfig) -> BatchSummary:
    """Generate 200+ synthetic tenants and 50,000+ historical JSONL events deterministically."""
    cfg.output_dir.mkdir(parents=True, exist_ok=True)
    tenants_path = cfg.output_dir / "tenants.jsonl"
    events_path = cfg.output_dir / "historical_events.jsonl"
    manifest_path = cfg.output_dir / "manifest.json"

    tenants = generate_tenants(cfg.seed, cfg.tenant_count)
    with tenants_path.open("w", encoding="utf-8") as tf:
        for tenant in tenants:
            tf.write(json.dumps(tenant.to_reference_dict(), separators=(",", ":")) + "\n")

    generator = SaaSEventGenerator(
        tenants,
        seed=cfg.seed,
        late_rate=cfg.late_rate,
        duplicate_rate=cfg.duplicate_rate,
    )

    late_events = 0
    duplicate_events = 0
    with events_path.open("w", encoding="utf-8") as ef:
        for rec in generate_historical_stream(
            generator,
            event_count=cfg.batch_events,
            reference_time=cfg.reference_time,
            days=cfg.batch_days,
            seed=cfg.seed,
        ):
            if rec.is_late:
                late_events += 1
            if rec.is_duplicate:
                duplicate_events += 1
            ef.write(rec.event.to_json_line() + "\n")

    manifest = {
        "seed": cfg.seed,
        "source_header": "SIMULATED",
        "kafka_topic": cfg.kafka_topic,
        "tenant_count": len(tenants),
        "event_count": cfg.batch_events,
        "late_events": late_events,
        "duplicate_events": duplicate_events,
        "late_rate": round(late_events / float(cfg.batch_events), 4),
        "duplicate_rate": round(duplicate_events / float(cfg.batch_events), 4),
        "reference_time": cfg.reference_time.isoformat().replace("+00:00", "Z"),
        "batch_days": cfg.batch_days,
        "tenants_file": str(tenants_path),
        "events_file": str(events_path),
    }
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")

    return BatchSummary(
        tenants_file=tenants_path,
        events_file=events_path,
        manifest_file=manifest_path,
        tenant_count=len(tenants),
        event_count=cfg.batch_events,
        late_events=late_events,
        duplicate_events=duplicate_events,
    )
