from __future__ import annotations

import argparse
from collections import deque
from dataclasses import dataclass, replace
from datetime import datetime, timedelta, timezone
import json
import logging
import os
from pathlib import Path
import random
import signal
import sys
import threading
import time
from typing import Any, Callable, Dict, Iterator, List, Optional, Tuple
import uuid

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

SECTORS: Tuple[str, ...] = (
    "FinTech",
    "HealthTech",
    "SaaS",
    "E-Commerce",
    "Logistics",
    "EdTech",
    "Manufacturing",
    "RealEstate",
)

PLANS: Tuple[Tuple[str, int, int, float], ...] = (
    ("FREE", 0, 5, 1.0),
    ("PRO", 49, 25, 3.0),
    ("ENTERPRISE", 199, 100, 8.0),
)


@dataclass(frozen=True)
class ActionSpec:
    action: str
    resource_type: str
    allowed_roles: Tuple[str, ...]
    weight: int
    min_ms: int
    max_ms: int
    has_resource: bool = True


ACTION_CATALOG: Tuple[ActionSpec, ...] = (
    ActionSpec("auth.login", "auth", ("ADMIN", "MANAGER", "MEMBER"), 10, 40, 220, has_resource=False),
    ActionSpec("auth.session.refresh", "auth", ("ADMIN", "MANAGER", "MEMBER"), 4, 10, 80, has_resource=False),
    ActionSpec("workspace.read", "workspace", ("ADMIN", "MANAGER", "MEMBER"), 6, 15, 90),
    ActionSpec("workspace.update", "workspace", ("ADMIN",), 1, 60, 260),
    ActionSpec("membership.read", "membership", ("ADMIN", "MANAGER"), 3, 20, 110),
    ActionSpec("membership.add", "membership", ("ADMIN",), 1, 80, 320),
    ActionSpec("membership.role.update", "membership", ("ADMIN",), 1, 70, 280),
    ActionSpec("company.list", "company", ("ADMIN", "MANAGER", "MEMBER"), 14, 25, 180, has_resource=False),
    ActionSpec("company.create", "company", ("ADMIN", "MANAGER"), 7, 55, 290),
    ActionSpec("company.update", "company", ("ADMIN", "MANAGER"), 7, 45, 250),
    ActionSpec("company.delete", "company", ("ADMIN", "MANAGER"), 1, 60, 310),
    ActionSpec("contact.list", "contact", ("ADMIN", "MANAGER", "MEMBER"), 14, 25, 180, has_resource=False),
    ActionSpec("contact.create", "contact", ("ADMIN", "MANAGER"), 8, 50, 270),
    ActionSpec("contact.update", "contact", ("ADMIN", "MANAGER"), 7, 40, 240),
    ActionSpec("contact.delete", "contact", ("ADMIN", "MANAGER"), 1, 55, 290),
    ActionSpec("deal.list", "deal", ("ADMIN", "MANAGER", "MEMBER"), 14, 30, 210, has_resource=False),
    ActionSpec("deal.summary", "deal", ("ADMIN", "MANAGER", "MEMBER"), 6, 35, 240, has_resource=False),
    ActionSpec("deal.create", "deal", ("ADMIN", "MANAGER"), 8, 60, 340),
    ActionSpec("deal.stage_change", "deal", ("ADMIN", "MANAGER"), 8, 45, 290),
    ActionSpec("deal.update", "deal", ("ADMIN", "MANAGER"), 6, 45, 260),
    ActionSpec("deal.delete", "deal", ("ADMIN", "MANAGER"), 1, 65, 320),
    ActionSpec("audit.list", "audit", ("ADMIN", "MANAGER"), 4, 40, 260, has_resource=False),
)


def format_utc_iso(ts: datetime) -> str:
    return ts.astimezone(timezone.utc).isoformat().replace("+00:00", "Z")


def parse_utc_timestamp(raw: str) -> datetime:
    cleaned = raw.strip()
    if cleaned.endswith("Z"):
        cleaned = cleaned[:-1] + "+00:00"
    dt = datetime.fromisoformat(cleaned)
    return dt.replace(tzinfo=timezone.utc) if dt.tzinfo is None else dt.astimezone(timezone.utc)


