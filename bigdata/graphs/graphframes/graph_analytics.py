from __future__ import annotations

import argparse
import json
import logging
import os
import sys
from typing import Any, Dict, List, Optional, Tuple

from pyspark.sql import DataFrame, SparkSession, functions as F
from pyspark.sql.types import (
    ArrayType,
    BooleanType,
    LongType,
    StringType,
    StructField,
    StructType,
    TimestampType,
)

try:
    from bigdata.graphs.graphframes.schema import (
        EDGE_TYPES,
        LOGIN_ACTIONS,
        MINICRM_RBAC_PERMISSIONS,
        UUID_REGEX,
        VALID_ROLES,
        VALID_SOURCES,
        detect_graphframes_packages,
        get_candidate_edge_schema,
        get_permissions_schema,
        get_silver_read_schema,
    )
except ImportError:
    from schema import (  # type: ignore[no-redef]
        EDGE_TYPES,
        LOGIN_ACTIONS,
        MINICRM_RBAC_PERMISSIONS,
        UUID_REGEX,
        VALID_ROLES,
        VALID_SOURCES,
        detect_graphframes_packages,
        get_candidate_edge_schema,
        get_permissions_schema,
        get_silver_read_schema,
    )

logger = logging.getLogger("minicrm.graphs.graphframes")

REVIEW_NOTE = "Potential anomaly signal for review; not a confirmed security violation."

ANOMALY_SCHEMA = StructType(
    [
        StructField("signal_id", StringType(), False),
        StructField("signal_type", StringType(), False),
        StructField("classification", StringType(), False),
        StructField("severity", StringType(), False),
        StructField("source", StringType(), False),
        StructField("tenant_id", StringType(), False),
        StructField("vertex_id", StringType(), False),
        StructField("entity_id", StringType(), False),
        StructField("metric_value", LongType(), False),
        StructField("details", StringType(), False),
        StructField("review_note", StringType(), False),
    ]
)

REJECTED_EDGE_SCHEMA = StructType(
    [
        StructField("src", StringType(), True),
        StructField("dst", StringType(), True),
        StructField("relationship", StringType(), True),
        StructField("source", StringType(), True),
        StructField("tenant_id", StringType(), True),
        StructField("src_tenant_id", StringType(), True),
        StructField("dst_tenant_id", StringType(), True),
        StructField("src_source", StringType(), True),
        StructField("dst_source", StringType(), True),
        StructField("sample_event_id", StringType(), True),
        StructField("rejection_reason", StringType(), False),
    ]
)


def create_graphframes_spark_session(
    master: str,
    app_name: str,
    *,
    minio_endpoint: Optional[str] = None,
    minio_access_key: Optional[str] = None,
    minio_secret_key: Optional[str] = None,
    checkpoint_dir: Optional[str] = None,
) -> SparkSession:
    """Create a SparkSession configured with GraphFrames and MinIO S3A support."""
    endpoint = minio_endpoint or os.getenv("MINIO_ENDPOINT", "http://minio:9000")
    access_key = minio_access_key or os.getenv("MINIO_ACCESS_KEY", "minicrm")
    secret_key = minio_secret_key or os.getenv("MINIO_SECRET_KEY", "minicrm123")
    path_style = os.getenv("S3_PATH_STYLE_ACCESS", "true")
    packages = detect_graphframes_packages()

    spark = (
        SparkSession.builder.master(master)
        .appName(app_name)
        .config("spark.jars.packages", packages)
        .config("spark.jars.ivy", os.getenv("SPARK_IVY_DIR", "/tmp/.ivy2"))
        .config("spark.sql.shuffle.partitions", os.getenv("GRAPH_SHUFFLE_PARTITIONS", "4"))
        .config("spark.hadoop.fs.s3a.endpoint", endpoint)
        .config("spark.hadoop.fs.s3a.access.key", access_key)
        .config("spark.hadoop.fs.s3a.secret.key", secret_key)
        .config("spark.hadoop.fs.s3a.path.style.access", path_style)
        .config("spark.hadoop.fs.s3a.connection.ssl.enabled", "false")
        .config("spark.hadoop.fs.s3a.impl", "org.apache.hadoop.fs.s3a.S3AFileSystem")
        .getOrCreate()
    )
    spark.sparkContext.setLogLevel("WARN")
    spark.sparkContext.setCheckpointDir(
        checkpoint_dir or os.getenv("GRAPH_CHECKPOINT_DIR", "/tmp/minicrm-checkpoints/graphframes")
    )

    schema_file = os.path.join(os.path.dirname(os.path.abspath(__file__)), "schema.py")
    if os.path.exists(schema_file):
        spark.sparkContext.addPyFile(schema_file)
    return spark


def read_silver_events(
    spark: SparkSession,
    silver_path: str,
    *,
    source_filter: Optional[str] = None,
    tenant_filter: Optional[str] = None,
) -> DataFrame:
    """Load validated CRM-17 Silver Parquet events with optional provenance or tenant filtering."""
    df = spark.read.parquet(silver_path)
    if source_filter:
        df = df.filter(F.upper(F.trim(F.col("source"))) == source_filter.strip().upper())
    if tenant_filter:
        df = df.filter(F.lower(F.trim(F.col("tenant_id"))) == tenant_filter.strip().lower())
    return df


