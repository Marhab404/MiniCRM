from __future__ import annotations

from datetime import date, datetime, timezone
import json
import os
from pathlib import Path
import sys
import unittest
import uuid

REPO_ROOT = str(Path(__file__).resolve().parents[3])
if REPO_ROOT not in sys.path:
    sys.path.insert(0, REPO_ROOT)

from bigdata.streaming.schema import get_silver_read_schema  # noqa: E402

try:
    from pyspark.sql import functions as F
    from bigdata.streaming.gold_aggregations import (
        GOLD_WINDOW_TYPES,
        build_windowed_kpi_dataframe,
        create_gold_spark_session,
        describe_delta_history,
        detect_gold_connector_packages,
        start_gold_streaming_queries,
        summarize_gold_metrics,
    )
    from bigdata.streaming.recovery_experiment import run_recovery_experiment

    HAS_PYSPARK = True
except ImportError:
    HAS_PYSPARK = False


def _make_silver_row(
    *,
    event_id: str,
    tenant_id: str,
    source: str = "REAL",
    user_id: str = "11111111-1111-4111-8111-111111111111",
    status: str = "SUCCESS",
    duration_ms: int = 100,
    event_ts: datetime | None = None,
    kafka_offset: int = 1,
) -> tuple:
    ts = event_ts or datetime(2026, 12, 7, 18, 1, 0, tzinfo=timezone.utc)
    return (
        event_id,
        user_id,
        "ADMIN",
        None,
        "deal",
        "deal.create",
        status,
        None if status == "SUCCESS" else "ERR_DENIED",
        duration_ms,
        ts.isoformat().replace("+00:00", "Z"),
        ts,
        "saas_events",
        0,
        kafka_offset,
        ts,
        tenant_id,
        ts,
        ts,
        source,
        tenant_id,
        date(ts.year, ts.month, ts.day),
    )


class GoldSchemaAndPackageUnitTests(unittest.TestCase):
    def test_silver_schema_and_window_constants(self) -> None:
        if HAS_PYSPARK:
            schema = get_silver_read_schema()
            names = [f.name for f in schema.fields]
            for expected in ("event_id", "user_id", "status", "duration_ms", "event_timestamp", "source", "tenant_id", "event_date"):
                self.assertIn(expected, names)
            self.assertEqual(GOLD_WINDOW_TYPES, ("tumbling_10m", "sliding_10m_5m", "session_5m"))
            pkgs = detect_gold_connector_packages()
            self.assertIn("delta-spark", pkgs)
            self.assertIn("hadoop-aws", pkgs)


