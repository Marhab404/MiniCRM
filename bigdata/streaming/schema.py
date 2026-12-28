from __future__ import annotations

UUID_REGEX = r"^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"
VALID_STATUSES = ("SUCCESS", "FAILURE", "DENIED")
VALID_SOURCES = ("REAL", "SIMULATED")

ACTIVITY_EVENT_FIELDS = (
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
)

SOURCE_HEADER_EXPR = (
    "COALESCE("
    "NULLIF(CAST(FILTER(headers, h -> h.key = 'source')[0].value AS STRING), ''), "
    "'UNKNOWN'"
    ")"
)


def get_activity_event_schema():
    """Return explicit Spark StructType matching the 11-field CRM-8 ActivityEvent contract."""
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
        ]
    )


def get_bronze_read_schema():
    """Return explicit Spark StructType matching CRM-16 Raw Bronze JSON records and partition columns."""
    from pyspark.sql.types import BooleanType, IntegerType, LongType, StringType, StructField, StructType, TimestampType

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
            StructField("is_valid_payload", BooleanType(), True),
            StructField("kafka_topic", StringType(), True),
            StructField("kafka_partition", IntegerType(), True),
            StructField("kafka_offset", LongType(), True),
            StructField("kafka_timestamp", TimestampType(), True),
            StructField("kafka_key", StringType(), True),
            StructField("raw_value", StringType(), True),
            StructField("event_timestamp", TimestampType(), True),
            StructField("ingest_time", TimestampType(), True),
            StructField("event_source", StringType(), True),
            StructField("ingest_date", StringType(), True),
        ]
    )


def get_silver_read_schema():
    """Return explicit Spark StructType matching CRM-17 Silver Parquet records and partitions."""
    from pyspark.sql.types import DateType, IntegerType, LongType, StringType, StructField, StructType, TimestampType

    return StructType(
        [
            StructField("event_id", StringType(), True),
            StructField("user_id", StringType(), True),
            StructField("role_id", StringType(), True),
            StructField("resource_id", StringType(), True),
            StructField("resource_type", StringType(), True),
            StructField("action", StringType(), True),
            StructField("status", StringType(), True),
            StructField("error_code", StringType(), True),
            StructField("duration_ms", LongType(), True),
            StructField("event_time", StringType(), True),
            StructField("event_timestamp", TimestampType(), True),
            StructField("kafka_topic", StringType(), True),
            StructField("kafka_partition", IntegerType(), True),
            StructField("kafka_offset", LongType(), True),
            StructField("kafka_timestamp", TimestampType(), True),
            StructField("kafka_key", StringType(), True),
            StructField("ingest_time", TimestampType(), True),
            StructField("processed_at", TimestampType(), True),
            StructField("source", StringType(), True),
            StructField("tenant_id", StringType(), True),
            StructField("event_date", DateType(), True),
        ]
    )