def normalize_silver_for_graph(silver_df: DataFrame) -> DataFrame:
    """Standardize casing and timestamps on Silver records prior to graph projection."""
    parsed_ts = F.coalesce(F.col("event_timestamp"), F.expr("try_to_timestamp(event_time)"))
    return (
        silver_df.withColumn("source", F.coalesce(F.nullif(F.upper(F.trim(F.col("source"))), F.lit("")), F.lit("UNKNOWN")))
        .withColumn("tenant_id", F.nullif(F.lower(F.trim(F.col("tenant_id"))), F.lit("")))
        .withColumn("user_id", F.nullif(F.lower(F.trim(F.col("user_id"))), F.lit("")))
        .withColumn("role_id", F.coalesce(F.nullif(F.upper(F.trim(F.col("role_id"))), F.lit("")), F.lit("UNKNOWN")))
        .withColumn("resource_id", F.nullif(F.lower(F.trim(F.col("resource_id"))), F.lit("")))
        .withColumn("resource_type", F.nullif(F.lower(F.trim(F.col("resource_type"))), F.lit("")))
        .withColumn("action", F.nullif(F.lower(F.trim(F.col("action"))), F.lit("")))
        .withColumn("status", F.nullif(F.upper(F.trim(F.col("status"))), F.lit("")))
        .withColumn("event_timestamp", parsed_ts)
    )


def _valid_source_col() -> Any:
    return F.col("source").isin(*VALID_SOURCES)


def _valid_tenant_col() -> Any:
    return F.col("tenant_id").isNotNull() & (F.col("tenant_id") != F.lit("global")) & F.col("tenant_id").rlike(UUID_REGEX)


def _valid_user_col() -> Any:
    return F.col("user_id").isNotNull() & F.col("user_id").rlike(UUID_REGEX)


def _user_vertex_id_expr() -> Any:
    return F.concat_ws(":", F.col("source"), F.col("tenant_id"), F.lit("USER"), F.col("user_id"))


def _role_vertex_id_expr() -> Any:
    return F.concat_ws(":", F.col("source"), F.col("tenant_id"), F.lit("ROLE"), F.col("role_id"))


def _resource_vertex_id_expr() -> Any:
    return F.concat_ws(":", F.col("source"), F.col("tenant_id"), F.lit("RESOURCE"), F.col("resource_type"), F.col("resource_id"))


def _format_rejected_rows(df: DataFrame, src_expr: Any, dst_expr: Any, rel_name: str, reason_col: Any) -> DataFrame:
    return df.select(
        src_expr.cast("string").alias("src"),
        dst_expr.cast("string").alias("dst"),
        F.lit(rel_name).alias("relationship"),
        F.col("source").cast("string").alias("source"),
        F.col("tenant_id").cast("string").alias("tenant_id"),
        F.col("tenant_id").cast("string").alias("src_tenant_id"),
        F.col("tenant_id").cast("string").alias("dst_tenant_id"),
        F.col("source").cast("string").alias("src_source"),
        F.col("source").cast("string").alias("dst_source"),
        F.col("event_id").cast("string").alias("sample_event_id"),
        reason_col.cast("string").alias("rejection_reason"),
    )


def _build_minicrm_rbac_df(spark: SparkSession) -> DataFrame:
    rows = [
        (role_id, resource_type, list(actions))
        for role_id, res_map in MINICRM_RBAC_PERMISSIONS.items()
        for resource_type, actions in res_map.items()
    ]
    schema = StructType(
        [
            StructField("role_id", StringType(), False),
            StructField("resource_type", StringType(), False),
            StructField("allowed_actions", ArrayType(StringType()), False),
        ]
    )
    return spark.createDataFrame(rows, schema=schema)


def _empty_candidate_edges(spark: SparkSession) -> DataFrame:
    return spark.createDataFrame([], schema=get_candidate_edge_schema())


def _build_has_role_candidates(normalized_df: DataFrame) -> Tuple[DataFrame, DataFrame]:
    reason = (
        F.when(~_valid_source_col(), F.lit("invalid_source_provenance"))
        .when(~_valid_tenant_col(), F.lit("invalid_tenant_context"))
        .when(~_valid_user_col(), F.lit("missing_or_invalid_user_id"))
        .when(F.col("role_id").isNull() | (F.col("role_id") == F.lit("UNKNOWN")), F.lit("invalid_role_id"))
        .otherwise(F.lit(None).cast("string"))
    )
    classified = normalized_df.withColumn("_rej", reason)
    rejected = _format_rejected_rows(
        classified.filter(F.col("_rej").isNotNull()),
        _user_vertex_id_expr(),
        _role_vertex_id_expr(),
        "HAS_ROLE",
        F.col("_rej"),
    )

    valid = (
        classified.filter(F.col("_rej").isNull())
        .groupBy("source", "tenant_id", "user_id", "role_id")
        .agg(
            F.count("*").cast("long").alias("event_count"),
            F.min("event_timestamp").alias("first_seen"),
            F.max("event_timestamp").alias("last_seen"),
            F.min("event_id").alias("sample_event_id"),
        )
        .select(
            _user_vertex_id_expr().alias("src"),
            _role_vertex_id_expr().alias("dst"),
            F.lit("HAS_ROLE").alias("relationship"),
            F.col("source"),
            F.col("tenant_id"),
            F.lit(False).alias("is_authorized_edge"),
            F.col("event_count"),
            F.array().cast(ArrayType(StringType())).alias("actions"),
            F.array().cast(ArrayType(StringType())).alias("allowed_actions"),
            F.col("first_seen"),
            F.col("last_seen"),
            F.col("sample_event_id"),
        )
    )
    return valid, rejected