@dataclass(frozen=True)
class TenantMember:
    user_id: str
    role_id: str


@dataclass(frozen=True)
class TenantProfile:
    tenant_id: str
    tenant_code: str
    sector: str
    plan: str
    monthly_price_usd: int
    max_seats: int
    activity_weight: float
    members: Tuple[TenantMember, ...]
    resource_ids: Dict[str, Tuple[str, ...]]

    def to_reference_dict(self) -> Dict[str, Any]:
        return {
            "tenant_id": self.tenant_id,
            "tenant_code": self.tenant_code,
            "sector": self.sector,
            "plan": self.plan,
            "monthly_price_usd": self.monthly_price_usd,
            "max_seats": self.max_seats,
        }


@dataclass(frozen=True)
class ActivityEvent:
    event_id: str
    tenant_id: Optional[str]
    user_id: Optional[str]
    role_id: Optional[str]
    resource_id: Optional[str]
    resource_type: str
    action: str
    status: str
    error_code: Optional[str]
    duration_ms: int
    event_time: str

    def to_dict(self) -> Dict[str, Any]:
        return {
            "event_id": self.event_id,
            "tenant_id": self.tenant_id,
            "user_id": self.user_id,
            "role_id": self.role_id,
            "resource_id": self.resource_id,
            "resource_type": self.resource_type,
            "action": self.action,
            "status": self.status,
            "error_code": self.error_code,
            "duration_ms": self.duration_ms,
            "event_time": self.event_time,
        }

    def to_json_line(self) -> str:
        return json.dumps(self.to_dict(), separators=(",", ":"))

    def to_json_bytes(self) -> bytes:
        return self.to_json_line().encode("utf-8")


@dataclass(frozen=True)
class GeneratedRecord:
    event: ActivityEvent
    is_late: bool
    is_duplicate: bool


@dataclass(frozen=True)
class ProducerConfig:
    kafka_brokers: Tuple[str, ...] = ("localhost:9094",)
    kafka_topic: str = "saas_events"
    seed: int = 42
    tenant_count: int = 200
    batch_events: int = 50000
    batch_days: int = 30
    rate_eps: float = 20.0
    late_rate: float = 0.05
    duplicate_rate: float = 0.02
    output_dir: Path = Path("bigdata/datasets")
    reference_time: datetime = datetime(2026, 12, 1, 0, 0, 0, tzinfo=timezone.utc)
    log_level: str = "INFO"


def load_config() -> ProducerConfig:
    brokers = tuple(b.strip() for b in os.getenv("KAFKA_BROKERS", "localhost:9094").split(",") if b.strip())
    cfg = ProducerConfig(
        kafka_brokers=brokers or ("localhost:9094",),
        kafka_topic=os.getenv("KAFKA_TOPIC", "saas_events").strip() or "saas_events",
        seed=int(os.getenv("PRODUCER_SEED", "42")),
        tenant_count=int(os.getenv("PRODUCER_TENANTS", "200")),
        batch_events=int(os.getenv("PRODUCER_BATCH_EVENTS", "50000")),
        batch_days=int(os.getenv("PRODUCER_BATCH_DAYS", "30")),
        rate_eps=float(os.getenv("PRODUCER_RATE_EPS", "20")),
        late_rate=float(os.getenv("PRODUCER_LATE_RATE", "0.05")),
        duplicate_rate=float(os.getenv("PRODUCER_DUPLICATE_RATE", "0.02")),
        output_dir=Path(os.getenv("PRODUCER_OUTPUT_DIR", "bigdata/datasets").strip()),
        reference_time=parse_utc_timestamp(os.getenv("PRODUCER_REFERENCE_TIME", "2026-12-01T00:00:00Z")),
        log_level=os.getenv("LOG_LEVEL", "INFO").strip().upper() or "INFO",
    )
    validate_config_values(cfg)
    return cfg


def validate_config_values(cfg: ProducerConfig) -> None:
    if cfg.tenant_count < 1 or cfg.batch_events < 1 or cfg.batch_days < 1 or cfg.rate_eps <= 0:
        raise ValueError("tenant_count, batch_events, batch_days must be >= 1 and rate_eps > 0")
    if not (0.0 <= cfg.late_rate <= 0.5) or not (0.0 <= cfg.duplicate_rate <= 0.5):
        raise ValueError("late_rate and duplicate_rate must be between 0.0 and 0.5")


