from __future__ import annotations

import argparse
import json
import logging
import os
from pathlib import Path
import sys
from typing import Any, Dict, List, Optional, Tuple

from pyspark.sql import DataFrame, SparkSession, functions as F
from pyspark.sql.types import ArrayType, LongType, StringType, StructField, StructType, TimestampType

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from bigdata.common import (
    EDGE_TYPES,
    LOGIN_ACTIONS,
    MINICRM_RBAC_PERMISSIONS,
    UUID_REGEX,
    VALID_ROLES,
    VALID_SOURCES,
    create_spark_session,
    get_permissions_schema,
)

logger = logging.getLogger("minicrm.part6_graphframes")
REVIEW_NOTE = "Potential anomaly signal for review; not a confirmed security violation."

CANDIDATE_EDGE_SCHEMA = StructType(
    [
        StructField("src", StringType(), True),
        StructField("dst", StringType(), True),
        StructField("relationship", StringType(), True),
        StructField("source", StringType(), True),
        StructField("tenant_id", StringType(), True),
        StructField("is_authorized_edge", StringType(), True),
    ]
)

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


def create_graphframes_spark_session(master: str, app_name: str, *, checkpoint_dir: Optional[str] = None, **kwargs: Any) -> SparkSession:
    return create_spark_session(
        master,
        app_name,
        kind="graphframes",
        shuffle_partitions=int(os.getenv("GRAPH_SHUFFLE_PARTITIONS", "4")),
        checkpoint_dir=checkpoint_dir or os.getenv("GRAPH_CHECKPOINT_DIR", "/tmp/minicrm-checkpoints/graphframes"),
        **kwargs,
    )


def _valid_src():
    return F.col("source").isin(*VALID_SOURCES)


def _valid_tenant():
    return F.col("tenant_id").isNotNull() & (F.col("tenant_id") != F.lit("global")) & F.col("tenant_id").rlike(UUID_REGEX)


def _valid_user():
    return F.col("user_id").isNotNull() & F.col("user_id").rlike(UUID_REGEX)


def _uid_expr():
    return F.concat_ws(":", F.col("source"), F.col("tenant_id"), F.lit("USER"), F.col("user_id"))


def _rid_expr():
    return F.concat_ws(":", F.col("source"), F.col("tenant_id"), F.lit("ROLE"), F.col("role_id"))


def _resid_expr():
    return F.concat_ws(":", F.col("source"), F.col("tenant_id"), F.lit("RESOURCE"), F.col("resource_type"), F.col("resource_id"))


def _reject_rows(df: DataFrame, src_expr: Any, dst_expr: Any, rel: str, reason: Any) -> DataFrame:
    return df.select(
        src_expr.cast("string").alias("src"),
        dst_expr.cast("string").alias("dst"),
        F.lit(rel).alias("relationship"),
        F.col("source").cast("string").alias("source"),
        F.col("tenant_id").cast("string").alias("tenant_id"),
        F.col("tenant_id").cast("string").alias("src_tenant_id"),
        F.col("tenant_id").cast("string").alias("dst_tenant_id"),
        F.col("source").cast("string").alias("src_source"),
        F.col("source").cast("string").alias("dst_source"),
        F.col("event_id").cast("string").alias("sample_event_id"),
        reason.cast("string").alias("rejection_reason"),
    )