def _build_accessed_candidates(normalized_df: DataFrame) -> Tuple[DataFrame, DataFrame]:
    # Access edges represent successful, non-login resource operations only.
    access_scope = normalized_df.filter(
        (F.col("status") == F.lit("SUCCESS")) & (~F.coalesce(F.col("action"), F.lit("")).isin(*LOGIN_ACTIONS))
    )
    reason = (
        F.when(~_valid_source_col(), F.lit("invalid_source_provenance"))
        .when(~_valid_tenant_col(), F.lit("invalid_tenant_context"))
        .when(~_valid_user_col(), F.lit("missing_or_invalid_user_id"))
        .when(F.col("resource_id").isNull() | F.col("resource_type").isNull(), F.lit("missing_resource_identifier"))
        .otherwise(F.lit(None).cast("string"))
    )
    classified = access_scope.withColumn("_rej", reason)
    rejected = _format_rejected_rows(
        classified.filter(F.col("_rej").isNotNull()),
        _user_vertex_id_expr(),
        _resource_vertex_id_expr(),
        "ACCESSED",
        F.col("_rej"),
    )

    valid = (
        classified.filter(F.col("_rej").isNull())
        .groupBy("source", "tenant_id", "user_id", "resource_type", "resource_id")
        .agg(
            F.count("*").cast("long").alias("event_count"),
            F.array_sort(F.collect_set("action")).alias("actions"),
            F.min("event_timestamp").alias("first_seen"),
            F.max("event_timestamp").alias("last_seen"),
            F.min("event_id").alias("sample_event_id"),
        )
        .select(
            _user_vertex_id_expr().alias("src"),
            _resource_vertex_id_expr().alias("dst"),
            F.lit("ACCESSED").alias("relationship"),
            F.col("source"),
            F.col("tenant_id"),
            F.lit(False).alias("is_authorized_edge"),
            F.col("event_count"),
            F.col("actions"),
            F.array().cast(ArrayType(StringType())).alias("allowed_actions"),
            F.col("first_seen"),
            F.col("last_seen"),
            F.col("sample_event_id"),
        )
    )
    return valid, rejected


def _build_can_access_candidates(
    spark: SparkSession,
    *,
    role_vertices_df: DataFrame,
    resource_vertices_df: DataFrame,
    permissions_df: Optional[DataFrame],
    rbac_policy: str,
) -> Tuple[DataFrame, DataFrame, DataFrame]:
    """Build CAN_ACCESS edges and return (can_access_edges, rejected_perm_edges, permission_scope_df)."""
    empty_scope = spark.createDataFrame(
        [],
        schema=StructType(
            [
                StructField("source", StringType(), False),
                StructField("tenant_id", StringType(), False),
                StructField("role_id", StringType(), True),
                StructField("resource_type", StringType(), True),
            ]
        ),
    )

    if permissions_df is not None:
        norm_perm = (
            permissions_df.withColumn("source", F.coalesce(F.nullif(F.upper(F.trim(F.col("source"))), F.lit("")), F.lit("UNKNOWN")))
            .withColumn("tenant_id", F.nullif(F.lower(F.trim(F.col("tenant_id"))), F.lit("")))
            .withColumn("role_id", F.coalesce(F.nullif(F.upper(F.trim(F.col("role_id"))), F.lit("")), F.lit("UNKNOWN")))
            .withColumn("resource_type", F.nullif(F.lower(F.trim(F.col("resource_type"))), F.lit("")))
            .withColumn("resource_id", F.nullif(F.lower(F.trim(F.col("resource_id"))), F.lit("")))
            .withColumn("allowed_actions", F.coalesce(F.col("allowed_actions"), F.array().cast(ArrayType(StringType()))))
        )
        reason = (
            F.when(~_valid_source_col(), F.lit("invalid_source_provenance"))
            .when(~_valid_tenant_col(), F.lit("invalid_tenant_context"))
            .when(F.col("role_id").isNull() | (F.col("role_id") == F.lit("UNKNOWN")), F.lit("invalid_role_id"))
            .when(F.col("resource_id").isNull() | F.col("resource_type").isNull(), F.lit("missing_resource_identifier"))
            .when(F.size(F.col("allowed_actions")) == 0, F.lit("empty_allowed_actions"))
            .otherwise(F.lit(None).cast("string"))
        )
        classified = norm_perm.withColumn("_rej", reason).withColumn("event_id", F.lit(None).cast("string"))
        rejected = _format_rejected_rows(
            classified.filter(F.col("_rej").isNotNull()),
            _role_vertex_id_expr(),
            _resource_vertex_id_expr(),
            "CAN_ACCESS",
            F.col("_rej"),
        )
        valid_perm = classified.filter(F.col("_rej").isNull())
        can_access = valid_perm.select(
            _role_vertex_id_expr().alias("src"),
            _resource_vertex_id_expr().alias("dst"),
            F.lit("CAN_ACCESS").alias("relationship"),
            F.col("source"),
            F.col("tenant_id"),
            F.lit(True).alias("is_authorized_edge"),
            F.lit(1).cast("long").alias("event_count"),
            F.array().cast(ArrayType(StringType())).alias("actions"),
            F.array_sort(F.array_distinct(F.col("allowed_actions"))).alias("allowed_actions"),
            F.lit(None).cast(TimestampType()).alias("first_seen"),
            F.lit(None).cast(TimestampType()).alias("last_seen"),
            F.lit(None).cast("string").alias("sample_event_id"),
        )
        scope_df = valid_perm.select("source", "tenant_id").distinct().withColumn("role_id", F.lit(None).cast("string")).withColumn("resource_type", F.lit(None).cast("string"))
        return can_access, rejected, scope_df

    if rbac_policy.strip().lower() == "minicrm":
        policy_df = _build_minicrm_rbac_df(spark)
        roles_scope = role_vertices_df.select("source", "tenant_id", "role_id").filter(F.col("role_id").isin(*VALID_ROLES)).distinct()
        res_scope = resource_vertices_df.select("source", "tenant_id", "resource_type", "entity_id").distinct()

        joined = (
            roles_scope.join(res_scope, on=["source", "tenant_id"], how="inner")
            .join(policy_df, on=["role_id", "resource_type"], how="inner")
        )
        can_access = joined.select(
            _role_vertex_id_expr().alias("src"),
            F.concat_ws(":", F.col("source"), F.col("tenant_id"), F.lit("RESOURCE"), F.col("resource_type"), F.col("entity_id")).alias("dst"),
            F.lit("CAN_ACCESS").alias("relationship"),
            F.col("source"),
            F.col("tenant_id"),
            F.lit(True).alias("is_authorized_edge"),
            F.lit(1).cast("long").alias("event_count"),
            F.array().cast(ArrayType(StringType())).alias("actions"),
            F.array_sort(F.col("allowed_actions")).alias("allowed_actions"),
            F.lit(None).cast(TimestampType()).alias("first_seen"),
            F.lit(None).cast(TimestampType()).alias("last_seen"),
            F.lit(None).cast("string").alias("sample_event_id"),
        )
        # Scope covers all (source, tenant_id, role_id, resource_type) governed by canonical RBAC.
        known_res_types = spark.createDataFrame(
            [(rt,) for rt in sorted({rt for m in MINICRM_RBAC_PERMISSIONS.values() for rt in m})],
            schema=StructType([StructField("resource_type", StringType(), False)]),
        )
        scope_df = roles_scope.crossJoin(known_res_types)
        return can_access, spark.createDataFrame([], schema=REJECTED_EDGE_SCHEMA), scope_df

    return _empty_candidate_edges(spark), spark.createDataFrame([], schema=REJECTED_EDGE_SCHEMA), empty_scope


