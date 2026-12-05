from __future__ import annotations

from datetime import datetime, timezone
import json
from pathlib import Path
import uuid

from producer.batch import write_batch_dataset
from producer.config import ProducerConfig, load_config
from producer.generator import SaaSEventGenerator, generate_tenants

EXPECTED_EVENT_KEYS = {
    "event_id",
    "tenant_id",
    "user_id",
    "role_id",
    "resource_id",
    "resource_type",
    "action",
    "status",
    "error_code",
    "duration_ms",
    "event_time",
}


def test_default_config_values() -> None:
    cfg = load_config()
    assert cfg.kafka_topic == "saas_events"
    assert cfg.tenant_count == 200
    assert cfg.batch_events == 50000
    assert cfg.rate_eps == 20.0
    assert cfg.late_rate == 0.05
    assert cfg.duplicate_rate == 0.02


def test_generate_200_tenants_and_contract_compliance() -> None:
    tenants = generate_tenants(seed=42, count=200)
    assert len(tenants) == 200
    sectors = {t.sector for t in tenants}
    plans = {t.plan for t in tenants}
    assert len(sectors) >= 4
    assert {"FREE", "STARTER", "GROWTH", "ENTERPRISE"}.issubset(plans)

    gen = SaaSEventGenerator(tenants, seed=42, late_rate=0.05, duplicate_rate=0.02)
    ref = datetime(2026, 12, 1, 12, 0, 0, tzinfo=timezone.utc)
    for _ in range(100):
        rec = gen.next_event(ref)
        payload = rec.event.to_dict()
        assert set(payload.keys()) == EXPECTED_EVENT_KEYS
        assert uuid.UUID(payload["event_id"]).version == 4
        assert uuid.UUID(payload["tenant_id"]).version == 4
        assert payload["status"] in {"SUCCESS", "FAILURE", "DENIED"}
        assert payload["duration_ms"] >= 1
        assert payload["event_time"].endswith("Z")
        if payload["status"] == "DENIED":
            assert payload["error_code"] == "FORBIDDEN"


def test_reproducible_batch_dataset_with_50000_events_and_anomalies(tmp_path: Path) -> None:
    cfg_a = ProducerConfig(
        kafka_brokers=("localhost:9094",),
        kafka_topic="saas_events",
        seed=42,
        tenant_count=200,
        batch_events=50000,
        batch_days=30,
        rate_eps=20.0,
        late_rate=0.05,
        duplicate_rate=0.02,
        output_dir=tmp_path / "run_a",
        reference_time=datetime(2026, 12, 1, 0, 0, 0, tzinfo=timezone.utc),
        log_level="INFO",
    )
    cfg_b = ProducerConfig(
        kafka_brokers=cfg_a.kafka_brokers,
        kafka_topic=cfg_a.kafka_topic,
        seed=cfg_a.seed,
        tenant_count=cfg_a.tenant_count,
        batch_events=cfg_a.batch_events,
        batch_days=cfg_a.batch_days,
        rate_eps=cfg_a.rate_eps,
        late_rate=cfg_a.late_rate,
        duplicate_rate=cfg_a.duplicate_rate,
        output_dir=tmp_path / "run_b",
        reference_time=cfg_a.reference_time,
        log_level=cfg_a.log_level,
    )

    sum_a = write_batch_dataset(cfg_a)
    sum_b = write_batch_dataset(cfg_b)

    assert sum_a.tenant_count == 200
    assert sum_a.event_count == 50000
    # Statistical bounds around 5% late (~2500) and 2% duplicate (~1000).
    assert 2000 <= sum_a.late_events <= 3000
    assert 700 <= sum_a.duplicate_events <= 1300

    # Byte-for-byte reproducibility across identical seed runs.
    assert sum_a.tenants_file.read_bytes() == sum_b.tenants_file.read_bytes()
    assert sum_a.events_file.read_bytes() == sum_b.events_file.read_bytes()

    lines = sum_a.events_file.read_text(encoding="utf-8").splitlines()
    assert len(lines) == 50000
    first = json.loads(lines[0])
    assert set(first.keys()) == EXPECTED_EVENT_KEYS
