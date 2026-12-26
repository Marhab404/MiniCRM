from __future__ import annotations

import os
from typing import Dict, Tuple

UUID_REGEX = r"^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"

VERTEX_TYPES: Tuple[str, ...] = ("USER", "ROLE", "RESOURCE")
EDGE_TYPES: Tuple[str, ...] = ("HAS_ROLE", "CAN_ACCESS", "ACCESSED")

VALID_SOURCES: Tuple[str, ...] = ("REAL", "SIMULATED")
VALID_ROLES: Tuple[str, ...] = ("ADMIN", "MANAGER", "MEMBER")
LOGIN_ACTIONS: Tuple[str, ...] = ("auth.login",)

GRAPHFRAMES_VERSION = "0.12.3"
SPARK3_GRAPHFRAMES_PACKAGES = f"io.graphframes:graphframes-spark3_2.12:{GRAPHFRAMES_VERSION},org.apache.hadoop:hadoop-aws:3.3.4"
SPARK4_GRAPHFRAMES_PACKAGES = f"io.graphframes:graphframes-spark4_2.13:{GRAPHFRAMES_VERSION},org.apache.hadoop:hadoop-aws:3.5.0"

# Canonical MiniCRM RBAC authorization rules aligned with backend/internal/core/rbac.go
# and bigdata/producer/generator.py.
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


def detect_graphframes_packages(release_text: str | None = None) -> str:
    """Select GraphFrames and Hadoop AWS Maven coordinates matching the active Spark runtime."""
    override = os.getenv("SPARK_GRAPHFRAMES_PACKAGES", "").strip()
    if override:
        return override

    text = release_text
    if text is None:
        text = ""
        release_paths = (
            os.path.join(os.getenv("SPARK_HOME", "/opt/spark"), "RELEASE"),
            "/opt/spark/RELEASE",
            "/usr/local/spark/RELEASE",
        )
        for rp in release_paths:
            if os.path.exists(rp):
                with open(rp, "r", encoding="utf-8") as fh:
                    text = fh.read()
                break

    if "Spark 4." in text or "Spark 4.3.0" in text:
        return SPARK4_GRAPHFRAMES_PACKAGES
    return SPARK3_GRAPHFRAMES_PACKAGES


def make_user_vertex_id(source: str, tenant_id: str, user_id: str) -> str:
    """Return deterministic tenant-qualified and provenance-isolated USER vertex ID."""
    return f"{source}:{tenant_id}:USER:{user_id}"


def make_role_vertex_id(source: str, tenant_id: str, role_id: str) -> str:
    """Return deterministic tenant-qualified and provenance-isolated ROLE vertex ID."""
    return f"{source}:{tenant_id}:ROLE:{role_id}"


def make_resource_vertex_id(source: str, tenant_id: str, resource_type: str, resource_id: str) -> str:
    """Return deterministic tenant-qualified and provenance-isolated RESOURCE vertex ID."""
    return f"{source}:{tenant_id}:RESOURCE:{resource_type}:{resource_id}"


def get_silver_read_schema():
    """Return explicit Spark StructType matching CRM-17 Silver Parquet records."""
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


def get_permissions_schema():
    """Return explicit Spark StructType for optional external RBAC permission datasets."""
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


def get_candidate_edge_schema():
    """Return explicit Spark StructType for external/auxiliary candidate relationships."""
    from pyspark.sql.types import ArrayType, BooleanType, LongType, StringType, StructField, StructType, TimestampType

    return StructType(
        [
            StructField("src", StringType(), True),
            StructField("dst", StringType(), True),
            StructField("relationship", StringType(), True),
            StructField("source", StringType(), True),
            StructField("tenant_id", StringType(), True),
            StructField("is_authorized_edge", BooleanType(), True),
            StructField("event_count", LongType(), True),
            StructField("actions", ArrayType(StringType()), True),
            StructField("allowed_actions", ArrayType(StringType()), True),
            StructField("first_seen", TimestampType(), True),
            StructField("last_seen", TimestampType(), True),
            StructField("sample_event_id", StringType(), True),
        ]
    )