def _build_vertices(
    has_role_df: DataFrame,
    accessed_df: DataFrame,
    permissions_df: Optional[DataFrame],
    normalized_silver_df: DataFrame,
) -> DataFrame:
    """Build deduplicated, tenant-qualified USER, ROLE, and RESOURCE vertices."""
    valid_silver = normalized_silver_df.filter(_valid_source_col() & _valid_tenant_col())

    users_from_roles = has_role_df.select(
        F.col("src").alias("id"),
        F.lit("USER").alias("vertex_type"),
        F.col("source"),
        F.col("tenant_id"),
        F.split(F.col("src"), ":").getItem(3).alias("entity_id"),
        F.lit(None).cast("string").alias("role_id"),
        F.lit(None).cast("string").alias("resource_type"),
    )
    users_from_access = accessed_df.select(
        F.col("src").alias("id"),
        F.lit("USER").alias("vertex_type"),
        F.col("source"),
        F.col("tenant_id"),
        F.split(F.col("src"), ":").getItem(3).alias("entity_id"),
        F.lit(None).cast("string").alias("role_id"),
        F.lit(None).cast("string").alias("resource_type"),
    )
    roles_from_edges = has_role_df.select(
        F.col("dst").alias("id"),
        F.lit("ROLE").alias("vertex_type"),
        F.col("source"),
        F.col("tenant_id"),
        F.split(F.col("dst"), ":").getItem(3).alias("entity_id"),
        F.split(F.col("dst"), ":").getItem(3).alias("role_id"),
        F.lit(None).cast("string").alias("resource_type"),
    )
    resources_from_access = accessed_df.select(
        F.col("dst").alias("id"),
        F.lit("RESOURCE").alias("vertex_type"),
        F.col("source"),
        F.col("tenant_id"),
        F.split(F.col("dst"), ":").getItem(4).alias("entity_id"),
        F.lit(None).cast("string").alias("role_id"),
        F.split(F.col("dst"), ":").getItem(3).alias("resource_type"),
    )
    # Also include tenant-scoped non-login resources observed in Silver (e.g. for CAN_ACCESS / inventory).
    resources_from_silver = (
        valid_silver.filter(
            F.col("resource_id").isNotNull()
            & F.col("resource_type").isNotNull()
            & (~F.coalesce(F.col("action"), F.lit("")).isin(*LOGIN_ACTIONS))
        )
        .select(
            _resource_vertex_id_expr().alias("id"),
            F.lit("RESOURCE").alias("vertex_type"),
            F.col("source"),
            F.col("tenant_id"),
            F.col("resource_id").alias("entity_id"),
            F.lit(None).cast("string").alias("role_id"),
            F.col("resource_type"),
        )
    )

    parts = [users_from_roles, users_from_access, roles_from_edges, resources_from_access, resources_from_silver]

    if permissions_df is not None:
        valid_perm = permissions_df.withColumn(
            "source", F.upper(F.trim(F.col("source")))
        ).withColumn(
            "tenant_id", F.lower(F.trim(F.col("tenant_id")))
        ).withColumn(
            "role_id", F.upper(F.trim(F.col("role_id")))
        ).withColumn(
            "resource_type", F.lower(F.trim(F.col("resource_type")))
        ).withColumn(
            "resource_id", F.lower(F.trim(F.col("resource_id")))
        ).filter(
            _valid_source_col()
            & _valid_tenant_col()
            & F.col("role_id").isNotNull()
            & (F.col("role_id") != F.lit("UNKNOWN"))
            & F.col("resource_id").isNotNull()
            & F.col("resource_type").isNotNull()
        )
        parts.append(
            valid_perm.select(
                _role_vertex_id_expr().alias("id"),
                F.lit("ROLE").alias("vertex_type"),
                F.col("source"),
                F.col("tenant_id"),
                F.col("role_id").alias("entity_id"),
                F.col("role_id"),
                F.lit(None).cast("string").alias("resource_type"),
            )
        )
        parts.append(
            valid_perm.select(
                _resource_vertex_id_expr().alias("id"),
                F.lit("RESOURCE").alias("vertex_type"),
                F.col("source"),
                F.col("tenant_id"),
                F.col("resource_id").alias("entity_id"),
                F.lit(None).cast("string").alias("role_id"),
                F.col("resource_type"),
            )
        )

    unioned = parts[0]
    for p in parts[1:]:
        unioned = unioned.unionByName(p)

    return (
        unioned.dropDuplicates(["id"])
        .withColumn("graphx_id", F.xxhash64(F.col("id")).cast("long"))
        .withColumn(
            "label",
            F.when(F.col("vertex_type") == "RESOURCE", F.concat_ws(":", F.col("resource_type"), F.col("entity_id")))
            .otherwise(F.col("entity_id")),
        )
        .select("id", "graphx_id", "vertex_type", "source", "tenant_id", "entity_id", "role_id", "resource_type", "label")
        .orderBy("id")
    )


