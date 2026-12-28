from __future__ import annotations

from datetime import datetime, timezone
import json
from pathlib import Path
import tempfile
import unittest

from bigdata.part0_producer import (
    ProducerConfig,
    SaaSEventGenerator,
    build_kafka_record_args,
    generate_historical_stream,
    generate_tenants,
    stream_events,
    write_batch_dataset,
)


class _RecordingSender:
    def __init__(self) -> None:
        self.records: list[dict] = []
        self.flushed = False
        self.closed = False

    def send(self, topic: str, *, key: bytes, value: bytes, headers: list) -> None:
        self.records.append({"topic": topic, "key": key, "value": value, "headers": headers})

    def flush(self, timeout=None) -> None:
        self.flushed = True

    def close(self, timeout=None) -> None:
        self.closed = True


class ProducerTests(unittest.TestCase):
    def test_deterministic_generation_and_rates(self) -> None:
        t1 = generate_tenants(42, 20)
        t2 = generate_tenants(42, 20)
        self.assertEqual([t.tenant_id for t in t1], [t.tenant_id for t in t2])
        ref = datetime(2026, 12, 1, 0, 0, 0, tzinfo=timezone.utc)
        r1 = list(generate_historical_stream(SaaSEventGenerator(t1, seed=42), event_count=300, reference_time=ref, days=7, seed=42))
        r2 = list(generate_historical_stream(SaaSEventGenerator(t2, seed=42), event_count=300, reference_time=ref, days=7, seed=42))
        self.assertEqual([x.event.event_id for x in r1], [x.event.event_id for x in r2])
        self.assertGreater(sum(1 for x in r1 if x.is_late), 0)
        self.assertGreater(sum(1 for x in r1 if x.is_duplicate), 0)

    def test_write_batch_dataset_and_kafka_headers(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            cfg = ProducerConfig(output_dir=Path(tmp), tenant_count=10, batch_events=50, batch_days=2)
            manifest = write_batch_dataset(cfg)
            self.assertEqual(manifest["event_count"], 50)
            lines = (Path(tmp) / "historical_events.jsonl").read_text(encoding="utf-8").splitlines()
            self.assertEqual(len(lines), 50)
            sample = json.loads(lines[0])
            self.assertEqual(len(sample), 11)

            sender = _RecordingSender()
            summary = stream_events(cfg, sender, max_events=5, sleep_fn=lambda _d: None)
            self.assertEqual(summary["sent_events"], 5)
            self.assertTrue(sender.flushed and sender.closed)
            headers = dict(sender.records[0]["headers"])
            self.assertEqual(headers["source"], b"SIMULATED")
            self.assertEqual(build_kafka_record_args("saas_events", generate_historical_stream(SaaSEventGenerator(generate_tenants(42, 2)), event_count=1, reference_time=datetime.now(timezone.utc)).__next__().event)["topic"], "saas_events")


if __name__ == "__main__":
    unittest.main()
