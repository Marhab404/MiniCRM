from __future__ import annotations

from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import sys
import time
import unittest
import uuid

REPO_ROOT = str(Path(__file__).resolve().parents[3])
if REPO_ROOT not in sys.path:
    sys.path.insert(0, REPO_ROOT)

from bigdata.streaming.schema import (  # noqa: E402
    ACTIVITY_EVENT_FIELDS,
    SOURCE_HEADER_EXPR,
    get_activity_event_schema,
)

try:
    from pyspark.sql import functions as F
    from pyspark.sql.types import BinaryType, StringType, StructField, StructType
    from bigdata.streaming.pipeline import (
        create_streaming_spark_session,
        start_streaming_queries,
        summarize_query_progress,
        transform_kafka_stream,
    )

    HAS_PYSPARK = True
except ImportError:
    HAS_PYSPARK = False


class SchemaUnitTests(unittest.TestCase):
    def test_activity_event_schema_fields_match_crm8(self) -> None:
        expected = [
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
        ]
        self.assertEqual(list(ACTIVITY_EVENT_FIELDS), expected)
        self.assertIn("source", SOURCE_HEADER_EXPR)
        if HAS_PYSPARK:
            schema = get_activity_event_schema()
            self.assertEqual([f.name for f in schema.fields], expected)


