from __future__ import annotations

from datetime import datetime, timedelta, timezone
import os
from pathlib import Path
import sys
import unittest
import uuid

REPO_ROOT = str(Path(__file__).resolve().parents[3])
if REPO_ROOT not in sys.path:
    sys.path.insert(0, REPO_ROOT)

from bigdata.streaming.schema import (  # noqa: E402
    ACTIVITY_EVENT_FIELDS,
    UUID_REGEX,
    VALID_SOURCES,
    VALID_STATUSES,
    get_bronze_read_schema,
)

try:
    from pyspark.sql import functions as F
    from bigdata.streaming.bronze_to_silver import (
        build_quarantine_dataframe,
        build_silver_dataframe,
        normalize_bronze_events,
        start_bronze_to_silver_queries,
        summarize_silver_and_quarantine_metrics,
        validate_and_classify_events,
    )
    from bigdata.streaming.pipeline import create_streaming_spark_session

    HAS_PYSPARK = True
except ImportError:
    HAS_PYSPARK = False


def _make_bronze_row(
    *,
    event_id: str | None,
    tenant_id: str | None,
    user_id: str | None = None,
    role_id: str | None = "admin",
    resource_id: str | None = None,
    resource_type: str | None = "Deal",
    action: str | None = "Deal.Create",
    status: str | None = "success",
    error_code: str | None = None,
    duration_ms: int | None = 42,
    event_time: str | None = "2026-12-07T18:00:00Z",
    is_valid_payload: bool = True,
    event_source: str | None = "REAL",
    kafka_offset: int = 1,
    raw_value: str = '{"ok":true}',
    ts: datetime | None = None,
) -> tuple:
    broker_ts = ts or datetime(2026, 12, 7, 18, 0, 0, tzinfo=timezone.utc)
    return (
        event_id,
        tenant_id,
        user_id,
        role_id,
        resource_id,
        resource_type,
        action,
        status,
        error_code,
        duration_ms,
        event_time,
        is_valid_payload,
        "saas_events",
        0,
        kafka_offset,
        broker_ts,
        tenant_id or "global",
        raw_value,
        broker_ts,
        broker_ts,
        event_source,
        broker_ts.strftime("%Y-%m-%d"),
    )


class BronzeSchemaUnitTests(unittest.TestCase):
    def test_bronze_read_schema_and_validation_constants(self) -> None:
        self.assertEqual(VALID_STATUSES, ("SUCCESS", "FAILURE", "DENIED"))
        self.assertEqual(VALID_SOURCES, ("REAL", "SIMULATED"))
        self.assertIn("[0-9a-fA-F]{8}", UUID_REGEX)
        if HAS_PYSPARK:
            schema = get_bronze_read_schema()
            names = [f.name for f in schema.fields]
            for field in ACTIVITY_EVENT_FIELDS:
                self.assertIn(field, names)
            for meta in ("is_valid_payload", "raw_value", "event_source", "ingest_date"):
                self.assertIn(meta, names)