def _validate_and_filter_edges(
    candidate_edges_df: DataFrame,
    vertices_df: DataFrame,
) -> Tuple[DataFrame, DataFrame]:
    """Validate candidate edges against vertices, tenant isolation, and provenance; reject invalid edges."""
    src_v = vertices_df.select(
        F.col("id").alias("_src_id"),
        F.col("source").alias("src_source"),
        F.col("tenant_id").alias("src_tenant_id"),
        F.col("graphx_id").alias("src_graphx_id"),
    )
    dst_v = vertices_df.select(
        F.col("id").alias("_dst_id"),
        F.col("source").alias("dst_source"),
        F.col("tenant_id").alias("dst_tenant_id"),
        F.col("graphx_id").alias("dst_graphx_id"),
    )

    joined = (
        candidate_edges_df.join(src_v, candidate_edges_df.src == src_v._src_id, how="left")
        .join(dst_v, candidate_edges_df.dst == dst_v._dst_id, how="left")
    )

    reason = (
        F.when(F.col("src").isNull() | F.col("dst").isNull(), F.lit("missing_endpoint"))
        .when(~F.col("relationship").isin(*EDGE_TYPES), F.lit("unknown_relationship"))
        .when(F.col("src") == F.col("dst"), F.lit("self_loop"))
        .when(F.col("_src_id").isNull() | F.col("_dst_id").isNull(), F.lit("dangling_endpoint"))
        .when(
            (F.col("source") != F.col("src_source"))
            | (F.col("source") != F.col("dst_source"))
            | (F.col("src_source") != F.col("dst_source")),
            F.lit("cross_source_relationship"),
        )
        .when(
            (F.col("tenant_id") != F.col("src_tenant_id"))
            | (F.col("tenant_id") != F.col("dst_tenant_id"))
            | (F.col("src_tenant_id") != F.col("dst_tenant_id")),
            F.lit("cross_tenant_relationship"),
        )
        .otherwise(F.lit(None).cast("string"))
    )

    classified = joined.withColumn("_rej", reason)
    rejected = classified.filter(F.col("_rej").isNotNull()).select(
        "src",
        "dst",
        "relationship",
        "source",
        "tenant_id",
        "src_tenant_id",
        "dst_tenant_id",
        "src_source",
        "dst_source",
        "sample_event_id",
        F.col("_rej").alias("rejection_reason"),
    )

    valid = (
        classified.filter(F.col("_rej").isNull())
        .dropDuplicates(["src", "dst", "relationship"])
        .select(
            "src",
            "dst",
            "src_graphx_id",
            "dst_graphx_id",
            "relationship",
            "source",
            "tenant_id",
            "is_authorized_edge",
            "event_count",
            "actions",
            "allowed_actions",
            "first_seen",
            "last_seen",
            "sample_event_id",
        )
        .orderBy("src", "dst", "relationship")
    )
    return valid, rejected


def build_graph(
    spark: SparkSession,
    silver_df: DataFrame,
    *,
    permissions_df: Optional[DataFrame] = None,
    rbac_policy: str = "minicrm",
    extra_candidate_edges_df: Optional[DataFrame] = None,
) -> Dict[str, Any]:
    """Construct validated GraphFrame and tracking metadata from Silver Parquet events."""
    from graphframes import GraphFrame

    normalized_df = normalize_silver_for_graph(silver_df)
    has_role_df, rejected_has_role = _build_has_role_candidates(normalized_df)
    accessed_df, rejected_accessed = _build_accessed_candidates(normalized_df)

    vertices_df = _build_vertices(has_role_df, accessed_df, permissions_df, normalized_df)
    role_vertices = vertices_df.filter(F.col("vertex_type") == "ROLE")
    resource_vertices = vertices_df.filter(F.col("vertex_type") == "RESOURCE")

    can_access_df, rejected_can_access, permission_scope_df = _build_can_access_candidates(
        spark,
        role_vertices_df=role_vertices,
        resource_vertices_df=resource_vertices,
        permissions_df=permissions_df,
        rbac_policy=rbac_policy,
    )

    candidate_edges = has_role_df.unionByName(accessed_df).unionByName(can_access_df)
    if extra_candidate_edges_df is not None:
        candidate_edges = candidate_edges.unionByName(extra_candidate_edges_df)

    valid_edges_df, rejected_graph_edges = _validate_and_filter_edges(candidate_edges, vertices_df)

    rejected_relationships_df = (
        rejected_has_role.unionByName(rejected_accessed)
        .unionByName(rejected_can_access)
        .unionByName(rejected_graph_edges)
        .orderBy("source", "tenant_id", "relationship", "src", "dst", "rejection_reason")
    )

    # Truncate deep Catalyst query plans before GraphFrames motif/degree operations.
    vertices_df = vertices_df.localCheckpoint(eager=True)
    valid_edges_df = valid_edges_df.localCheckpoint(eager=True)
    rejected_relationships_df = rejected_relationships_df.localCheckpoint(eager=True)
    permission_scope_df = permission_scope_df.localCheckpoint(eager=True)

    graph = GraphFrame(vertices_df, valid_edges_df)
    return {
        "graph": graph,
        "vertices": vertices_df,
        "edges": valid_edges_df,
        "rejected_relationships": rejected_relationships_df,
        "permission_scope": permission_scope_df,
        "normalized_silver": normalized_df,
    }