def _deterministic_uuid(rng: random.Random) -> str:
    return str(uuid.UUID(int=rng.getrandbits(128), version=4))


def generate_tenants(seed: int, count: int) -> List[TenantProfile]:
    rng = random.Random(seed)
    tenants: List[TenantProfile] = []
    for idx in range(count):
        tenant_id = _deterministic_uuid(rng)
        plan_name, price, seats, base_weight = rng.choices(PLANS, weights=(0.45, 0.35, 0.20), k=1)[0]
        sector = SECTORS[idx % len(SECTORS)]
        member_count = {"FREE": rng.randint(2, 4), "PRO": rng.randint(5, 10)}.get(plan_name, rng.randint(10, 18))
        members: List[TenantMember] = [TenantMember(user_id=_deterministic_uuid(rng), role_id="ADMIN")]
        for _ in range(member_count - 1):
            members.append(TenantMember(user_id=_deterministic_uuid(rng), role_id=rng.choices(("MANAGER", "MEMBER"), weights=(0.35, 0.65), k=1)[0]))
        resources = {
            "workspace": (tenant_id,),
            "membership": tuple(_deterministic_uuid(rng) for _ in range(3)),
            "company": tuple(_deterministic_uuid(rng) for _ in range(6)),
            "contact": tuple(_deterministic_uuid(rng) for _ in range(8)),
            "deal": tuple(_deterministic_uuid(rng) for _ in range(8)),
        }
        tenants.append(
            TenantProfile(
                tenant_id=tenant_id,
                tenant_code=f"TEN-{idx + 1:04d}",
                sector=sector,
                plan=plan_name,
                monthly_price_usd=price,
                max_seats=seats,
                activity_weight=round(base_weight * rng.uniform(0.7, 1.5), 3),
                members=tuple(members),
                resource_ids=resources,
            )
        )
    return tenants


class SaaSEventGenerator:
    """Seeded multi-tenant CRM activity stream with late arrivals and duplicates."""

    def __init__(
        self,
        tenants: List[TenantProfile],
        *,
        seed: int = 42,
        late_rate: float = 0.05,
        duplicate_rate: float = 0.02,
        replay_window: int = 256,
    ) -> None:
        self._tenants = tenants
        self._tenant_weights = [t.activity_weight for t in tenants]
        self._action_weights = [a.weight for a in ACTION_CATALOG]
        self._rng = random.Random(seed ^ 0x9E3779B9)
        self._late_rate = late_rate
        self._duplicate_rate = duplicate_rate
        self._recent: deque[ActivityEvent] = deque(maxlen=replay_window)

    def next_event(self, emit_time: datetime) -> GeneratedRecord:
        if self._recent and self._rng.random() < self._duplicate_rate:
            return GeneratedRecord(event=self._rng.choice(list(self._recent)), is_late=False, is_duplicate=True)

        tenant = self._rng.choices(self._tenants, weights=self._tenant_weights, k=1)[0]
        member = self._rng.choice(tenant.members)
        spec = self._rng.choices(ACTION_CATALOG, weights=self._action_weights, k=1)[0]

        is_late = self._rng.random() < self._late_rate
        lag_sec = self._rng.randint(120, 1800) if is_late else self._rng.randint(0, 15)
        event_ts = emit_time.astimezone(timezone.utc) - timedelta(seconds=lag_sec)

        authorized = member.role_id in spec.allowed_roles
        if not authorized:
            status, error_code = ("DENIED", "FORBIDDEN") if self._rng.random() < 0.90 else ("SUCCESS", None)
        elif self._rng.random() < 0.955:
            status, error_code = "SUCCESS", None
        else:
            status = "FAILURE"
            error_code = self._rng.choice(("VALIDATION_ERROR", "CONFLICT", "INTERNAL_ERROR"))

        resource_id = None
        if spec.has_resource:
            pool = tenant.resource_ids.get(spec.resource_type, ())
            if pool:
                resource_id = self._rng.choice(pool)

        event = ActivityEvent(
            event_id=_deterministic_uuid(self._rng),
            tenant_id=tenant.tenant_id,
            user_id=member.user_id,
            role_id=member.role_id,
            resource_id=resource_id,
            resource_type=spec.resource_type,
            action=spec.action,
            status=status,
            error_code=error_code,
            duration_ms=self._rng.randint(spec.min_ms, spec.max_ms),
            event_time=format_utc_iso(event_ts),
        )
        self._recent.append(event)
        return GeneratedRecord(event=event, is_late=is_late, is_duplicate=False)


