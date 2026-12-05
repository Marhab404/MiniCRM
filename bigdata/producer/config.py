from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
import os
from pathlib import Path


@dataclass(frozen=True)
class ProducerConfig:
    kafka_brokers: tuple[str, ...]
    kafka_topic: str
    seed: int
    tenant_count: int
    batch_events: int
    batch_days: int
    rate_eps: float
    late_rate: float
    duplicate_rate: float
    output_dir: Path
    reference_time: datetime
    log_level: str


def parse_utc_timestamp(raw: str) -> datetime:
    cleaned = raw.strip()
    if cleaned.endswith("Z"):
        cleaned = cleaned[:-1] + "+00:00"
    dt = datetime.fromisoformat(cleaned)
    if dt.tzinfo is None:
        return dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc)


def load_config() -> ProducerConfig:
    raw_brokers = os.getenv("KAFKA_BROKERS", "localhost:9094")
    brokers = tuple(b.strip() for b in raw_brokers.split(",") if b.strip())
    if not brokers:
        raise ValueError("KAFKA_BROKERS must contain at least one broker")

    topic = os.getenv("KAFKA_TOPIC", "saas_events").strip()
    if not topic:
        raise ValueError("KAFKA_TOPIC must not be empty")

    seed = int(os.getenv("PRODUCER_SEED", "42"))
    tenant_count = int(os.getenv("PRODUCER_TENANTS", "200"))
    batch_events = int(os.getenv("PRODUCER_BATCH_EVENTS", "50000"))
    batch_days = int(os.getenv("PRODUCER_BATCH_DAYS", "30"))
    rate_eps = float(os.getenv("PRODUCER_RATE_EPS", "20"))
    late_rate = float(os.getenv("PRODUCER_LATE_RATE", "0.05"))
    duplicate_rate = float(os.getenv("PRODUCER_DUPLICATE_RATE", "0.02"))
    output_dir = Path(os.getenv("PRODUCER_OUTPUT_DIR", "bigdata/datasets").strip())
    reference_time = parse_utc_timestamp(
        os.getenv("PRODUCER_REFERENCE_TIME", "2026-12-01T00:00:00Z")
    )
    log_level = os.getenv("LOG_LEVEL", "INFO").strip().upper() or "INFO"

    validate_config_values(
        tenant_count=tenant_count,
        batch_events=batch_events,
        batch_days=batch_days,
        rate_eps=rate_eps,
        late_rate=late_rate,
        duplicate_rate=duplicate_rate,
    )

    return ProducerConfig(
        kafka_brokers=brokers,
        kafka_topic=topic,
        seed=seed,
        tenant_count=tenant_count,
        batch_events=batch_events,
        batch_days=batch_days,
        rate_eps=rate_eps,
        late_rate=late_rate,
        duplicate_rate=duplicate_rate,
        output_dir=output_dir,
        reference_time=reference_time,
        log_level=log_level,
    )


def validate_config_values(
    *,
    tenant_count: int,
    batch_events: int,
    batch_days: int,
    rate_eps: float,
    late_rate: float,
    duplicate_rate: float,
) -> None:
    if tenant_count < 1:
        raise ValueError("PRODUCER_TENANTS must be >= 1")
    if batch_events < 1:
        raise ValueError("PRODUCER_BATCH_EVENTS must be >= 1")
    if batch_days < 1:
        raise ValueError("PRODUCER_BATCH_DAYS must be >= 1")
    if rate_eps <= 0:
        raise ValueError("PRODUCER_RATE_EPS must be > 0")
    if not (0.0 <= late_rate <= 0.5):
        raise ValueError("PRODUCER_LATE_RATE must be between 0.0 and 0.5")
    if not (0.0 <= duplicate_rate <= 0.5):
        raise ValueError("PRODUCER_DUPLICATE_RATE must be between 0.0 and 0.5")