def analyze_degrees(graph: Any) -> DataFrame:
    """Compute in-degree, out-degree, total degree, and relationship-specific fan-in/fan-out metrics."""
    vertices = graph.vertices
    in_deg = graph.inDegrees.withColumnRenamed("inDegree", "in_degree")
    out_deg = graph.outDegrees.withColumnRenamed("outDegree", "out_degree")
    tot_deg = graph.degrees.withColumnRenamed("degree", "degree")

    accessed_in = (
        graph.edges.filter(F.col("relationship") == "ACCESSED")
        .groupBy(F.col("dst").alias("id"))
        .agg(F.countDistinct("src").cast("long").alias("accessed_distinct_users"))
    )
    role_out = (
        graph.edges.filter(F.col("relationship") == "HAS_ROLE")
        .groupBy(F.col("src").alias("id"))
        .agg(F.countDistinct("dst").cast("long").alias("assigned_role_count"))
    )

    return (
        vertices.join(in_deg, on="id", how="left")
        .join(out_deg, on="id", how="left")
        .join(tot_deg, on="id", how="left")
        .join(accessed_in, on="id", how="left")
        .join(role_out, on="id", how="left")
        .select(
            "id",
            "graphx_id",
            "vertex_type",
            "source",
            "tenant_id",
            "entity_id",
            F.coalesce(F.col("in_degree"), F.lit(0)).cast("long").alias("in_degree"),
            F.coalesce(F.col("out_degree"), F.lit(0)).cast("long").alias("out_degree"),
            F.coalesce(F.col("degree"), F.lit(0)).cast("long").alias("degree"),
            F.coalesce(F.col("accessed_distinct_users"), F.lit(0)).cast("long").alias("accessed_distinct_users"),
            F.coalesce(F.col("assigned_role_count"), F.lit(0)).cast("long").alias("assigned_role_count"),
        )
        .orderBy("id")
    )


def analyze_motifs(graph: Any) -> DataFrame:
    """Run GraphFrames motif finding for (USER)-[HAS_ROLE]->(ROLE) and (USER)-[ACCESSED]->(RESOURCE)."""
    raw_motifs = graph.find("(u)-[hr]->(r); (u)-[acc]->(res)").filter(
        (F.col("hr.relationship") == "HAS_ROLE") & (F.col("acc.relationship") == "ACCESSED")
    )

    can_access = graph.edges.filter(F.col("relationship") == "CAN_ACCESS").select(
        F.col("src").alias("_ca_role"),
        F.col("dst").alias("_ca_res"),
        F.col("allowed_actions").alias("authorized_actions"),
    )

    joined = raw_motifs.join(
        can_access,
        (F.col("r.id") == can_access._ca_role) & (F.col("res.id") == can_access._ca_res),
        how="left",
    )

    auth_actions = F.coalesce(F.col("authorized_actions"), F.array().cast(ArrayType(StringType())))
    unauth_actions = F.array_except(F.col("acc.actions"), auth_actions)

    return joined.select(
        F.col("u.source").alias("source"),
        F.col("u.tenant_id").alias("tenant_id"),
        F.col("u.id").alias("user_vertex_id"),
        F.col("u.entity_id").alias("user_id"),
        F.col("r.id").alias("role_vertex_id"),
        F.col("r.entity_id").alias("role_id"),
        F.col("res.id").alias("resource_vertex_id"),
        F.col("res.resource_type").alias("resource_type"),
        F.col("res.entity_id").alias("resource_id"),
        F.col("acc.actions").alias("observed_actions"),
        F.col("acc.event_count").alias("access_event_count"),
        F.col("_ca_role").isNotNull().alias("role_can_access_resource"),
        auth_actions.alias("authorized_actions"),
        unauth_actions.alias("unauthorized_actions"),
        (F.col("_ca_role").isNotNull() & (F.size(unauth_actions) == 0)).alias("is_authorized_for_role"),
    ).orderBy("user_vertex_id", "role_vertex_id", "resource_vertex_id")


def _build_signal_df(df: DataFrame) -> DataFrame:
    return df.select(
        F.sha2(
            F.concat_ws(
                "|",
                F.col("signal_type"),
                F.col("source"),
                F.col("tenant_id"),
                F.col("vertex_id"),
                F.col("details"),
            ),
            256,
        ).alias("signal_id"),
        F.col("signal_type"),
        F.lit("REVIEW_SIGNAL").alias("classification"),
        F.col("severity"),
        F.col("source"),
        F.col("tenant_id"),
        F.col("vertex_id"),
        F.col("entity_id"),
        F.col("metric_value").cast("long").alias("metric_value"),
        F.col("details"),
        F.lit(REVIEW_NOTE).alias("review_note"),
    )