@unittest.skipUnless(HAS_PYSPARK, "PySpark runtime not available on this interpreter")
class StructuredStreamingIntegrationTests(unittest.TestCase):
    spark = None

    @classmethod
    def setUpClass(cls) -> None:
        cls.spark = create_streaming_spark_session("local[2]", "CRM16-Streaming-Tests")
        cls.spark.sparkContext.setLogLevel("WARN")

    @classmethod
    def tearDownClass(cls) -> None:
        if cls.spark is not None:
            cls.spark.stop()

    def test_transform_extracts_provenance_metadata_and_handles_corrupt_json(self) -> None:
        spark = self.spark
        assert spark is not None
        fake_schema = StructType(
            [
                StructField("key", BinaryType(), True),
                StructField("value", BinaryType(), True),
                StructField("topic", StringType(), True),
                StructField("partition", StringType(), True),
                StructField("offset", StringType(), True),
                StructField("timestamp", StringType(), True),
                StructField("headers", get_headers_array_type(), True),
            ]
        )
        now = datetime.now(timezone.utc)
        good_payload = json.dumps(
            {
                "event_id": str(uuid.uuid4()),
                "tenant_id": str(uuid.uuid4()),
                "user_id": str(uuid.uuid4()),
                "role_id": "ADMIN",
                "resource_id": None,
                "resource_type": "company",
                "action": "company.create",
                "status": "SUCCESS",
                "error_code": None,
                "duration_ms": 18,
                "event_time": now.isoformat().replace("+00:00", "Z"),
            }
        )
        rows = [
            (
                b"t-real",
                good_payload.encode("utf-8"),
                "saas_events",
                "0",
                "10",
                now.isoformat().replace("+00:00", "Z"),
                [("source", b"REAL")],
            ),
            (
                b"t-sim",
                good_payload.encode("utf-8"),
                "saas_events",
                "1",
                "11",
                now.isoformat().replace("+00:00", "Z"),
                [("source", b"SIMULATED")],
            ),
            (
                b"t-bad",
                b"{not-valid-json",
                "saas_events",
                "2",
                "12",
                now.isoformat().replace("+00:00", "Z"),
                [],
            ),
        ]
        raw_df = (
            spark.createDataFrame(rows, schema=fake_schema)
            .withColumn("partition", F.col("partition").cast("int"))
            .withColumn("offset", F.col("offset").cast("long"))
            .withColumn("timestamp", F.expr("try_to_timestamp(timestamp)"))
        )

        out_rows = {
            r["kafka_offset"]: r.asDict(recursive=True)
            for r in transform_kafka_stream(raw_df, watermark_delay="10 minutes").collect()
        }
        self.assertEqual(out_rows[10]["event_source"], "REAL")
        self.assertTrue(out_rows[10]["is_valid_payload"])
        self.assertEqual(out_rows[11]["event_source"], "SIMULATED")
        self.assertEqual(out_rows[12]["event_source"], "UNKNOWN")
        self.assertFalse(out_rows[12]["is_valid_payload"])
        self.assertEqual(out_rows[12]["raw_value"], "{not-valid-json")

    def test_live_kafka_bronze_minio_and_checkpoint_recovery(self) -> None:
        if os.getenv("RUN_LIVE_STREAM_TEST") != "1":
            self.skipTest("RUN_LIVE_STREAM_TEST!=1; skipping live Kafka+MinIO test")

        brokers = os.getenv("KAFKA_BOOTSTRAP_SERVERS", "kafka:9092")
        topic = os.getenv("KAFKA_TOPIC", "saas_events")
        spark = self.spark
        assert spark is not None

        run_id = uuid.uuid4().hex[:12]
        bronze_path = f"s3a://minicrm-datalake/test-crm16/{run_id}/bronze"
        bronze_ckpt = f"s3a://minicrm-datalake/test-crm16/{run_id}/checkpoints/bronze"
        console_ckpt = f"/tmp/minicrm-test-ckpt-{run_id}/console"

        def write_kafka_batch(events_spec):
            df = spark.createDataFrame(events_spec, schema="key string, value string, source string")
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

        try:
            now = datetime.now(timezone.utc)
            late_ts = now - timedelta(minutes=15)
            tenant_real = str(uuid.uuid4())
            tenant_sim = str(uuid.uuid4())
            ev_real = str(uuid.uuid4())
            ev_sim = str(uuid.uuid4())
            ev_late = str(uuid.uuid4())

            def mk_json(eid: str, tid: str, ts: datetime) -> str:
                return json.dumps(
                    {
                        "event_id": eid,
                        "tenant_id": tid,
                        "user_id": str(uuid.uuid4()),
                        "role_id": "ADMIN",
                        "resource_id": None,
                        "resource_type": "deal",
                        "action": "deal.create",
                        "status": "SUCCESS",
                        "error_code": None,
                        "duration_ms": 24,
                        "event_time": ts.isoformat().replace("+00:00", "Z"),
                    }
                )

            # Determine current Kafka end offsets so Run 1 starts cleanly on our test messages
            # OR read from latest? Note Kafka availableNow with checkpoint handles offsets incrementally!
            # Capture pre-test latest offsets dynamically using a batch Kafka read with endingOffsets="latest".
            pre_offsets_df = (
                spark.read.format("kafka")
                .option("kafka.bootstrap.servers", brokers)
                .option("subscribe", topic)
                .load()
                .groupBy("partition")
                .agg((F.max("offset") + 1).alias("next_off"))
                .collect()
            )
            offset_map = {str(r["partition"]): int(r["next_off"]) for r in pre_offsets_df}
            for p in ("0", "1", "2"):
                offset_map.setdefault(p, 0)
            start_json = json.dumps({topic: offset_map})

            write_kafka_batch(
                [
                    (tenant_real, mk_json(ev_real, tenant_real, now), "REAL"),
                    (tenant_sim, mk_json(ev_sim, tenant_sim, now), "SIMULATED"),
                    (tenant_sim, mk_json(ev_late, tenant_sim, late_ts), "SIMULATED"),
                ]
            )

            bronze_q1, console_q1 = start_streaming_queries(
                spark,
                bootstrap_servers=brokers,
                topic=topic,
                bronze_output_path=bronze_path,
                bronze_checkpoint_path=bronze_ckpt,
                console_checkpoint_path=console_ckpt,
                starting_offsets=start_json,
                watermark_delay="10 minutes",
                trigger_mode="available_now",
            )
            bronze_q1.awaitTermination()
            assert console_q1 is not None
            console_q1.awaitTermination()

            prog1 = summarize_query_progress(bronze_q1)
            self.assertGreaterEqual(prog1["total_input_rows"], 3)

            written1 = spark.read.json(bronze_path)
            ids1 = {
                r["event_id"]: r["event_source"]
                for r in written1.filter(
                    F.col("event_id").isin([ev_real, ev_sim, ev_late])
                ).select("event_id", "event_source").collect()
            }
            self.assertEqual(ids1[ev_real], "REAL")
            self.assertEqual(ids1[ev_sim], "SIMULATED")
            self.assertEqual(ids1[ev_late], "SIMULATED")

            # Run 2: publish 2 more events, restart streaming using the SAME checkpoints -> recovers & appends ONLY 2 new rows!
            ev_rec1 = str(uuid.uuid4())
            ev_rec2 = str(uuid.uuid4())
            write_kafka_batch(
                [
                    (tenant_real, mk_json(ev_rec1, tenant_real, datetime.now(timezone.utc)), "REAL"),
                    (tenant_sim, mk_json(ev_rec2, tenant_sim, datetime.now(timezone.utc)), "SIMULATED"),
                ]
            )

            bronze_q2, console_q2 = start_streaming_queries(
                spark,
                bootstrap_servers=brokers,
                topic=topic,
                bronze_output_path=bronze_path,
                bronze_checkpoint_path=bronze_ckpt,
                console_checkpoint_path=console_ckpt,
                starting_offsets=start_json,
                watermark_delay="10 minutes",
                trigger_mode="available_now",
            )
            bronze_q2.awaitTermination()
            assert console_q2 is not None
            console_q2.awaitTermination()

            prog2 = summarize_query_progress(bronze_q2)
            self.assertGreaterEqual(prog2["total_input_rows"], 2)

            # Assert exact once-per-offset checkpoint recovery: all 5 test events appear exactly once.
            written2 = spark.read.json(bronze_path).filter(
                F.col("event_id").isin([ev_real, ev_sim, ev_late, ev_rec1, ev_rec2])
            )
            self.assertEqual(written2.count(), 5)
            ids2 = {r["event_id"] for r in written2.select("event_id").collect()}
            self.assertEqual(ids2, {ev_real, ev_sim, ev_late, ev_rec1, ev_rec2})
        finally:
            pass


def get_headers_array_type():
    from pyspark.sql.types import ArrayType, BinaryType, StringType, StructField, StructType

    return ArrayType(
        StructType(
            [
                StructField("key", StringType(), True),
                StructField("value", BinaryType(), True),
            ]
        )
    )


if __name__ == "__main__":
    unittest.main()
