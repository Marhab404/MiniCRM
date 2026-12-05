from __future__ import annotations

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
