from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
import logging
import threading
import time
from typing import Any, Optional, Protocol

from kafka import KafkaProducer

from .config import ProducerConfig
from .generator import SaaSEventGenerator, generate_tenants
from .models import ActivityEvent

logger = logging.getLogger("minicrm.producer")


class RecordSender(Protocol):
    def send(
        self,
        topic: str,
        *,
        key: bytes,
        value: bytes,
        headers: list[tuple[str, bytes]],
    ) -> Any: ...

    def flush(self, timeout: Optional[float] = None) -> None: ...

    def close(self, timeout: Optional[float] = None) -> None: ...


class KafkaProducerAdapter:
    """Thin wrapper around kafka-python-ng KafkaProducer for clean lifecycle and testability."""

    def __init__(self, brokers: tuple[str, ...], client_id: str = "minicrm-synthetic-producer") -> None:
        self._producer = KafkaProducer(
            bootstrap_servers=list(brokers),
            client_id=client_id,
            acks="all",
            retries=3,
        )

    def send(
        self,
        topic: str,
        *,
        key: bytes,
        value: bytes,
        headers: list[tuple[str, bytes]],
    ) -> Any:
        return self._producer.send(topic, key=key, value=value, headers=headers)

    def flush(self, timeout: Optional[float] = None) -> None:
        self._producer.flush(timeout=timeout)

    def close(self, timeout: Optional[float] = None) -> None:
        self._producer.close(timeout=timeout)


@dataclass(frozen=True)
class StreamSummary:
    sent_events: int
    late_events: int
    duplicate_events: int
    elapsed_seconds: float


def build_kafka_record_args(topic: str, event: ActivityEvent) -> dict[str, Any]:
    """Build Kafka send arguments using tenant_id partition key and source=SIMULATED header."""
    partition_key = event.tenant_id if event.tenant_id else "global"
    return {
        "topic": topic,
        "key": partition_key.encode("utf-8"),
        "value": event.to_json_bytes(),
        "headers": [
            ("source", b"SIMULATED"),
            ("event_id", event.event_id.encode("utf-8")),
        ],
    }


def stream_events(
    cfg: ProducerConfig,
    sender: RecordSender,
    *,
    stop_event: Optional[threading.Event] = None,
    max_events: Optional[int] = None,
    duration_seconds: Optional[float] = None,
    sleep_fn: Optional[Any] = None,
) -> StreamSummary:
    """Continuously emit synthetic SaaS events at cfg.rate_eps until stopped or bounded."""
    stopper = stop_event or threading.Event()
    tenants = generate_tenants(cfg.seed, cfg.tenant_count)
    generator = SaaSEventGenerator(
        tenants,
        seed=cfg.seed + int(time.time()) if max_events is None and duration_seconds is None else cfg.seed,
        late_rate=cfg.late_rate,
        duplicate_rate=cfg.duplicate_rate,
    )

    interval = 1.0 / cfg.rate_eps
    start_mono = time.monotonic()
    next_tick = start_mono
    sent = 0
    late_count = 0
    dup_count = 0

    logger.info(
        "starting continuous synthetic Kafka stream",
        extra={
            "topic": cfg.kafka_topic,
            "rate_eps": cfg.rate_eps,
            "tenants": len(tenants),
            "late_rate": cfg.late_rate,
            "duplicate_rate": cfg.duplicate_rate,
        },
    )

    try:
        while not stopper.is_set():
            if max_events is not None and sent >= max_events:
                break
            now_mono = time.monotonic()
            if duration_seconds is not None and (now_mono - start_mono) >= duration_seconds:
                break

            emit_time = datetime.now(timezone.utc)
            rec = generator.next_event(emit_time)
            args = build_kafka_record_args(cfg.kafka_topic, rec.event)
            sender.send(
                args["topic"],
                key=args["key"],
                value=args["value"],
                headers=args["headers"],
            )

            sent += 1
            if rec.is_late:
                late_count += 1
            if rec.is_duplicate:
                dup_count += 1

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

    elapsed = max(0.001, time.monotonic() - start_mono)
    logger.info(
        "synthetic Kafka stream stopped (sent=%d late=%d duplicates=%d elapsed=%.2fs)",
        sent,
        late_count,
        dup_count,
        elapsed,
    )
    return StreamSummary(
        sent_events=sent,
        late_events=late_count,
        duplicate_events=dup_count,
        elapsed_seconds=elapsed,
    )