def detect_anomalies(
    spark: SparkSession,
    *,
    graph: Any,
    degrees_df: DataFrame,
    motifs_df: DataFrame,
    rejected_relationships_df: DataFrame,
    permission_scope_df: DataFrame,
    high_fanin_threshold: int = 10,
) -> DataFrame:
    """Detect anomaly review signals: multi-role users, cross-tenant links, unauthorized access, and >10 user fan-in."""
    signals: List[DataFrame] = []

    # 1. Multiple role assignments per user within the same (source, tenant_id).
    multi_role = (
        degrees_df.filter((F.col("vertex_type") == "USER") & (F.col("assigned_role_count") > 1))
        .select(
            F.lit("MULTIPLE_ROLE_ASSIGNMENTS").alias("signal_type"),
            F.lit("MEDIUM").alias("severity"),
            F.col("source"),
            F.col("tenant_id"),
            F.col("id").alias("vertex_id"),
            F.col("entity_id"),
            F.col("assigned_role_count").alias("metric_value"),
            F.concat(
                F.lit("User assigned "),
                F.col("assigned_role_count").cast("string"),
                F.lit(" distinct roles in tenant"),
            ).alias("details"),
        )
    )
    signals.append(_build_signal_df(multi_role))

    # 2a. Explicit cross-tenant edges rejected during graph construction.
    cross_tenant_edges = (
        rejected_relationships_df.filter(F.col("rejection_reason") == "cross_tenant_relationship")
        .select(
            F.lit("CROSS_TENANT_RELATIONSHIP").alias("signal_type"),
            F.lit("HIGH").alias("severity"),
            F.coalesce(F.col("source"), F.lit("UNKNOWN")).alias("source"),
            F.coalesce(F.col("tenant_id"), F.lit("unknown")).alias("tenant_id"),
            F.coalesce(F.col("src"), F.lit("unknown")).alias("vertex_id"),
            F.coalesce(F.col("dst"), F.lit("unknown")).alias("entity_id"),
            F.lit(1).cast("long").alias("metric_value"),
            F.concat(
                F.lit("Rejected cross-tenant "),
                F.coalesce(F.col("relationship"), F.lit("UNKNOWN")),
                F.lit(" edge from "),
                F.coalesce(F.col("src_tenant_id"), F.lit("unknown")),
                F.lit(" to "),
                F.coalesce(F.col("dst_tenant_id"), F.lit("unknown")),
            ).alias("details"),
        )
    )
    signals.append(_build_signal_df(cross_tenant_edges))

    # 2b. Raw resource UUID observed across multiple tenants within the same provenance source.
    cross_tenant_resources = (
        graph.vertices.filter(F.col("vertex_type") == "RESOURCE")
        .groupBy("source", "resource_type", "entity_id")
        .agg(
            F.countDistinct("tenant_id").cast("long").alias("tenant_count"),
            F.array_sort(F.collect_set("tenant_id")).alias("tenants"),
            F.min("id").alias("vertex_id"),
        )
        .filter(F.col("tenant_count") > 1)
        .select(
            F.lit("CROSS_TENANT_RELATIONSHIP").alias("signal_type"),
            F.lit("HIGH").alias("severity"),
            F.col("source"),
            F.concat_ws(",", F.col("tenants")).alias("tenant_id"),
            F.col("vertex_id"),
            F.col("entity_id"),
            F.col("tenant_count").alias("metric_value"),
            F.concat(
                F.lit("Resource "),
                F.col("resource_type"),
                F.lit(":"),
                F.col("entity_id"),
                F.lit(" referenced across "),
                F.col("tenant_count").cast("string"),
                F.lit(" tenants"),
            ).alias("details"),
        )
    )
    signals.append(_build_signal_df(cross_tenant_resources))

    # 3. Unauthorized resource access where permission data is available.
    has_scope = len(permission_scope_df.take(1)) > 0
    if has_scope:
        scope_has_granular_keys = permission_scope_df.filter(
            F.col("role_id").isNotNull() & F.col("resource_type").isNotNull()
        ).limit(1).count() > 0

        if scope_has_granular_keys:
            scoped_motifs = motifs_df.join(
                permission_scope_df.select("source", "tenant_id", "role_id", "resource_type").distinct(),
                on=["source", "tenant_id", "role_id", "resource_type"],
                how="inner",
            )
        else:
            scoped_motifs = motifs_df.join(
                permission_scope_df.select("source", "tenant_id").distinct(),
                on=["source", "tenant_id"],
                how="inner",
            )

        unauth = (
            scoped_motifs.groupBy(
                "source",
                "tenant_id",
                "user_vertex_id",
                "user_id",
                "resource_vertex_id",
                "resource_type",
                "resource_id",
            )
            .agg(
                F.max(F.when(F.col("is_authorized_for_role"), 1).otherwise(0)).alias("any_role_authorized"),
                F.array_sort(F.array_distinct(F.flatten(F.collect_list("observed_actions")))).alias("actions"),
                F.array_sort(F.collect_set("role_id")).alias("roles"),
                F.max("access_event_count").cast("long").alias("access_count"),
            )
            .filter(F.col("any_role_authorized") == 0)
            .select(
                F.lit("UNAUTHORIZED_RESOURCE_ACCESS").alias("signal_type"),
                F.lit("HIGH").alias("severity"),
                F.col("source"),
                F.col("tenant_id"),
                F.col("user_vertex_id").alias("vertex_id"),
                F.col("resource_vertex_id").alias("entity_id"),
                F.col("access_count").alias("metric_value"),
                F.concat(
                    F.lit("Roles ["),
                    F.concat_ws(",", F.col("roles")),
                    F.lit("] lack CAN_ACCESS for "),
                    F.col("resource_type"),
                    F.lit(" actions ["),
                    F.concat_ws(",", F.col("actions")),
                    F.lit("]"),
                ).alias("details"),
            )
        )
        signals.append(_build_signal_df(unauth))

    # 4. Resources accessed by more than N distinct users (default > 10).
    high_fanin = (
        degrees_df.filter(
            (F.col("vertex_type") == "RESOURCE") & (F.col("accessed_distinct_users") > F.lit(high_fanin_threshold))
        )
        .select(
            F.lit("HIGH_FANIN_RESOURCE_ACCESS").alias("signal_type"),
            F.lit("MEDIUM").alias("severity"),
            F.col("source"),
            F.col("tenant_id"),
            F.col("id").alias("vertex_id"),
            F.col("entity_id"),
            F.col("accessed_distinct_users").alias("metric_value"),
            F.concat(
                F.lit("Resource accessed by "),
                F.col("accessed_distinct_users").cast("string"),
                F.lit(f" distinct users (threshold > {high_fanin_threshold})"),
            ).alias("details"),
        )
    )
    signals.append(_build_signal_df(high_fanin))

    combined = spark.createDataFrame([], schema=ANOMALY_SCHEMA)
    for sig in signals:
        combined = combined.unionByName(sig)
    return combined.dropDuplicates(["signal_id"]).orderBy("signal_type", "source", "tenant_id", "vertex_id")


