from __future__ import annotations

from datetime import datetime, timezone
import json
import os
from pathlib import Path
import threading
import time

from kafka import KafkaConsumer, TopicPartition
import pytest

from producer.config import ProducerConfig, load_config
from producer.kafka_stream import KafkaProducerAdapter, stream_events


class FakeSender:
    def __init__(self) -> None:
        self.records: list[tuple[str, bytes, bytes, list[tuple[str, bytes]]]] = []
        self.flushed = False
        self.closed = False

    def send(
        self,
        topic: str,
        *,
        key: bytes,
        value: bytes,
        headers: list[tuple[str, bytes]],
    ) -> None:
        self.records.append((topic, key, value, headers))

    def flush(self, timeout: float | None = None) -> None:
        self.flushed = True

    def close(self, timeout: float | None = None) -> None:
        self.closed = True


def test_stream_events_partition_key_headers_and_graceful_stop(tmp_path: Path) -> None:
    cfg = ProducerConfig(
        kafka_brokers=("localhost:9094",),
        kafka_topic="saas_events",
        seed=42,
        tenant_count=20,
        batch_events=100,
        batch_days=1,
        rate_eps=100.0,
        late_rate=0.10,
        duplicate_rate=0.05,
        output_dir=tmp_path,
        reference_time=datetime(2026, 12, 1, 0, 0, 0, tzinfo=timezone.utc),
        log_level="INFO",
    )
    sender = FakeSender()
    stopper = threading.Event()
    summary = stream_events(
        cfg,
        sender,
        stop_event=stopper,
        max_events=25,
        sleep_fn=lambda _s: None,
    )

    assert summary.sent_events == 25
    assert len(sender.records) == 25
    assert sender.flushed and sender.closed

    for topic, key, raw_value, headers in sender.records:
        assert topic == "saas_events"
        payload = json.loads(raw_value.decode("utf-8"))
        assert key.decode("utf-8") == payload["tenant_id"]
        hdr_map = {k: v.decode("utf-8") for k, v in headers}
        assert hdr_map["source"] == "SIMULATED"
        assert hdr_map["event_id"] == payload["event_id"]


def test_live_kafka_stream_publishing(tmp_path: Path) -> None:
    if os.getenv("KAFKA_BROKERS") is None:
        pytest.skip("KAFKA_BROKERS not set; skipping live Kafka producer test")

    base = load_config()
    cfg = ProducerConfig(
        kafka_brokers=base.kafka_brokers,
        kafka_topic=base.kafka_topic,
        seed=99,
        tenant_count=200,
        batch_events=100,
        batch_days=1,
        rate_eps=40.0,
        late_rate=0.05,
        duplicate_rate=0.02,
        output_dir=tmp_path,
        reference_time=datetime(2026, 12, 1, 0, 0, 0, tzinfo=timezone.utc),
        log_level="INFO",
    )

    consumer = KafkaConsumer(
        bootstrap_servers=list(cfg.kafka_brokers),
        consumer_timeout_ms=5000,
    )
    partitions = consumer.partitions_for_topic(cfg.kafka_topic)
    assert partitions, f"expected partitions for {cfg.kafka_topic}"
    tps = [TopicPartition(cfg.kafka_topic, p) for p in sorted(partitions)]
    consumer.assign(tps)
    start_offsets = consumer.end_offsets(tps)

    marker_events = 15
    adapter = KafkaProducerAdapter(cfg.kafka_brokers, client_id="minicrm-sim-test")
    summary = stream_events(cfg, adapter, max_events=marker_events)
    assert summary.sent_events == marker_events

    for tp, off in start_offsets.items():
        consumer.seek(tp, off)

    received_simulated = []
    deadline = time.monotonic() + 8.0
    while len(received_simulated) < marker_events and time.monotonic() < deadline:
        polled = consumer.poll(timeout_ms=500)
        for msgs in polled.values():
            for msg in msgs:
                hdrs = {k: v.decode("utf-8") for k, v in (msg.headers or [])}
                if hdrs.get("source") == "SIMULATED":
                    payload = json.loads(msg.value.decode("utf-8"))
                    assert msg.key.decode("utf-8") == payload["tenant_id"]
                    assert hdrs.get("event_id") == payload["event_id"]
                    received_simulated.append(payload)

    consumer.close()
    assert len(received_simulated) >= marker_events