def build_graph(
    spark: SparkSession,
    silver_df: DataFrame,
    *,
    permissions_df: Optional[DataFrame] = None,
    rbac_policy: str = "minicrm",
    extra_candidate_edges_df: Optional[DataFrame] = None,
) -> Dict[str, Any]:
    """Construct validated tenant-isolated GraphFrame (USER/ROLE/RESOURCE, HAS_ROLE/CAN_ACCESS/ACCESSED)."""
    from graphframes import GraphFrame

    norm = (
        silver_df.withColumn("source", F.coalesce(F.nullif(F.upper(F.trim(F.col("source"))), F.lit("")), F.lit("UNKNOWN")))
        .withColumn("tenant_id", F.nullif(F.lower(F.trim(F.col("tenant_id"))), F.lit("")))
        .withColumn("user_id", F.nullif(F.lower(F.trim(F.col("user_id"))), F.lit("")))
        .withColumn("role_id", F.coalesce(F.nullif(F.upper(F.trim(F.col("role_id"))), F.lit("")), F.lit("UNKNOWN")))
        .withColumn("resource_id", F.nullif(F.lower(F.trim(F.col("resource_id"))), F.lit("")))
        .withColumn("resource_type", F.nullif(F.lower(F.trim(F.col("resource_type"))), F.lit("")))
        .withColumn("action", F.nullif(F.lower(F.trim(F.col("action"))), F.lit("")))
        .withColumn("status", F.nullif(F.upper(F.trim(F.col("status"))), F.lit("")))
        .withColumn("event_timestamp", F.coalesce(F.col("event_timestamp"), F.expr("try_to_timestamp(event_time)")))
    )

    hr_reason = (
        F.when(~_valid_src(), F.lit("invalid_source_provenance"))
        .when(~_valid_tenant(), F.lit("invalid_tenant_context"))
        .when(~_valid_user(), F.lit("missing_or_invalid_user_id"))
        .when(F.col("role_id").isNull() | (F.col("role_id") == F.lit("UNKNOWN")), F.lit("invalid_role_id"))
        .otherwise(F.lit(None).cast("string"))
    )
    hr_cls = norm.withColumn("_rej", hr_reason)
    rej_hr = _reject_rows(hr_cls.filter(F.col("_rej").isNotNull()), _uid_expr(), _rid_expr(), "HAS_ROLE", F.col("_rej"))
    has_role = (
        hr_cls.filter(F.col("_rej").isNull())
        .groupBy("source", "tenant_id", "user_id", "role_id")
        .agg(F.count("*").cast("long").alias("event_count"), F.min("event_timestamp").alias("first_seen"), F.max("event_timestamp").alias("last_seen"), F.min("event_id").alias("sample_event_id"))
        .select(
            _uid_expr().alias("src"), _rid_expr().alias("dst"), F.lit("HAS_ROLE").alias("relationship"),
            F.col("source"), F.col("tenant_id"), F.lit(False).alias("is_authorized_edge"), F.col("event_count"),
            F.array().cast(ArrayType(StringType())).alias("actions"), F.array().cast(ArrayType(StringType())).alias("allowed_actions"),
            F.col("first_seen"), F.col("last_seen"), F.col("sample_event_id"),
        )
    )

    acc_scope = norm.filter((F.col("status") == F.lit("SUCCESS")) & (~F.coalesce(F.col("action"), F.lit("")).isin(*LOGIN_ACTIONS)))
    acc_reason = (
        F.when(~_valid_src(), F.lit("invalid_source_provenance"))
        .when(~_valid_tenant(), F.lit("invalid_tenant_context"))
        .when(~_valid_user(), F.lit("missing_or_invalid_user_id"))
        .when(F.col("resource_id").isNull() | F.col("resource_type").isNull(), F.lit("missing_resource_identifier"))
        .otherwise(F.lit(None).cast("string"))
    )
    acc_cls = acc_scope.withColumn("_rej", acc_reason)
    rej_acc = _reject_rows(acc_cls.filter(F.col("_rej").isNotNull()), _uid_expr(), _resid_expr(), "ACCESSED", F.col("_rej"))
    accessed = (
        acc_cls.filter(F.col("_rej").isNull())
        .groupBy("source", "tenant_id", "user_id", "resource_type", "resource_id")
        .agg(F.count("*").cast("long").alias("event_count"), F.array_sort(F.collect_set("action")).alias("actions"), F.min("event_timestamp").alias("first_seen"), F.max("event_timestamp").alias("last_seen"), F.min("event_id").alias("sample_event_id"))
        .select(
            _uid_expr().alias("src"), _resid_expr().alias("dst"), F.lit("ACCESSED").alias("relationship"),
            F.col("source"), F.col("tenant_id"), F.lit(False).alias("is_authorized_edge"), F.col("event_count"),
            F.col("actions"), F.array().cast(ArrayType(StringType())).alias("allowed_actions"),
            F.col("first_seen"), F.col("last_seen"), F.col("sample_event_id"),
        )
    )

    valid_silver = norm.filter(_valid_src() & _valid_tenant())
    v_parts = [
        has_role.select(F.col("src").alias("id"), F.lit("USER").alias("vertex_type"), "source", "tenant_id", F.split(F.col("src"), ":").getItem(3).alias("entity_id"), F.lit(None).cast("string").alias("role_id"), F.lit(None).cast("string").alias("resource_type")),
        accessed.select(F.col("src").alias("id"), F.lit("USER").alias("vertex_type"), "source", "tenant_id", F.split(F.col("src"), ":").getItem(3).alias("entity_id"), F.lit(None).cast("string").alias("role_id"), F.lit(None).cast("string").alias("resource_type")),
        has_role.select(F.col("dst").alias("id"), F.lit("ROLE").alias("vertex_type"), "source", "tenant_id", F.split(F.col("dst"), ":").getItem(3).alias("entity_id"), F.split(F.col("dst"), ":").getItem(3).alias("role_id"), F.lit(None).cast("string").alias("resource_type")),
        accessed.select(F.col("dst").alias("id"), F.lit("RESOURCE").alias("vertex_type"), "source", "tenant_id", F.split(F.col("dst"), ":").getItem(4).alias("entity_id"), F.lit(None).cast("string").alias("role_id"), F.split(F.col("dst"), ":").getItem(3).alias("resource_type")),
        valid_silver.filter(F.col("resource_id").isNotNull() & F.col("resource_type").isNotNull() & (~F.coalesce(F.col("action"), F.lit("")).isin(*LOGIN_ACTIONS)))
        .select(_resid_expr().alias("id"), F.lit("RESOURCE").alias("vertex_type"), "source", "tenant_id", F.col("resource_id").alias("entity_id"), F.lit(None).cast("string").alias("role_id"), "resource_type"),
    ]
    if permissions_df is not None:
        vp = (
            permissions_df.withColumn("source", F.upper(F.trim(F.col("source")))).withColumn("tenant_id", F.lower(F.trim(F.col("tenant_id"))))
            .withColumn("role_id", F.upper(F.trim(F.col("role_id")))).withColumn("resource_type", F.lower(F.trim(F.col("resource_type"))))
            .withColumn("resource_id", F.lower(F.trim(F.col("resource_id"))))
            .filter(_valid_src() & _valid_tenant() & F.col("role_id").isNotNull() & (F.col("role_id") != F.lit("UNKNOWN")) & F.col("resource_id").isNotNull() & F.col("resource_type").isNotNull())
        )
        v_parts.append(vp.select(_rid_expr().alias("id"), F.lit("ROLE").alias("vertex_type"), "source", "tenant_id", F.col("role_id").alias("entity_id"), "role_id", F.lit(None).cast("string").alias("resource_type")))
        v_parts.append(vp.select(_resid_expr().alias("id"), F.lit("RESOURCE").alias("vertex_type"), "source", "tenant_id", F.col("resource_id").alias("entity_id"), F.lit(None).cast("string").alias("role_id"), "resource_type"))

    unioned_v = v_parts[0]
    for p in v_parts[1:]:
        unioned_v = unioned_v.unionByName(p)
    vertices_df = (
        unioned_v.dropDuplicates(["id"])
        .withColumn("graphx_id", F.xxhash64(F.col("id")).cast("long"))
        .withColumn("label", F.when(F.col("vertex_type") == "RESOURCE", F.concat_ws(":", F.col("resource_type"), F.col("entity_id"))).otherwise(F.col("entity_id")))
        .select("id", "graphx_id", "vertex_type", "source", "tenant_id", "entity_id", "role_id", "resource_type", "label")
        .orderBy("id")
    )

    scope_schema = StructType([StructField("source", StringType(), False), StructField("tenant_id", StringType(), False), StructField("role_id", StringType(), True), StructField("resource_type", StringType(), True)])
    empty_edge = spark.createDataFrame([], schema=has_role.schema)
    rej_ca = spark.createDataFrame([], schema=REJECTED_EDGE_SCHEMA)
    perm_scope = spark.createDataFrame([], schema=scope_schema)

    if permissions_df is not None:
        np = (
            permissions_df.withColumn("source", F.coalesce(F.nullif(F.upper(F.trim(F.col("source"))), F.lit("")), F.lit("UNKNOWN")))
            .withColumn("tenant_id", F.nullif(F.lower(F.trim(F.col("tenant_id"))), F.lit("")))
            .withColumn("role_id", F.coalesce(F.nullif(F.upper(F.trim(F.col("role_id"))), F.lit("")), F.lit("UNKNOWN")))
            .withColumn("resource_type", F.nullif(F.lower(F.trim(F.col("resource_type"))), F.lit("")))
            .withColumn("resource_id", F.nullif(F.lower(F.trim(F.col("resource_id"))), F.lit("")))
            .withColumn("allowed_actions", F.coalesce(F.col("allowed_actions"), F.array().cast(ArrayType(StringType()))))
        )
        p_rej = (
            F.when(~_valid_src(), F.lit("invalid_source_provenance")).when(~_valid_tenant(), F.lit("invalid_tenant_context"))
            .when(F.col("role_id").isNull() | (F.col("role_id") == F.lit("UNKNOWN")), F.lit("invalid_role_id"))
            .when(F.col("resource_id").isNull() | F.col("resource_type").isNull(), F.lit("missing_resource_identifier"))
            .when(F.size(F.col("allowed_actions")) == 0, F.lit("empty_allowed_actions")).otherwise(F.lit(None).cast("string"))
        )
        p_cls = np.withColumn("_rej", p_rej).withColumn("event_id", F.lit(None).cast("string"))
        rej_ca = _reject_rows(p_cls.filter(F.col("_rej").isNotNull()), _rid_expr(), _resid_expr(), "CAN_ACCESS", F.col("_rej"))
        vp = p_cls.filter(F.col("_rej").isNull())
        can_access = vp.select(
            _rid_expr().alias("src"), _resid_expr().alias("dst"), F.lit("CAN_ACCESS").alias("relationship"),
            "source", "tenant_id", F.lit(True).alias("is_authorized_edge"), F.lit(1).cast("long").alias("event_count"),
            F.array().cast(ArrayType(StringType())).alias("actions"), F.array_sort(F.array_distinct(F.col("allowed_actions"))).alias("allowed_actions"),
            F.lit(None).cast(TimestampType()).alias("first_seen"), F.lit(None).cast(TimestampType()).alias("last_seen"), F.lit(None).cast("string").alias("sample_event_id"),
        )
        perm_scope = vp.select("source", "tenant_id").distinct().withColumn("role_id", F.lit(None).cast("string")).withColumn("resource_type", F.lit(None).cast("string"))
    elif rbac_policy.strip().lower() == "minicrm":
        policy_df = spark.createDataFrame(
            [(r, rt, list(acts)) for r, m in MINICRM_RBAC_PERMISSIONS.items() for rt, acts in m.items()],
            schema=StructType([StructField("role_id", StringType(), False), StructField("resource_type", StringType(), False), StructField("allowed_actions", ArrayType(StringType()), False)]),
        )
        roles_sc = vertices_df.filter((F.col("vertex_type") == "ROLE") & F.col("role_id").isin(*VALID_ROLES)).select("source", "tenant_id", "role_id").distinct()
        res_sc = vertices_df.filter(F.col("vertex_type") == "RESOURCE").select("source", "tenant_id", "resource_type", "entity_id").distinct()
        can_access = (
            roles_sc.join(res_sc, on=["source", "tenant_id"], how="inner").join(policy_df, on=["role_id", "resource_type"], how="inner")
            .select(
                _rid_expr().alias("src"),
                F.concat_ws(":", F.col("source"), F.col("tenant_id"), F.lit("RESOURCE"), F.col("resource_type"), F.col("entity_id")).alias("dst"),
                F.lit("CAN_ACCESS").alias("relationship"), "source", "tenant_id", F.lit(True).alias("is_authorized_edge"),
                F.lit(1).cast("long").alias("event_count"), F.array().cast(ArrayType(StringType())).alias("actions"),
                F.array_sort(F.col("allowed_actions")).alias("allowed_actions"),
                F.lit(None).cast(TimestampType()).alias("first_seen"), F.lit(None).cast(TimestampType()).alias("last_seen"), F.lit(None).cast("string").alias("sample_event_id"),
            )
        )
        known_rts = spark.createDataFrame([(rt,) for rt in sorted({rt for m in MINICRM_RBAC_PERMISSIONS.values() for rt in m})], schema=StructType([StructField("resource_type", StringType(), False)]))
        perm_scope = roles_sc.crossJoin(known_rts)
    else:
        can_access = empty_edge

    candidates = has_role.unionByName(accessed).unionByName(can_access)
    if extra_candidate_edges_df is not None:
        candidates = candidates.unionByName(extra_candidate_edges_df)

    src_v = vertices_df.select(F.col("id").alias("_src_id"), F.col("source").alias("src_source"), F.col("tenant_id").alias("src_tenant_id"), F.col("graphx_id").alias("src_graphx_id"))
    dst_v = vertices_df.select(F.col("id").alias("_dst_id"), F.col("source").alias("dst_source"), F.col("tenant_id").alias("dst_tenant_id"), F.col("graphx_id").alias("dst_graphx_id"))
    edge_cls = candidates.join(src_v, candidates.src == src_v._src_id, how="left").join(dst_v, candidates.dst == dst_v._dst_id, how="left").withColumn(
        "_rej",
        F.when(F.col("src").isNull() | F.col("dst").isNull(), F.lit("missing_endpoint"))
        .when(~F.col("relationship").isin(*EDGE_TYPES), F.lit("unknown_relationship"))
        .when(F.col("src") == F.col("dst"), F.lit("self_loop"))
        .when(F.col("_src_id").isNull() | F.col("_dst_id").isNull(), F.lit("dangling_endpoint"))
        .when((F.col("source") != F.col("src_source")) | (F.col("source") != F.col("dst_source")) | (F.col("src_source") != F.col("dst_source")), F.lit("cross_source_relationship"))
        .when((F.col("tenant_id") != F.col("src_tenant_id")) | (F.col("tenant_id") != F.col("dst_tenant_id")) | (F.col("src_tenant_id") != F.col("dst_tenant_id")), F.lit("cross_tenant_relationship"))
        .otherwise(F.lit(None).cast("string")),
    )
    rej_edges = edge_cls.filter(F.col("_rej").isNotNull()).select("src", "dst", "relationship", "source", "tenant_id", "src_tenant_id", "dst_tenant_id", "src_source", "dst_source", "sample_event_id", F.col("_rej").alias("rejection_reason"))
    valid_edges = (
        edge_cls.filter(F.col("_rej").isNull())
        .dropDuplicates(["src", "dst", "relationship"])
        .select("src", "dst", "src_graphx_id", "dst_graphx_id", "relationship", "source", "tenant_id", "is_authorized_edge", "event_count", "actions", "allowed_actions", "first_seen", "last_seen", "sample_event_id")
        .orderBy("src", "dst", "relationship")
    )

    rejected_all = rej_hr.unionByName(rej_acc).unionByName(rej_ca).unionByName(rej_edges).orderBy("source", "tenant_id", "relationship", "src", "dst", "rejection_reason")
    v_ckpt = vertices_df.localCheckpoint(eager=True)
    e_ckpt = valid_edges.localCheckpoint(eager=True)
    return {
        "graph": GraphFrame(v_ckpt, e_ckpt),
        "vertices": v_ckpt,
        "edges": e_ckpt,
        "rejected_relationships": rejected_all.localCheckpoint(eager=True),
        "permission_scope": perm_scope.localCheckpoint(eager=True),
        "normalized_silver": norm,
    }