@unittest.skipUnless(HAS_PYSPARK, "PySpark runtime not available on this interpreter")
class GoldDeltaIntegrationTests(unittest.TestCase):
    spark = None

    @classmethod
    def setUpClass(cls) -> None:
        cls.spark = create_gold_spark_session("local[2]", "CRM18-Gold-Delta-Tests")
        cls.spark.sparkContext.setLogLevel("WARN")

    @classmethod
    def tearDownClass(cls) -> None:
        if cls.spark is not None:
            cls.spark.stop()

    def test_windowed_kpis_tumbling_sliding_session_and_isolation(self) -> None:
        spark = self.spark
        assert spark is not None
        schema = get_silver_read_schema()

        tenant_a = str(uuid.uuid4())
        tenant_b = str(uuid.uuid4())
        user1 = str(uuid.uuid4())
        user2 = str(uuid.uuid4())

        rows = [
            # Tenant A (REAL): 3 events in [18:00, 18:10) -> 1 SUCCESS (100ms), 1 FAILURE (300ms), 1 DENIED (200ms)
            _make_silver_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                source="REAL",
                user_id=user1,
                status="SUCCESS",
                duration_ms=100,
                event_ts=datetime(2026, 12, 7, 18, 1, 0, tzinfo=timezone.utc),
                kafka_offset=1,
            ),
            _make_silver_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                source="REAL",
                user_id=user1,
                status="FAILURE",
                duration_ms=300,
                event_ts=datetime(2026, 12, 7, 18, 2, 0, tzinfo=timezone.utc),
                kafka_offset=2,
            ),
            _make_silver_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                source="REAL",
                user_id=user2,
                status="DENIED",
                duration_ms=200,
                event_ts=datetime(2026, 12, 7, 18, 4, 0, tzinfo=timezone.utc),
                kafka_offset=3,
            ),
            # Tenant A (SIMULATED): strictly isolated from REAL
            _make_silver_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                source="SIMULATED",
                user_id=user1,
                status="SUCCESS",
                duration_ms=50,
                event_ts=datetime(2026, 12, 7, 18, 1, 30, tzinfo=timezone.utc),
                kafka_offset=4,
            ),
            # Tenant B (REAL): 2 events separated by 6-min inactivity (>5m gap) -> 2 sessions
            _make_silver_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_b,
                source="REAL",
                user_id=user1,
                status="SUCCESS",
                duration_ms=80,
                event_ts=datetime(2026, 12, 7, 18, 1, 0, tzinfo=timezone.utc),
                kafka_offset=5,
            ),
            _make_silver_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_b,
                source="REAL",
                user_id=user2,
                status="SUCCESS",
                duration_ms=120,
                event_ts=datetime(2026, 12, 7, 18, 7, 0, tzinfo=timezone.utc),
                kafka_offset=6,
            ),
        ]

        silver_df = spark.createDataFrame(rows, schema=schema)

        tumbling_rows = build_windowed_kpi_dataframe(silver_df, window_type="tumbling_10m").collect()
        self.assertEqual(len(tumbling_rows), 3)
        by_key = {(r["source"], r["tenant_id"]): r.asDict(recursive=True) for r in tumbling_rows}

        real_a = by_key[("REAL", tenant_a)]
        self.assertEqual(real_a["event_count"], 3)
        self.assertEqual(real_a["success_count"], 1)
        self.assertEqual(real_a["failure_count"], 1)
        self.assertEqual(real_a["denied_count"], 1)
        self.assertAlmostEqual(real_a["success_rate_pct"], 33.33, places=2)
        self.assertAlmostEqual(real_a["error_rate_pct"], 66.67, places=2)
        self.assertAlmostEqual(real_a["avg_duration_ms"], 200.0, places=2)
        self.assertAlmostEqual(real_a["throughput_events_per_sec"], 0.005, places=4)
        self.assertEqual(real_a["active_users"], 2)

        sim_a = by_key[("SIMULATED", tenant_a)]
        self.assertEqual(sim_a["event_count"], 1)
        self.assertEqual(sim_a["success_rate_pct"], 100.0)

        sliding_rows = build_windowed_kpi_dataframe(silver_df, window_type="sliding_10m_5m").collect()
        # Each of the 3 distinct (source, tenant_id) groups intersects 2 overlapping 10m/5m windows
        self.assertGreaterEqual(len(sliding_rows), 5)

        session_rows = build_windowed_kpi_dataframe(silver_df, window_type="session_5m").collect()
        tenant_b_sessions = [r for r in session_rows if r["tenant_id"] == tenant_b]
        self.assertEqual(len(tenant_b_sessions), 2)
        self.assertEqual(sum(r["event_count"] for r in tenant_b_sessions), 2)

    def test_delta_acid_schema_enforcement_history_and_recovery(self) -> None:
        if os.getenv("RUN_LIVE_STREAM_TEST") != "1":
            self.skipTest("RUN_LIVE_STREAM_TEST!=1; skipping live MinIO+Kafka Delta Lake test")

        spark = self.spark
        assert spark is not None
        schema = get_silver_read_schema()
        brokers = os.getenv("KAFKA_BOOTSTRAP_SERVERS", "kafka:9092")
        topic = os.getenv("KAFKA_TOPIC", "saas_events")

        run_id = uuid.uuid4().hex[:12]
        base = f"s3a://minicrm-datalake/test-crm18/{run_id}"
        silver_path = f"{base}/silver"
        gold_configs = {
            "tumbling_10m": (f"{base}/gold/tumbling", f"{base}/ckpt/tumbling"),
            "sliding_10m_5m": (f"{base}/gold/sliding", f"{base}/ckpt/sliding"),
            "session_5m": (f"{base}/gold/session", f"{base}/ckpt/session"),
        }

        tenant_real = str(uuid.uuid4())
        tenant_sim = str(uuid.uuid4())
        user1 = str(uuid.uuid4())
        t1 = datetime(2026, 12, 7, 19, 1, 0, tzinfo=timezone.utc)
        t2 = datetime(2026, 12, 7, 19, 2, 0, tzinfo=timezone.utc)

        batch1 = [
            _make_silver_row(event_id=str(uuid.uuid4()), tenant_id=tenant_real, source="REAL", user_id=user1, duration_ms=100, event_ts=t1, kafka_offset=1),
            _make_silver_row(event_id=str(uuid.uuid4()), tenant_id=tenant_sim, source="SIMULATED", user_id=user1, duration_ms=200, event_ts=t1, kafka_offset=2),
        ]
        spark.createDataFrame(batch1, schema=schema).write.mode("append").partitionBy("source", "tenant_id", "event_date").parquet(silver_path)

        q1 = start_gold_streaming_queries(
            spark,
            silver_input_path=silver_path,
            gold_configs=gold_configs,
            trigger_mode="available_now",
        )
        for q in q1.values():
            q.awaitTermination()

        tumbling_path = gold_configs["tumbling_10m"][0]
        hist1 = describe_delta_history(spark, tumbling_path)
        self.assertGreaterEqual(len(hist1), 1)
        self.assertEqual(hist1[-1]["version"], 0)
        self.assertEqual(spark.read.format("delta").load(tumbling_path).count(), 2)

        # Schema enforcement check: writing an incompatible schema must fail cleanly.
        bad_df = spark.createDataFrame([("REAL", tenant_real, "not-a-timestamp", 999)], ["source", "tenant_id", "window_start", "unexpected_col"])
        with self.assertRaises(Exception):
            bad_df.write.format("delta").mode("append").save(tumbling_path)

        # Append a new Silver event inside the same 10-min window and resume from checkpoints.
        batch2 = [
            _make_silver_row(event_id=str(uuid.uuid4()), tenant_id=tenant_real, source="REAL", user_id=str(uuid.uuid4()), status="FAILURE", duration_ms=300, event_ts=t2, kafka_offset=3),
        ]
        spark.createDataFrame(batch2, schema=schema).write.mode("append").partitionBy("source", "tenant_id", "event_date").parquet(silver_path)

        q2 = start_gold_streaming_queries(
            spark,
            silver_input_path=silver_path,
            gold_configs=gold_configs,
            trigger_mode="available_now",
        )
        for q in q2.values():
            q.awaitTermination()

        metrics2 = summarize_gold_metrics(spark, q2, gold_configs)
        self.assertEqual(metrics2["tumbling_10m"]["latest_delta_version"], 1)
        self.assertIn("MERGE", metrics2["tumbling_10m"]["recent_history_ops"])

        # Version 0 time travel preserves Batch 1's REAL count=1 while latest reflects count=2
        v0_real = spark.read.format("delta").option("versionAsOf", 0).load(tumbling_path).filter(F.col("tenant_id") == tenant_real).collect()[0]
        v1_real = spark.read.format("delta").load(tumbling_path).filter(F.col("tenant_id") == tenant_real).collect()[0]
        self.assertEqual(v0_real["event_count"], 1)
        self.assertEqual(v1_real["event_count"], 2)
        self.assertEqual(v1_real["failure_count"], 1)
        self.assertEqual(v1_real["active_users"], 2)

        # Verify end-to-end Kafka -> Bronze -> Silver -> Gold recovery with simulated outage injection
        rec_base = f"s3a://minicrm-datalake/test-crm18/{run_id}/e2e_recovery"
        dup_eid = str(uuid.uuid4())
        tid = str(uuid.uuid4())

        def _publish_events(events_list) -> None:
            df = spark.createDataFrame(events_list, schema="key string, value string, source string")
            (
                df.select(
                    F.col("key").cast("binary").alias("key"),
                    F.col("value").cast("binary").alias("value"),
                    F.array(
                        F.struct(
                            F.lit("source").alias("key"),
                            F.col("source").cast("binary").alias("value"),
                        )
                    ).alias("headers"),
                )
                .write.format("kafka")
                .option("kafka.bootstrap.servers", brokers)
                .option("topic", topic)
                .save()
            )

        def _mk_evt(eid: str, ts_val: datetime, status: str = "SUCCESS") -> str:
            return json.dumps(
                {
                    "event_id": eid,
                    "tenant_id": tid,
                    "user_id": user1,
                    "role_id": "ADMIN",
                    "resource_id": None,
                    "resource_type": "deal",
                    "action": "deal.create",
                    "status": status,
                    "error_code": None if status == "SUCCESS" else "ERR",
                    "duration_ms": 50,
                    "event_time": ts_val.isoformat().replace("+00:00", "Z"),
                }
            )

        now_utc = datetime.now(timezone.utc)

        def _inject_baseline() -> None:
            _publish_events([(tid, _mk_evt(dup_eid, now_utc), "SIMULATED")])

        def _inject_during_outage() -> None:
            _publish_events(
                [
                    (tid, _mk_evt(dup_eid, now_utc), "SIMULATED"),  # duplicate during outage!
                    (tid, _mk_evt(str(uuid.uuid4()), now_utc, status="DENIED"), "SIMULATED"),
                ]
            )

        report = run_recovery_experiment(
            spark,
            brokers=brokers,
            topic=topic,
            experiment_base=rec_base,
            outage_seconds=0,
            baseline_warmup_seconds=0,
            baseline_callback=_inject_baseline,
            outage_callback=_inject_during_outage,
        )
        self.assertEqual(report["kafka_offset_recovery"]["phase1_bronze_input_rows"], 1)
        self.assertEqual(report["kafka_offset_recovery"]["phase3_bronze_catchup_rows"], 2)
        self.assertTrue(report["kafka_offset_recovery"]["exact_offset_continuity"])
        self.assertEqual(report["consistency"]["silver_total_rows"], 2)
        self.assertEqual(report["consistency"]["silver_duplicate_leak_count"], 0)
        self.assertTrue(report["consistency"]["tumbling_matches_silver"])
        self.assertTrue(report["consistency"]["sliding_is_double_tumbling"])
        self.assertTrue(report["consistency"]["session_matches_silver"])


if __name__ == "__main__":
    unittest.main()
