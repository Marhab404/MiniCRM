from __future__ import annotations

import os
from typing import Dict, Optional, Tuple

UUID_REGEX = r"^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"
VALID_STATUSES: Tuple[str, ...] = ("SUCCESS", "FAILURE", "DENIED")
VALID_SOURCES: Tuple[str, ...] = ("REAL", "SIMULATED")
VALID_ROLES: Tuple[str, ...] = ("ADMIN", "MANAGER", "MEMBER")
LOGIN_ACTIONS: Tuple[str, ...] = ("auth.login",)

VERTEX_TYPES: Tuple[str, ...] = ("USER", "ROLE", "RESOURCE")
EDGE_TYPES: Tuple[str, ...] = ("HAS_ROLE", "CAN_ACCESS", "ACCESSED")
GOLD_WINDOW_TYPES: Tuple[str, ...] = ("tumbling_10m", "sliding_10m_5m", "session_5m")

REQUIRED_EVENT_FIELDS: Tuple[str, ...] = (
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
    "coalesce("
    "nullif(upper(trim(cast(element_at(filter(headers, h -> lower(h.key) = 'source'), 1).value as string))), ''), "
    "'UNKNOWN')"
)

MINICRM_RBAC_PERMISSIONS: Dict[str, Dict[str, Tuple[str, ...]]] = {
    "ADMIN": {
        "workspace": ("workspace.create", "workspace.update", "workspace.read"),
        "membership": ("membership.add", "membership.role.update", "membership.remove", "membership.read"),
        "company": ("company.list", "company.create", "company.update", "company.delete"),
        "contact": ("contact.list", "contact.create", "contact.update", "contact.delete"),
        "deal": ("deal.list", "deal.summary", "deal.create", "deal.stage_change", "deal.update", "deal.delete"),
        "audit": ("audit.list",),
        "auth": ("auth.session.refresh",),
    },
    "MANAGER": {
        "workspace": ("workspace.read",),
        "membership": ("membership.read",),
        "company": ("company.list", "company.create", "company.update", "company.delete"),
        "contact": ("contact.list", "contact.create", "contact.update", "contact.delete"),
        "deal": ("deal.list", "deal.summary", "deal.create", "deal.stage_change", "deal.update", "deal.delete"),
        "audit": ("audit.list",),
        "auth": ("auth.session.refresh",),
    },
    "MEMBER": {
        "workspace": ("workspace.read",),
        "company": ("company.list",),
        "contact": ("contact.list",),
        "deal": ("deal.list", "deal.summary"),
        "auth": ("auth.session.refresh",),
    },
}


def classify_duration_ms(duration_ms: Optional[int]) -> str:
    """Categorize operation execution duration into FAST, MEDIUM, or SLOW latency buckets."""
    if duration_ms is None:
        return "UNKNOWN"
    if duration_ms < 200:
        return "FAST"
    if duration_ms <= 500:
        return "MEDIUM"
    return "SLOW"


def make_user_vertex_id(source: str, tenant_id: str, user_id: str) -> str:
    return f"{source}:{tenant_id}:USER:{user_id}"


def make_role_vertex_id(source: str, tenant_id: str, role_id: str) -> str:
    return f"{source}:{tenant_id}:ROLE:{role_id}"


def make_resource_vertex_id(source: str, tenant_id: str, resource_type: str, resource_id: str) -> str:
    return f"{source}:{tenant_id}:RESOURCE:{resource_type}:{resource_id}"


def _read_spark_release() -> str:
    for path in (
        os.path.join(os.getenv("SPARK_HOME", "/opt/spark"), "RELEASE"),
        "/opt/spark/RELEASE",
        "/usr/local/spark/RELEASE",
    ):
        if os.path.exists(path):
            with open(path, "r", encoding="utf-8") as fh:
                return fh.read()
    return ""


def detect_spark_packages(kind: str, release_text: Optional[str] = None) -> str:
    """Return Maven coordinates for streaming, delta, or graphframes matching active Spark runtime."""
    env_map = {
        "streaming": "SPARK_STREAMING_PACKAGES",
        "delta": "SPARK_GOLD_PACKAGES",
        "graphframes": "SPARK_GRAPHFRAMES_PACKAGES",
    }
    if kind in env_map and os.getenv(env_map[kind], "").strip():
        return os.getenv(env_map[kind], "").strip()

    text = _read_spark_release() if release_text is None else release_text
    is_spark4 = "Spark 4." in text
    hadoop_pkg = "org.apache.hadoop:hadoop-aws:3.5.0" if is_spark4 else "org.apache.hadoop:hadoop-aws:3.3.4"
    kafka_pkg = (
        "org.apache.spark:spark-sql-kafka-0-10_2.13:4.3.0"
        if is_spark4
        else "org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5"
    )
    delta_pkg = "io.delta:delta-spark_2.13:4.0.0" if is_spark4 else "io.delta:delta-spark_2.12:3.3.3"
    gf_pkg = "io.graphframes:graphframes-spark4_2.13:0.12.3" if is_spark4 else "io.graphframes:graphframes-spark3_2.12:0.12.3"

    if kind == "streaming":
        return f"{kafka_pkg},{hadoop_pkg}"
    if kind == "delta":
        return f"{delta_pkg},{kafka_pkg},{hadoop_pkg}"
    if kind == "graphframes":
        return f"{gf_pkg},{hadoop_pkg}"
    return ""


