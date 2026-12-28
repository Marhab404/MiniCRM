from __future__ import annotations

from datetime import datetime, timezone
import json
import unittest

from pyspark.sql.types import BinaryType, IntegerType, LongType, StringType, StructField, StructType, TimestampType

from bigdata.common import create_spark_session, detect_spark_packages
from bigdata.part4_kafka_streaming import transform_kafka_stream


class Part4StreamingTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.spark = create_spark_session("local[2]", "CRM24-Part4-Tests", kind="batch", shuffle_partitions=2)

    @classmethod
    def tearDownClass(cls) -> None:
        cls.spark.stop()

    def test_package_detection_and_kafka_transform(self) -> None:
        self.assertIn("3.5.5", detect_spark_packages("streaming", release_text="Spark 3.5.5"))
        self.assertIn("4.3.0", detect_spark_packages("streaming", release_text="Spark 4.3.0"))

        schema = StructType([
            StructField("key", BinaryType(), True),
            StructField("value", BinaryType(), True),
            StructField("topic", StringType(), True),
            StructField("partition", IntegerType(), True),
            StructField("offset", LongType(), True),
            StructField("timestamp", TimestampType(), True),
        ])
        payload = json.dumps({
            "event_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", "tenant_id": "11111111-1111-4111-8111-111111111111",
            "user_id": None, "role_id": "ADMIN", "resource_id": None, "resource_type": "deal",
            "action": "deal.create", "status": "SUCCESS", "error_code": None, "duration_ms": 95, "event_time": "2026-12-01T10:00:00Z",
        }).encode("utf-8")
        ts = datetime(2026, 12, 1, 10, 0, 1, tzinfo=timezone.utc)
        rows = [
            (b"t1", payload, "saas_events", 0, 10, ts),
            (b"t1", b"{corrupt", "saas_events", 0, 11, ts),
        ]
        out = transform_kafka_stream(self.spark.createDataFrame(rows, schema=schema)).orderBy("kafka_offset").collect()
        self.assertTrue(out[0]["is_valid_payload"])
        self.assertEqual(out[0]["action"], "deal.create")
        self.assertFalse(out[1]["is_valid_payload"])


if __name__ == "__main__":
    unittest.main()