def analyze_degrees(graph: Any) -> DataFrame:
    """Compute in_degree, out_degree, degree, accessed_distinct_users, and assigned_role_count."""
    acc_in = graph.edges.filter(F.col("relationship") == "ACCESSED").groupBy(F.col("dst").alias("id")).agg(F.countDistinct("src").cast("long").alias("accessed_distinct_users"))
    role_out = graph.edges.filter(F.col("relationship") == "HAS_ROLE").groupBy(F.col("src").alias("id")).agg(F.countDistinct("dst").cast("long").alias("assigned_role_count"))
    return (
        graph.vertices.join(graph.inDegrees.withColumnRenamed("inDegree", "in_degree"), on="id", how="left")
        .join(graph.outDegrees.withColumnRenamed("outDegree", "out_degree"), on="id", how="left")
        .join(graph.degrees.withColumnRenamed("degree", "degree"), on="id", how="left")
        .join(acc_in, on="id", how="left")
        .join(role_out, on="id", how="left")
        .select(
            "id", "graphx_id", "vertex_type", "source", "tenant_id", "entity_id",
            F.coalesce(F.col("in_degree"), F.lit(0)).cast("long").alias("in_degree"),
            F.coalesce(F.col("out_degree"), F.lit(0)).cast("long").alias("out_degree"),
            F.coalesce(F.col("degree"), F.lit(0)).cast("long").alias("degree"),
            F.coalesce(F.col("accessed_distinct_users"), F.lit(0)).cast("long").alias("accessed_distinct_users"),
            F.coalesce(F.col("assigned_role_count"), F.lit(0)).cast("long").alias("assigned_role_count"),
        )
        .orderBy("id")
    )