def create_spark_session(
    master: str,
    app_name: str,
    *,
    kind: str = "batch",
    shuffle_partitions: Optional[int] = None,
    minio_endpoint: Optional[str] = None,
    minio_access_key: Optional[str] = None,
    minio_secret_key: Optional[str] = None,
    checkpoint_dir: Optional[str] = None,
):
    """Create a SparkSession configured for Batch, Kafka Streaming, Delta Lake, or GraphFrames."""
    from pyspark.sql import SparkSession

    builder = SparkSession.builder.master(master).appName(app_name)
    if shuffle_partitions is not None:
        builder = builder.config("spark.sql.shuffle.partitions", str(shuffle_partitions))

    packages = detect_spark_packages(kind) if kind != "batch" else ""
    if packages:
        builder = builder.config("spark.jars.packages", packages).config(
            "spark.jars.ivy", os.getenv("SPARK_IVY_DIR", "/tmp/.ivy2")
        )

    if kind in ("streaming", "delta", "graphframes"):
        endpoint = minio_endpoint or os.getenv("MINIO_ENDPOINT", "http://minio:9000")
        access_key = minio_access_key or os.getenv("MINIO_ACCESS_KEY", "minicrm")
        secret_key = minio_secret_key or os.getenv("MINIO_SECRET_KEY", "minicrm123")
        builder = (
            builder.config("spark.hadoop.fs.s3a.endpoint", endpoint)
            .config("spark.hadoop.fs.s3a.access.key", access_key)
            .config("spark.hadoop.fs.s3a.secret.key", secret_key)
            .config("spark.hadoop.fs.s3a.path.style.access", os.getenv("S3_PATH_STYLE_ACCESS", "true"))
            .config("spark.hadoop.fs.s3a.connection.ssl.enabled", "false")
            .config("spark.hadoop.fs.s3a.impl", "org.apache.hadoop.fs.s3a.S3AFileSystem")
        )

    if kind == "delta":
        builder = builder.config(
            "spark.sql.extensions", "io.delta.sql.DeltaSparkSessionExtension"
        ).config(
            "spark.sql.catalog.spark_catalog", "org.apache.spark.sql.delta.catalog.DeltaCatalog"
        )

    spark = builder.getOrCreate()
    spark.sparkContext.setLogLevel("WARN")
    if checkpoint_dir:
        spark.sparkContext.setCheckpointDir(checkpoint_dir)
    common_file = os.path.abspath(__file__)
    if os.path.exists(common_file):
        spark.sparkContext.addPyFile(common_file)
    return spark


def get_activity_event_schema():
    """Return the canonical 11-field ActivityEvent Spark schema."""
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
    """Return explicit schema matching Raw Bronze JSON files produced by Part 4."""
    from pyspark.sql.types import BooleanType, DateType, IntegerType, LongType, StringType, StructField, StructType, TimestampType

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
            StructField("event_source", StringType(), True),
            StructField("kafka_topic", StringType(), True),
            StructField("kafka_partition", IntegerType(), True),
            StructField("kafka_offset", LongType(), True),
            StructField("kafka_timestamp", TimestampType(), True),
            StructField("kafka_key", StringType(), True),
            StructField("raw_value", StringType(), True),
            StructField("event_timestamp", TimestampType(), True),
            StructField("ingest_date", DateType(), True),
            StructField("ingest_time", TimestampType(), True),
        ]
    )


def get_silver_read_schema():
    """Return explicit schema matching clean deduplicated Silver Parquet records."""
    from pyspark.sql.types import DateType, IntegerType, LongType, StringType, StructField, StructType, TimestampType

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
            StructField("event_timestamp", TimestampType(), True),
            StructField("event_date", DateType(), True),
            StructField("source", StringType(), True),
            StructField("kafka_topic", StringType(), True),
            StructField("kafka_partition", IntegerType(), True),
            StructField("kafka_offset", LongType(), True),
            StructField("kafka_timestamp", TimestampType(), True),
            StructField("kafka_key", StringType(), True),
            StructField("ingest_time", TimestampType(), True),
            StructField("processed_at", TimestampType(), True),
        ]
    )


def get_tenant_schema():
    """Return schema for synthetic tenant metadata dimension (tenants.jsonl)."""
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


def get_permissions_schema():
    """Return explicit optional role->resource authorization schema for graph checks."""
    from pyspark.sql.types import ArrayType, StringType, StructField, StructType

    return StructType(
        [
            StructField("source", StringType(), True),
            StructField("tenant_id", StringType(), True),
            StructField("role_id", StringType(), True),
            StructField("resource_type", StringType(), True),
            StructField("resource_id", StringType(), True),
            StructField("allowed_actions", ArrayType(StringType()), True),
        ]
    )