def export_graph_snapshot(
    *,
    output_base: str,
    snapshot_id: str,
    vertices_df: DataFrame,
    edges_df: DataFrame,
    rejected_relationships_df: DataFrame,
    degrees_df: DataFrame,
    motifs_df: DataFrame,
    anomalies_df: DataFrame,
) -> Dict[str, Any]:
    """Export deterministic GraphFrames and GraphX-reusable Parquet snapshot artifacts."""
    base = f"{output_base.rstrip('/')}/snapshots/{snapshot_id}"
    paths = {
        "vertices": f"{base}/vertices",
        "edges": f"{base}/edges",
        "rejected_relationships": f"{base}/rejected_relationships",
        "degrees": f"{base}/analytics/degrees",
        "motifs": f"{base}/analytics/motifs",
        "anomalies": f"{base}/analytics/anomalies",
    }

    vertices_df.orderBy("id").write.mode("overwrite").parquet(paths["vertices"])
    edges_df.orderBy("src", "dst", "relationship").write.mode("overwrite").parquet(paths["edges"])
    rejected_relationships_df.orderBy(
        "source", "tenant_id", "relationship", "src", "dst", "rejection_reason"
    ).write.mode("overwrite").parquet(paths["rejected_relationships"])
    degrees_df.orderBy("id").write.mode("overwrite").parquet(paths["degrees"])
    motifs_df.orderBy("user_vertex_id", "role_vertex_id", "resource_vertex_id").write.mode("overwrite").parquet(
        paths["motifs"]
    )
    anomalies_df.orderBy("signal_type", "source", "tenant_id", "vertex_id").write.mode("overwrite").parquet(
        paths["anomalies"]
    )

    return {
        "snapshot_id": snapshot_id,
        "snapshot_base": base,
        "paths": paths,
        "counts": {
            "vertices": vertices_df.count(),
            "edges": edges_df.count(),
            "rejected_relationships": rejected_relationships_df.count(),
            "degrees": degrees_df.count(),
            "motifs": motifs_df.count(),
            "anomalies": anomalies_df.count(),
        },
    }


def run_graph_analytics(
    spark: SparkSession,
    *,
    silver_input_path: str,
    output_base: str,
    snapshot_id: str = "latest",
    permissions_path: Optional[str] = None,
    rbac_policy: str = "minicrm",
    high_fanin_threshold: int = 10,
    source_filter: Optional[str] = None,
    tenant_filter: Optional[str] = None,
) -> Dict[str, Any]:
    """End-to-end CRM-19 pipeline: Silver Parquet -> GraphFrame -> analytics -> Parquet snapshot."""
    silver_df = read_silver_events(
        spark,
        silver_input_path,
        source_filter=source_filter,
        tenant_filter=tenant_filter,
    )
    permissions_df = None
    if permissions_path:
        permissions_df = spark.read.schema(get_permissions_schema()).json(permissions_path)

    built = build_graph(
        spark,
        silver_df,
        permissions_df=permissions_df,
        rbac_policy=rbac_policy,
    )
    graph = built["graph"]
    vertices_df = built["vertices"]
    edges_df = built["edges"]
    rejected_df = built["rejected_relationships"]
    permission_scope_df = built["permission_scope"]

    degrees_df = analyze_degrees(graph).localCheckpoint(eager=True)
    motifs_df = analyze_motifs(graph).localCheckpoint(eager=True)
    anomalies_df = detect_anomalies(
        spark,
        graph=graph,
        degrees_df=degrees_df,
        motifs_df=motifs_df,
        rejected_relationships_df=rejected_df,
        permission_scope_df=permission_scope_df,
        high_fanin_threshold=high_fanin_threshold,
    ).localCheckpoint(eager=True)

    snapshot_summary = export_graph_snapshot(
        output_base=output_base,
        snapshot_id=snapshot_id,
        vertices_df=vertices_df,
        edges_df=edges_df,
        rejected_relationships_df=rejected_df,
        degrees_df=degrees_df,
        motifs_df=motifs_df,
        anomalies_df=anomalies_df,
    )

    vertex_breakdown = {
        row["vertex_type"]: row["count"]
        for row in vertices_df.groupBy("vertex_type").count().collect()
    }
    edge_breakdown = {
        row["relationship"]: row["count"]
        for row in edges_df.groupBy("relationship").count().collect()
    }
    anomaly_breakdown = {
        row["signal_type"]: row["count"]
        for row in anomalies_df.groupBy("signal_type").count().collect()
    }

    return {
        **snapshot_summary,
        "vertex_breakdown": vertex_breakdown,
        "edge_breakdown": edge_breakdown,
        "anomaly_breakdown": anomaly_breakdown,
        "rbac_policy": rbac_policy,
        "high_fanin_threshold": high_fanin_threshold,
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="minicrm-graphframes-analytics",
        description="MiniCRM GraphFrames & Graph Analytics pipeline over CRM-17 Silver Parquet.",
    )
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("GRAPHFRAMES_APP_NAME", "MiniCRM-GraphFrames-Analytics"))
    p.add_argument("--silver-input", default=os.getenv("SILVER_INPUT_PATH", "s3a://minicrm-datalake/silver/saas_events"))
    p.add_argument("--output-base", default=os.getenv("GRAPH_OUTPUT_BASE", "s3a://minicrm-datalake/graphs/graphframes"))
    p.add_argument("--snapshot-id", default=os.getenv("GRAPH_SNAPSHOT_ID", "latest"))
    p.add_argument("--permissions-path", default=os.getenv("GRAPH_PERMISSIONS_PATH", "") or None)
    p.add_argument("--rbac-policy", default=os.getenv("GRAPH_RBAC_POLICY", "minicrm"), choices=["minicrm", "none"])
    p.add_argument("--high-fanin-threshold", type=int, default=int(os.getenv("GRAPH_HIGH_FANIN_THRESHOLD", "10")))
    p.add_argument("--source", default=None, help="Optional source filter (REAL or SIMULATED).")
    p.add_argument("--tenant-id", default=None, help="Optional tenant UUID filter.")
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    spark = create_graphframes_spark_session(args.master, args.app_name)
    try:
        summary = run_graph_analytics(
            spark,
            silver_input_path=args.silver_input,
            output_base=args.output_base,
            snapshot_id=args.snapshot_id,
            permissions_path=args.permissions_path,
            rbac_policy=args.rbac_policy,
            high_fanin_threshold=args.high_fanin_threshold,
            source_filter=args.source,
            tenant_filter=args.tenant_id,
        )
        print(json.dumps(summary, indent=2, default=str))
    finally:
        spark.stop()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