def analyze_motifs(graph: Any) -> DataFrame:
    """Match (USER)-[HAS_ROLE]->(ROLE); (USER)-[ACCESSED]->(RESOURCE) and check CAN_ACCESS."""
    motifs = graph.find("(u)-[hr]->(r); (u)-[acc]->(res)").filter((F.col("hr.relationship") == "HAS_ROLE") & (F.col("acc.relationship") == "ACCESSED"))
    can_access = graph.edges.filter(F.col("relationship") == "CAN_ACCESS").select(F.col("src").alias("_ca_role"), F.col("dst").alias("_ca_res"), F.col("allowed_actions").alias("authorized_actions"))
    joined = motifs.join(can_access, (F.col("r.id") == can_access._ca_role) & (F.col("res.id") == can_access._ca_res), how="left")
    auth_acts = F.coalesce(F.col("authorized_actions"), F.array().cast(ArrayType(StringType())))
    unauth_acts = F.array_except(F.col("acc.actions"), auth_acts)
    return joined.select(
        F.col("u.source").alias("source"), F.col("u.tenant_id").alias("tenant_id"),
        F.col("u.id").alias("user_vertex_id"), F.col("u.entity_id").alias("user_id"),
        F.col("r.id").alias("role_vertex_id"), F.col("r.entity_id").alias("role_id"),
        F.col("res.id").alias("resource_vertex_id"), F.col("res.resource_type").alias("resource_type"),
        F.col("res.entity_id").alias("resource_id"), F.col("acc.actions").alias("observed_actions"),
        F.col("acc.event_count").alias("access_event_count"), F.col("_ca_role").isNotNull().alias("role_can_access_resource"),
        auth_acts.alias("authorized_actions"), unauth_acts.alias("unauthorized_actions"),
        (F.col("_ca_role").isNotNull() & (F.size(unauth_acts) == 0)).alias("is_authorized_for_role"),
    ).orderBy("user_vertex_id", "role_vertex_id", "resource_vertex_id")


