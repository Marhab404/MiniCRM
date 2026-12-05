from __future__ import annotations

from typing import Optional


UUID_REGEX = r"^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"
VALID_STATUSES = ("SUCCESS", "FAILURE", "DENIED")


def classify_duration_ms(duration_ms: Optional[int]) -> str:
    """Classify execution duration in milliseconds into FAST, MEDIUM, or SLOW."""
    if duration_ms is None or duration_ms < 200:
        return "FAST"
    if duration_ms <= 500:
        return "MEDIUM"
    return "SLOW"


def get_event_read_schema():
    """Return explicit Spark StructType schema matching CRM-8 ActivityEvent plus corrupt capture."""
    from pyspark.sql.types import LongType, StringType, StructField, StructType

    return StructType(
        [
            StructField("event_id", StringType(), True),
            StructField("tenant_id", StringType(), True),
            StructField("user_id", StringType(), True),
            StructField("role_id", StringType(), True),
            StructField("resource_id", StringType(), True),
            StructField("resource_type", StringType(), True),
            StructField("action", StringType(), True),
            StructField("status", StringType(), True),
            StructField("error_code", StringType(), True),
            StructField("duration_ms", LongType(), True),
            StructField("event_time", StringType(), True),
            StructField("_corrupt_record", StringType(), True),
        ]
    )


def get_tenant_schema():
    """Return explicit Spark StructType schema matching tenants.jsonl reference dataset."""
    from pyspark.sql.types import IntegerType, StringType, StructField, StructType

    return StructType(
        [
            StructField("tenant_id", StringType(), True),
            StructField("tenant_code", StringType(), True),
            StructField("sector", StringType(), True),
            StructField("plan", StringType(), True),
            StructField("monthly_price_usd", IntegerType(), True),
            StructField("max_seats", IntegerType(), True),
        ]
    )