@unittest.skipUnless(HAS_PYSPARK, "PySpark runtime not available on this interpreter")
class BronzeToSilverIntegrationTests(unittest.TestCase):
    spark = None

    @classmethod
    def setUpClass(cls) -> None:
        cls.spark = create_streaming_spark_session("local[2]", "CRM17-Bronze-Silver-Tests")
        cls.spark.sparkContext.setLogLevel("WARN")

    @classmethod
    def tearDownClass(cls) -> None:
        if cls.spark is not None:
            cls.spark.stop()

    def test_normalization_quarantine_reasons_and_provenance_isolation(self) -> None:
        spark = self.spark
        assert spark is not None
        schema = get_bronze_read_schema()

        shared_eid = str(uuid.uuid4()).upper()
        tenant_a = str(uuid.uuid4()).upper()
        user_a = str(uuid.uuid4()).upper()
        dup_sim_eid = str(uuid.uuid4())

        rows = [
            # 1. Valid REAL event (with uppercase & padding to test cleaning/normalization)
            _make_bronze_row(
                event_id=f"  {shared_eid} ",
                tenant_id=f" {tenant_a} ",
                user_id=f" {user_a} ",
                role_id=" admin ",
                resource_type=" Company ",
                action=" Company.Update ",
                status=" success ",
                duration_ms=25,
                event_source=" real ",
                kafka_offset=1,
            ),
            # 2. Valid SIMULATED event sharing the exact same event_id (must stay isolated in Silver)
            _make_bronze_row(
                event_id=shared_eid.lower(),
                tenant_id=tenant_a.lower(),
                user_id=user_a.lower(),
                status="SUCCESS",
                duration_ms=30,
                event_source="SIMULATED",
                kafka_offset=2,
            ),
            # 3 & 4. Same source + same event_id duplicate within SIMULATED -> deduplicated to 1 row
            _make_bronze_row(
                event_id=dup_sim_eid,
                tenant_id=tenant_a.lower(),
                event_source="SIMULATED",
                kafka_offset=3,
            ),
            _make_bronze_row(
                event_id=dup_sim_eid,
                tenant_id=tenant_a.lower(),
                event_source="SIMULATED",
                kafka_offset=4,
            ),
            # 5. Valid un-tenanted global REAL event (tenant_id=None -> normalized to 'global')
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=None,
                event_source="REAL",
                kafka_offset=5,
            ),
            # 6..13 Invalid records covering every quarantine category
            _make_bronze_row(
                event_id=None,
                tenant_id=None,
                event_time=None,
                is_valid_payload=False,
                event_source="REAL",
                kafka_offset=6,
                raw_value="{corrupt-json",
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                event_source="UNKNOWN",
                kafka_offset=7,
            ),
            _make_bronze_row(
                event_id="not-a-uuid",
                tenant_id=tenant_a,
                event_source="REAL",
                kafka_offset=8,
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id="bad-tenant",
                event_source="REAL",
                kafka_offset=9,
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                user_id="bad-user",
                event_source="REAL",
                kafka_offset=10,
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                status="PENDING",
                event_source="SIMULATED",
                kafka_offset=11,
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                duration_ms=-10,
                event_source="SIMULATED",
                kafka_offset=12,
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_a,
                event_time="invalid-date-format",
                event_source="REAL",
                kafka_offset=13,
            ),
        ]

        raw_df = spark.createDataFrame(rows, schema=schema)
        classified_df = validate_and_classify_events(normalize_bronze_events(raw_df))
        silver_rows = build_silver_dataframe(classified_df).collect()
        quarantine_rows = build_quarantine_dataframe(classified_df).collect()

        self.assertEqual(len(silver_rows), 4)
        silver_pairs = {(r["source"], r["event_id"]): r.asDict(recursive=True) for r in silver_rows}
        self.assertIn(("REAL", shared_eid.lower()), silver_pairs)
        self.assertIn(("SIMULATED", shared_eid.lower()), silver_pairs)
        self.assertIn(("SIMULATED", dup_sim_eid), silver_pairs)

        real_rec = silver_pairs[("REAL", shared_eid.lower())]
        self.assertEqual(real_rec["tenant_id"], tenant_a.lower())
        self.assertEqual(real_rec["user_id"], user_a.lower())
        self.assertEqual(real_rec["role_id"], "ADMIN")
        self.assertEqual(real_rec["resource_type"], "company")
        self.assertEqual(real_rec["action"], "company.update")
        self.assertEqual(real_rec["status"], "SUCCESS")

        global_recs = [r for r in silver_rows if r["tenant_id"] == "global"]
        self.assertEqual(len(global_recs), 1)
        self.assertEqual(global_recs[0]["source"], "REAL")

        reasons_by_offset = {r["kafka_offset"]: r["rejection_reason"] for r in quarantine_rows}
        self.assertEqual(
            reasons_by_offset,
            {
                6: "corrupt_payload",
                7: "invalid_source_provenance",
                8: "invalid_event_id",
                9: "invalid_tenant_id",
                10: "invalid_user_id",
                11: "invalid_status",
                12: "invalid_duration_ms",
                13: "invalid_event_time",
            },
        )
        corrupt_row = [r for r in quarantine_rows if r["kafka_offset"] == 6][0]
        self.assertEqual(corrupt_row["raw_value"], "{corrupt-json")

    def test_live_minio_bronze_to_silver_dedup_partitioning_and_checkpoint_recovery(self) -> None:
        if os.getenv("RUN_LIVE_STREAM_TEST") != "1":
            self.skipTest("RUN_LIVE_STREAM_TEST!=1; skipping live MinIO Bronze-to-Silver test")

        spark = self.spark
        assert spark is not None
        schema = get_bronze_read_schema()

        run_id = uuid.uuid4().hex[:12]
        base = f"s3a://minicrm-datalake/test-crm17/{run_id}"
        bronze_path = f"{base}/bronze"
        silver_path = f"{base}/silver"
        silver_ckpt = f"{base}/checkpoints/silver"
        quarantine_path = f"{base}/quarantine"
        quarantine_ckpt = f"{base}/checkpoints/quarantine"

        now = datetime(2026, 12, 7, 18, 30, 0, tzinfo=timezone.utc)
        now_iso = now.isoformat().replace("+00:00", "Z")
        late_iso = (now - timedelta(minutes=25)).isoformat().replace("+00:00", "Z")

        tenant_real = str(uuid.uuid4())
        tenant_sim = str(uuid.uuid4())
        ev_shared = str(uuid.uuid4())
        ev_sim_dup = str(uuid.uuid4())
        ev_global = str(uuid.uuid4())
        ev_new_sim = str(uuid.uuid4())
        ev_late = str(uuid.uuid4())

        # Batch 1: valid REAL & SIMULATED (same ev_shared), intra-batch duplicate, un-tenanted event, plus invalid events.
        batch1_rows = [
            _make_bronze_row(
                event_id=ev_shared,
                tenant_id=tenant_real,
                event_time=now_iso,
                event_source="REAL",
                kafka_offset=100,
                ts=now,
            ),
            _make_bronze_row(
                event_id=ev_shared,
                tenant_id=tenant_sim,
                event_time=now_iso,
                event_source="SIMULATED",
                kafka_offset=101,
                ts=now,
            ),
            _make_bronze_row(
                event_id=ev_sim_dup,
                tenant_id=tenant_sim,
                event_time=now_iso,
                event_source="SIMULATED",
                kafka_offset=102,
                ts=now,
            ),
            _make_bronze_row(
                event_id=ev_sim_dup,
                tenant_id=tenant_sim,
                event_time=now_iso,
                event_source="SIMULATED",
                kafka_offset=103,
                ts=now,
            ),
            _make_bronze_row(
                event_id=ev_global,
                tenant_id=None,
                event_time=now_iso,
                event_source="REAL",
                kafka_offset=104,
                ts=now,
            ),
            _make_bronze_row(
                event_id=None,
                tenant_id=None,
                event_time=None,
                is_valid_payload=False,
                event_source="SIMULATED",
                kafka_offset=105,
                raw_value="{broken-payload",
                ts=now,
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_real,
                duration_ms=-5,
                event_time=now_iso,
                event_source="REAL",
                kafka_offset=106,
                ts=now,
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_real,
                event_time=now_iso,
                event_source="UNKNOWN",
                kafka_offset=107,
                ts=now,
            ),
        ]
        spark.createDataFrame(batch1_rows, schema=schema).write.mode("append").partitionBy(
            "event_source", "ingest_date"
        ).json(bronze_path)

        sq1, qq1 = start_bronze_to_silver_queries(
            spark,
            bronze_input_path=bronze_path,
            silver_output_path=silver_path,
            silver_checkpoint_path=silver_ckpt,
            quarantine_output_path=quarantine_path,
            quarantine_checkpoint_path=quarantine_ckpt,
            watermark_delay="10 minutes",
            trigger_mode="available_now",
        )
        sq1.awaitTermination()
        qq1.awaitTermination()

        metrics1 = summarize_silver_and_quarantine_metrics(sq1, qq1)
        self.assertEqual(metrics1["quality_summary"]["total_evaluated_rows"], 8)
        self.assertEqual(metrics1["quality_summary"]["valid_rows_before_dedup"], 5)
        self.assertEqual(metrics1["quality_summary"]["silver_unique_rows"], 4)
        self.assertEqual(metrics1["quality_summary"]["duplicates_dropped"], 1)
        self.assertEqual(metrics1["quality_summary"]["quarantined_rows"], 3)

        silver_df1 = spark.read.parquet(silver_path)
        self.assertEqual(silver_df1.count(), 4)
        silver_keys1 = {(r["source"], r["event_id"], r["tenant_id"], str(r["event_date"])) for r in silver_df1.collect()}
        self.assertIn(("REAL", ev_shared, tenant_real, "2026-12-07"), silver_keys1)
        self.assertIn(("SIMULATED", ev_shared, tenant_sim, "2026-12-07"), silver_keys1)
        self.assertIn(("SIMULATED", ev_sim_dup, tenant_sim, "2026-12-07"), silver_keys1)
        self.assertIn(("REAL", ev_global, "global", "2026-12-07"), silver_keys1)

        quarantine_df1 = spark.read.parquet(quarantine_path)
        self.assertEqual(quarantine_df1.count(), 3)
        self.assertEqual(
            {r["rejection_reason"] for r in quarantine_df1.select("rejection_reason").collect()},
            {"corrupt_payload", "invalid_duration_ms", "invalid_source_provenance"},
        )

        # Verify physical Silver Hive partition folders in MinIO (source=.../tenant_id=.../event_date=...)
        jvm_path = spark._jvm.org.apache.hadoop.fs.Path(
            f"{silver_path}/source=REAL/tenant_id={tenant_real}/event_date=2026-12-07"
        )
        fs = jvm_path.getFileSystem(spark._jsc.hadoopConfiguration())
        self.assertTrue(fs.exists(jvm_path))

        # Batch 2: restart from SAME checkpoints with cross-batch dup, stale late event (>10m), 1 fresh valid, 1 invalid
        batch2_rows = [
            _make_bronze_row(
                event_id=ev_shared,
                tenant_id=tenant_real,
                event_time=now_iso,
                event_source="REAL",
                kafka_offset=200,
                ts=now,
            ),
            _make_bronze_row(
                event_id=ev_late,
                tenant_id=tenant_sim,
                event_time=late_iso,
                event_source="SIMULATED",
                kafka_offset=201,
                ts=now,
            ),
            _make_bronze_row(
                event_id=ev_new_sim,
                tenant_id=tenant_sim,
                event_time=now_iso,
                event_source="SIMULATED",
                kafka_offset=202,
                ts=now,
            ),
            _make_bronze_row(
                event_id=str(uuid.uuid4()),
                tenant_id=tenant_real,
                status="UNKNOWN_STATUS",
                event_time=now_iso,
                event_source="REAL",
                kafka_offset=203,
                ts=now,
            ),
        ]
        spark.createDataFrame(batch2_rows, schema=schema).write.mode("append").partitionBy(
            "event_source", "ingest_date"
        ).json(bronze_path)

        sq2, qq2 = start_bronze_to_silver_queries(
            spark,
            bronze_input_path=bronze_path,
            silver_output_path=silver_path,
            silver_checkpoint_path=silver_ckpt,
            quarantine_output_path=quarantine_path,
            quarantine_checkpoint_path=quarantine_ckpt,
            watermark_delay="10 minutes",
            trigger_mode="available_now",
        )
        sq2.awaitTermination()
        qq2.awaitTermination()

        metrics2 = summarize_silver_and_quarantine_metrics(sq2, qq2)
        # Checkpoint recovery: Batch 2 saw ONLY the 4 new Bronze rows (3 valid: 1 fresh, 1 dup, 1 late + 1 invalid)!
        self.assertEqual(metrics2["quality_summary"]["total_evaluated_rows"], 4)
        self.assertEqual(metrics2["quality_summary"]["valid_rows_before_dedup"], 3)
        self.assertEqual(metrics2["quality_summary"]["silver_unique_rows"], 1)
        self.assertEqual(metrics2["quality_summary"]["duplicates_dropped"], 1)
        self.assertEqual(metrics2["quality_summary"]["late_events_dropped"], 1)
        self.assertEqual(metrics2["quality_summary"]["quarantined_rows"], 1)

        silver_df2 = spark.read.parquet(silver_path)
        self.assertEqual(silver_df2.count(), 5)
        silver_eids2 = {r["event_id"] for r in silver_df2.select("event_id").collect()}
        self.assertIn(ev_new_sim, silver_eids2)
        self.assertNotIn(ev_late, silver_eids2)

        quarantine_df2 = spark.read.parquet(quarantine_path)
        self.assertEqual(quarantine_df2.count(), 4)


if __name__ == "__main__":
    unittest.main()