def _to_signal_df(df: DataFrame) -> DataFrame:
    return df.select(
        F.sha2(F.concat_ws("|", F.col("signal_type"), F.col("source"), F.col("tenant_id"), F.col("vertex_id"), F.col("details")), 256).alias("signal_id"),
        "signal_type", F.lit("REVIEW_SIGNAL").alias("classification"), "severity", "source", "tenant_id",
        "vertex_id", "entity_id", F.col("metric_value").cast("long").alias("metric_value"), "details", F.lit(REVIEW_NOTE).alias("review_note"),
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
    """Detect review signals: multi-role users, cross-tenant links, unauthorized access, and >N user fan-in."""
    signals: List[DataFrame] = [
        _to_signal_df(
            degrees_df.filter((F.col("vertex_type") == "USER") & (F.col("assigned_role_count") > 1)).select(
                F.lit("MULTIPLE_ROLE_ASSIGNMENTS").alias("signal_type"), F.lit("MEDIUM").alias("severity"),
                "source", "tenant_id", F.col("id").alias("vertex_id"), "entity_id",
                F.col("assigned_role_count").alias("metric_value"),
                F.concat(F.lit("User assigned "), F.col("assigned_role_count").cast("string"), F.lit(" distinct roles in tenant")).alias("details"),
            )
        ),
        _to_signal_df(
            rejected_relationships_df.filter(F.col("rejection_reason") == "cross_tenant_relationship").select(
                F.lit("CROSS_TENANT_RELATIONSHIP").alias("signal_type"), F.lit("HIGH").alias("severity"),
                F.coalesce(F.col("source"), F.lit("UNKNOWN")).alias("source"), F.coalesce(F.col("tenant_id"), F.lit("unknown")).alias("tenant_id"),
                F.coalesce(F.col("src"), F.lit("unknown")).alias("vertex_id"), F.coalesce(F.col("dst"), F.lit("unknown")).alias("entity_id"),
                F.lit(1).cast("long").alias("metric_value"),
                F.concat(F.lit("Rejected cross-tenant "), F.coalesce(F.col("relationship"), F.lit("UNKNOWN")), F.lit(" edge from "), F.coalesce(F.col("src_tenant_id"), F.lit("unknown")), F.lit(" to "), F.coalesce(F.col("dst_tenant_id"), F.lit("unknown"))).alias("details"),
            )
        ),
        _to_signal_df(
            graph.vertices.filter(F.col("vertex_type") == "RESOURCE")
            .groupBy("source", "resource_type", "entity_id")
            .agg(F.countDistinct("tenant_id").cast("long").alias("tc"), F.array_sort(F.collect_set("tenant_id")).alias("ts"), F.min("id").alias("vertex_id"))
            .filter(F.col("tc") > 1)
            .select(
                F.lit("CROSS_TENANT_RELATIONSHIP").alias("signal_type"), F.lit("HIGH").alias("severity"),
                "source", F.concat_ws(",", F.col("ts")).alias("tenant_id"), "vertex_id", "entity_id", F.col("tc").alias("metric_value"),
                F.concat(F.lit("Resource "), F.col("resource_type"), F.lit(":"), F.col("entity_id"), F.lit(" referenced across "), F.col("tc").cast("string"), F.lit(" tenants")).alias("details"),
            )
        ),
        _to_signal_df(
            degrees_df.filter((F.col("vertex_type") == "RESOURCE") & (F.col("accessed_distinct_users") > F.lit(high_fanin_threshold))).select(
                F.lit("HIGH_FANIN_RESOURCE_ACCESS").alias("signal_type"), F.lit("MEDIUM").alias("severity"),
                "source", "tenant_id", F.col("id").alias("vertex_id"), "entity_id", F.col("accessed_distinct_users").alias("metric_value"),
                F.concat(F.lit("Resource accessed by "), F.col("accessed_distinct_users").cast("string"), F.lit(f" distinct users (threshold > {high_fanin_threshold})")).alias("details"),
            )
        ),
    ]

    if len(permission_scope_df.take(1)) > 0:
        granular = permission_scope_df.filter(F.col("role_id").isNotNull() & F.col("resource_type").isNotNull()).limit(1).count() > 0
        keys = ["source", "tenant_id", "role_id", "resource_type"] if granular else ["source", "tenant_id"]
        scoped = motifs_df.join(permission_scope_df.select(*keys).distinct(), on=keys, how="inner")
        unauth = (
            scoped.groupBy("source", "tenant_id", "user_vertex_id", "user_id", "resource_vertex_id", "resource_type", "resource_id")
            .agg(
                F.max(F.when(F.col("is_authorized_for_role"), 1).otherwise(0)).alias("any_ok"),
                F.array_sort(F.array_distinct(F.flatten(F.collect_list("observed_actions")))).alias("actions"),
                F.array_sort(F.collect_set("role_id")).alias("roles"),
                F.max("access_event_count").cast("long").alias("access_count"),
            )
            .filter(F.col("any_ok") == 0)
            .select(
                F.lit("UNAUTHORIZED_RESOURCE_ACCESS").alias("signal_type"), F.lit("HIGH").alias("severity"),
                "source", "tenant_id", F.col("user_vertex_id").alias("vertex_id"), F.col("resource_vertex_id").alias("entity_id"),
                F.col("access_count").alias("metric_value"),
                F.concat(F.lit("Roles ["), F.concat_ws(",", F.col("roles")), F.lit("] lack CAN_ACCESS for "), F.col("resource_type"), F.lit(" actions ["), F.concat_ws(",", F.col("actions")), F.lit("]")).alias("details"),
            )
        )
        signals.append(_to_signal_df(unauth))

    combined = spark.createDataFrame([], schema=ANOMALY_SCHEMA)
    for sig in signals:
        combined = combined.unionByName(sig)
    return combined.dropDuplicates(["signal_id"]).orderBy("signal_type", "source", "tenant_id", "vertex_id")


def read_silver_events(
    spark: SparkSession,
    silver_path: str,
    *,
    source_filter: Optional[str] = None,
    tenant_filter: Optional[str] = None,
) -> DataFrame:
    """Load validated Silver Parquet events with optional source or tenant filtering."""
    df = spark.read.parquet(silver_path)
    if source_filter:
        df = df.filter(F.upper(F.trim(F.col("source"))) == source_filter.strip().upper())
    if tenant_filter:
        df = df.filter(F.lower(F.trim(F.col("tenant_id"))) == tenant_filter.strip().lower())
    return df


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
    """Run Part 6 GraphFrames pipeline and export deterministic Parquet snapshot for GraphX."""
    df = read_silver_events(spark, silver_input_path, source_filter=source_filter, tenant_filter=tenant_filter)

    perm_df = spark.read.schema(get_permissions_schema()).json(permissions_path) if permissions_path else None
    built = build_graph(spark, df, permissions_df=perm_df, rbac_policy=rbac_policy)
    graph, v_df, e_df, rej_df, scope_df = built["graph"], built["vertices"], built["edges"], built["rejected_relationships"], built["permission_scope"]

    deg_df = analyze_degrees(graph).localCheckpoint(eager=True)
    motif_df = analyze_motifs(graph).localCheckpoint(eager=True)
    anom_df = detect_anomalies(spark, graph=graph, degrees_df=deg_df, motifs_df=motif_df, rejected_relationships_df=rej_df, permission_scope_df=scope_df, high_fanin_threshold=high_fanin_threshold).localCheckpoint(eager=True)

    base = f"{output_base.rstrip('/')}/snapshots/{snapshot_id}"
    paths = {
        "vertices": f"{base}/vertices", "edges": f"{base}/edges", "rejected_relationships": f"{base}/rejected_relationships",
        "degrees": f"{base}/analytics/degrees", "motifs": f"{base}/analytics/motifs", "anomalies": f"{base}/analytics/anomalies",
    }
    v_df.orderBy("id").write.mode("overwrite").parquet(paths["vertices"])
    e_df.orderBy("src", "dst", "relationship").write.mode("overwrite").parquet(paths["edges"])
    rej_df.orderBy("source", "tenant_id", "relationship", "src", "dst", "rejection_reason").write.mode("overwrite").parquet(paths["rejected_relationships"])
    deg_df.orderBy("id").write.mode("overwrite").parquet(paths["degrees"])
    motif_df.orderBy("user_vertex_id", "role_vertex_id", "resource_vertex_id").write.mode("overwrite").parquet(paths["motifs"])
    anom_df.orderBy("signal_type", "source", "tenant_id", "vertex_id").write.mode("overwrite").parquet(paths["anomalies"])

    return {
        "snapshot_id": snapshot_id,
        "snapshot_base": base,
        "paths": paths,
        "counts": {
            "vertices": v_df.count(), "edges": e_df.count(), "rejected_relationships": rej_df.count(),
            "degrees": deg_df.count(), "motifs": motif_df.count(), "anomalies": anom_df.count(),
        },
        "vertex_breakdown": {r["vertex_type"]: r["count"] for r in v_df.groupBy("vertex_type").count().collect()},
        "edge_breakdown": {r["relationship"]: r["count"] for r in e_df.groupBy("relationship").count().collect()},
        "anomaly_breakdown": {r["signal_type"]: r["count"] for r in anom_df.groupBy("signal_type").count().collect()},
        "rbac_policy": rbac_policy,
        "high_fanin_threshold": high_fanin_threshold,
    }


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="minicrm-part6-graphframes", description="Part 6A: GraphFrames analytics.")
    p.add_argument("--master", default=os.getenv("SPARK_MASTER", "spark://spark-master:7077"))
    p.add_argument("--app-name", default=os.getenv("GRAPHFRAMES_APP_NAME", "MiniCRM-Part6-GraphFrames"))
    p.add_argument("--silver-input", default=os.getenv("SILVER_INPUT_PATH", "s3a://minicrm-datalake/silver/saas_events"))
    p.add_argument("--output-base", default=os.getenv("GRAPH_OUTPUT_BASE", "s3a://minicrm-datalake/graphs/graphframes"))
    p.add_argument("--snapshot-id", default=os.getenv("GRAPH_SNAPSHOT_ID", "latest"))
    p.add_argument("--permissions-path", default=os.getenv("GRAPH_PERMISSIONS_PATH", "") or None)
    p.add_argument("--rbac-policy", default=os.getenv("GRAPH_RBAC_POLICY", "minicrm"), choices=["minicrm", "none"])
    p.add_argument("--high-fanin-threshold", type=int, default=int(os.getenv("GRAPH_HIGH_FANIN_THRESHOLD", "10")))
    p.add_argument("--source", default=None)
    p.add_argument("--tenant-id", default=None)
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    spark = create_graphframes_spark_session(args.master, args.app_name)
    try:
        print(
            json.dumps(
                run_graph_analytics(
                    spark, silver_input_path=args.silver_input, output_base=args.output_base,
                    snapshot_id=args.snapshot_id, permissions_path=args.permissions_path,
                    rbac_policy=args.rbac_policy, high_fanin_threshold=args.high_fanin_threshold,
                    source_filter=args.source, tenant_filter=args.tenant_id,
                ),
                indent=2, default=str,
            )
        )
    finally:
        spark.stop()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