def generate_historical_stream(
    generator: SaaSEventGenerator,
    *,
    event_count: int,
    reference_time: datetime,
    days: int = 30,
    seed: int = 42,
) -> Iterator[GeneratedRecord]:
    rng = random.Random(seed ^ 0xA5A5A5A5)
    start_ts = reference_time.astimezone(timezone.utc) - timedelta(days=days)
    total_sec = max(1, days * 86400)
    for idx in range(event_count):
        base_sec = int((idx / float(event_count)) * total_sec)
        jitter = rng.randint(0, max(1, total_sec // max(1, event_count)))
        emit_ts = min(reference_time.astimezone(timezone.utc), start_ts + timedelta(seconds=base_sec + jitter))
        yield generator.next_event(emit_ts)


def write_batch_dataset(cfg: ProducerConfig) -> Dict[str, Any]:
    """Generate tenants.jsonl, historical_events.jsonl, and manifest.json deterministically."""
    cfg.output_dir.mkdir(parents=True, exist_ok=True)
    tenants_path = cfg.output_dir / "tenants.jsonl"
    events_path = cfg.output_dir / "historical_events.jsonl"
    manifest_path = cfg.output_dir / "manifest.json"

    tenants = generate_tenants(cfg.seed, cfg.tenant_count)
    with tenants_path.open("w", encoding="utf-8") as tf:
        for tenant in tenants:
            tf.write(json.dumps(tenant.to_reference_dict(), separators=(",", ":")) + "\n")

    generator = SaaSEventGenerator(tenants, seed=cfg.seed, late_rate=cfg.late_rate, duplicate_rate=cfg.duplicate_rate)
    late_events = 0
    duplicate_events = 0
    with events_path.open("w", encoding="utf-8") as ef:
        for rec in generate_historical_stream(
            generator, event_count=cfg.batch_events, reference_time=cfg.reference_time, days=cfg.batch_days, seed=cfg.seed
        ):
            late_events += int(rec.is_late)
            duplicate_events += int(rec.is_duplicate)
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
        "reference_time": format_utc_iso(cfg.reference_time),
        "batch_days": cfg.batch_days,
        "tenants_file": str(tenants_path),
        "events_file": str(events_path),
    }
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    return manifest


class KafkaProducerAdapter:
    def __init__(self, brokers: Tuple[str, ...]) -> None:
        from kafka import KafkaProducer

        self._producer = KafkaProducer(bootstrap_servers=list(brokers), acks="all", retries=3, linger_ms=20)

    def send(self, topic: str, *, key: bytes, value: bytes, headers: List[Tuple[str, bytes]]) -> None:
        self._producer.send(topic, key=key, value=value, headers=headers)

    def flush(self, timeout: Optional[float] = None) -> None:
        self._producer.flush(timeout=timeout)

    def close(self, timeout: Optional[float] = None) -> None:
        self._producer.close(timeout=timeout)


def build_kafka_record_args(topic: str, event: ActivityEvent) -> Dict[str, Any]:
    return {
        "topic": topic,
        "key": (event.tenant_id or "global").encode("utf-8"),
        "value": event.to_json_bytes(),
        "headers": [("source", b"SIMULATED"), ("event_id", event.event_id.encode("utf-8"))],
    }


def stream_events(
    cfg: ProducerConfig,
    sender: Any,
    *,
    stop_event: Optional[threading.Event] = None,
    max_events: Optional[int] = None,
    duration_seconds: Optional[float] = None,
    sleep_fn: Optional[Callable[[float], None]] = None,
) -> Dict[str, Any]:
    """Stream synthetic SIMULATED ActivityEvent records to Kafka with provenance headers."""
    stopper = stop_event or threading.Event()
    tenants = generate_tenants(cfg.seed, cfg.tenant_count)
    generator = SaaSEventGenerator(tenants, seed=cfg.seed, late_rate=cfg.late_rate, duplicate_rate=cfg.duplicate_rate)
    interval = 1.0 / cfg.rate_eps
    start_mono = next_tick = time.monotonic()
    sent = late_count = dup_count = 0

    try:
        while not stopper.is_set():
            if max_events is not None and sent >= max_events:
                break
            if duration_seconds is not None and (time.monotonic() - start_mono) >= duration_seconds:
                break
            rec = generator.next_event(datetime.now(timezone.utc))
            args = build_kafka_record_args(cfg.kafka_topic, rec.event)
            sender.send(args["topic"], key=args["key"], value=args["value"], headers=args["headers"])
            sent += 1
            late_count += int(rec.is_late)
            dup_count += int(rec.is_duplicate)
            next_tick += interval
            remaining = next_tick - time.monotonic()
            if remaining > 0:
                if sleep_fn is not None:
                    sleep_fn(remaining)
                elif stopper.wait(remaining):
                    break
        sender.flush(timeout=10.0)
    finally:
        sender.close(timeout=5.0)

    return {
        "sent_events": sent,
        "late_events": late_count,
        "duplicate_events": dup_count,
        "elapsed_seconds": round(max(0.001, time.monotonic() - start_mono), 3),
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="minicrm-event-producer", description="MiniCRM synthetic event producer.")
    sub = p.add_subparsers(dest="command", required=True)

    b = sub.add_parser("batch", help="Generate historical JSONL datasets.")
    b.add_argument("--seed", type=int, default=None)
    b.add_argument("--tenants", type=int, default=None)
    b.add_argument("--events", type=int, default=None)
    b.add_argument("--days", type=int, default=None)
    b.add_argument("--late-rate", type=float, default=None)
    b.add_argument("--duplicate-rate", type=float, default=None)
    b.add_argument("--output-dir", type=Path, default=None)
    b.add_argument("--reference-time", type=str, default=None)

    s = sub.add_parser("stream", help="Publish simulated SaaS events continuously to Kafka.")
    s.add_argument("--brokers", type=str, default=None)
    s.add_argument("--topic", type=str, default=None)
    s.add_argument("--rate", type=float, default=None)
    s.add_argument("--seed", type=int, default=None)
    s.add_argument("--tenants", type=int, default=None)
    s.add_argument("--late-rate", type=float, default=None)
    s.add_argument("--duplicate-rate", type=float, default=None)
    s.add_argument("--max-events", type=int, default=None)
    s.add_argument("--duration", type=float, default=None)
    return p


def main(argv: Optional[List[str]] = None) -> int:
    args = build_parser().parse_args(argv)
    cfg = load_config()
    logging.basicConfig(level=getattr(logging, cfg.log_level, logging.INFO), format="%(asctime)s %(levelname)s %(message)s")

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
            reference_time=parse_utc_timestamp(args.reference_time) if args.reference_time else cfg.reference_time,
        )
        validate_config_values(cfg)
        print(json.dumps(write_batch_dataset(cfg), indent=2))
        return 0

    brokers = tuple(b.strip() for b in args.brokers.split(",") if b.strip()) if args.brokers else cfg.kafka_brokers
    cfg = replace(
        cfg,
        kafka_brokers=brokers,
        kafka_topic=args.topic.strip() if args.topic else cfg.kafka_topic,
        rate_eps=args.rate if args.rate is not None else cfg.rate_eps,
        seed=args.seed if args.seed is not None else cfg.seed,
        tenant_count=args.tenants if args.tenants is not None else cfg.tenant_count,
        late_rate=args.late_rate if args.late_rate is not None else cfg.late_rate,
        duplicate_rate=args.duplicate_rate if args.duplicate_rate is not None else cfg.duplicate_rate,
    )
    validate_config_values(cfg)
    stop_event = threading.Event()
    signal.signal(signal.SIGINT, lambda *_: stop_event.set())
    signal.signal(signal.SIGTERM, lambda *_: stop_event.set())
    summary = stream_events(cfg, KafkaProducerAdapter(cfg.kafka_brokers), stop_event=stop_event, max_events=args.max_events, duration_seconds=args.duration)
    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
