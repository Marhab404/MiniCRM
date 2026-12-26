from __future__ import annotations

from datetime import datetime, timezone
import os
from pathlib import Path
import sys
import tempfile
import unittest
import uuid

REPO_ROOT = str(Path(__file__).resolve().parents[4])
if REPO_ROOT not in sys.path:
    sys.path.insert(0, REPO_ROOT)

from bigdata.graphs.graphframes.schema import (  # noqa: E402
    EDGE_TYPES,
    LOGIN_ACTIONS,
    MINICRM_RBAC_PERMISSIONS,
    SPARK3_GRAPHFRAMES_PACKAGES,
    SPARK4_GRAPHFRAMES_PACKAGES,
    VALID_SOURCES,
    VERTEX_TYPES,
    detect_graphframes_packages,
    get_candidate_edge_schema,
    get_permissions_schema,
    get_silver_read_schema,
    make_resource_vertex_id,
    make_role_vertex_id,
    make_user_vertex_id,
)

try:
    from pyspark.sql import functions as F
    from graphframes import GraphFrame  # noqa: F401
    from bigdata.graphs.graphframes.graph_analytics import (
        analyze_degrees,
        analyze_motifs,
        build_graph,
        create_graphframes_spark_session,
        detect_anomalies,
        run_graph_analytics,
    )

    HAS_GRAPHFRAMES = True
except ImportError:
    HAS_GRAPHFRAMES = False


def _make_silver_row(
    *,
    event_id: str | None = None,
    tenant_id: str | None,
    user_id: str | None,
    role_id: str | None = "ADMIN",
    resource_id: str | None = None,
    resource_type: str | None = "company",
    action: str | None = "company.list",
    status: str | None = "SUCCESS",
    error_code: str | None = None,
    duration_ms: int = 15,
    source: str | None = "REAL",
    ts: datetime | None = None,
) -> tuple:
    ev_ts = ts or datetime(2026, 12, 20, 12, 0, 0, tzinfo=timezone.utc)
    return (
        event_id or str(uuid.uuid4()),
        tenant_id,
        user_id,
        role_id,
        resource_id,
        resource_type,
        action,
        status,
        error_code,
        duration_ms,
        ev_ts.isoformat().replace("+00:00", "Z"),
        ev_ts,
        ev_ts.date(),
        source,
        "saas_events",
        0,
        1,
        ev_ts,
        tenant_id or "global",
        ev_ts,
        ev_ts,
    )


class GraphFramesSchemaUnitTests(unittest.TestCase):
    def test_constants_and_tenant_qualified_vertex_ids(self) -> None:
        self.assertEqual(VERTEX_TYPES, ("USER", "ROLE", "RESOURCE"))
        self.assertEqual(EDGE_TYPES, ("HAS_ROLE", "CAN_ACCESS", "ACCESSED"))
        self.assertEqual(VALID_SOURCES, ("REAL", "SIMULATED"))
        self.assertIn("auth.login", LOGIN_ACTIONS)

        self.assertEqual(
            make_user_vertex_id("REAL", "t1", "u1"),
            "REAL:t1:USER:u1",
        )
        self.assertEqual(
            make_role_vertex_id("SIMULATED", "t1", "ADMIN"),
            "SIMULATED:t1:ROLE:ADMIN",
        )
        self.assertEqual(
            make_resource_vertex_id("REAL", "t1", "deal", "d1"),
            "REAL:t1:RESOURCE:deal:d1",
        )

    def test_spark_runtime_package_detection(self) -> None:
        prev = os.environ.pop("SPARK_GRAPHFRAMES_PACKAGES", None)
        try:
            self.assertEqual(
                detect_graphframes_packages("Spark 3.5.5 built for Hadoop 3.3.4"),
                SPARK3_GRAPHFRAMES_PACKAGES,
            )
            self.assertEqual(
                detect_graphframes_packages("Spark 4.3.0 built for Hadoop 3.5.0"),
                SPARK4_GRAPHFRAMES_PACKAGES,
            )
            os.environ["SPARK_GRAPHFRAMES_PACKAGES"] = "custom:pkg:1.0"
            self.assertEqual(detect_graphframes_packages("Spark 3.5.5"), "custom:pkg:1.0")
        finally:
            if prev is not None:
                os.environ["SPARK_GRAPHFRAMES_PACKAGES"] = prev
            else:
                os.environ.pop("SPARK_GRAPHFRAMES_PACKAGES", None)

    def test_rbac_permission_baseline(self) -> None:
        self.assertIn("company.create", MINICRM_RBAC_PERMISSIONS["ADMIN"]["company"])
        self.assertIn("company.create", MINICRM_RBAC_PERMISSIONS["MANAGER"]["company"])
        self.assertNotIn("company.create", MINICRM_RBAC_PERMISSIONS["MEMBER"]["company"])
        self.assertNotIn("audit", MINICRM_RBAC_PERMISSIONS["MEMBER"])


@unittest.skipUnless(HAS_GRAPHFRAMES, "PySpark + GraphFrames runtime not available on this interpreter")
class GraphFramesIntegrationTests(unittest.TestCase):
    spark = None

    @classmethod
    def setUpClass(cls) -> None:
        cls.spark = create_graphframes_spark_session("local[2]", "CRM19-GraphFrames-Tests")
        cls.spark.sparkContext.setLogLevel("WARN")

    @classmethod
    def tearDownClass(cls) -> None:
        if cls.spark is not None:
            cls.spark.stop()

    def test_graph_construction_access_filtering_provenance_and_rejection(self) -> None:
        spark = self.spark
        assert spark is not None

        shared_tenant = str(uuid.uuid4())
        shared_user = str(uuid.uuid4())
        shared_company = str(uuid.uuid4())
        deal_id = str(uuid.uuid4())

        rows = [
            # Valid SUCCESS non-login -> creates USER, ROLE, RESOURCE, HAS_ROLE, ACCESSED, CAN_ACCESS
            _make_silver_row(
                tenant_id=shared_tenant,
                user_id=shared_user,
                role_id="ADMIN",
                resource_id=shared_company,
                resource_type="company",
                action="company.create",
                status="SUCCESS",
                source="REAL",
            ),
            # Same UUIDs under SIMULATED -> must stay isolated under SIMULATED:* vertices/edges
            _make_silver_row(
                tenant_id=shared_tenant,
                user_id=shared_user,
                role_id="MEMBER",
                resource_id=shared_company,
                resource_type="company",
                action="company.list",
                status="SUCCESS",
                source="SIMULATED",
            ),
            # DENIED event -> must NOT create ACCESSED edge (still contributes HAS_ROLE)
            _make_silver_row(
                tenant_id=shared_tenant,
                user_id=shared_user,
                role_id="MEMBER",
                resource_id=deal_id,
                resource_type="deal",
                action="deal.create",
                status="DENIED",
                source="SIMULATED",
            ),
            # auth.login SUCCESS event -> must NOT create ACCESSED edge
            _make_silver_row(
                tenant_id=shared_tenant,
                user_id=shared_user,
                role_id="ADMIN",
                resource_id=shared_user,
                resource_type="auth",
                action="auth.login",
                status="SUCCESS",
                source="REAL",
            ),
            # Invalid rows -> must be rejected to rejected_relationships
            _make_silver_row(
                tenant_id="global",
                user_id=shared_user,
                role_id="ADMIN",
                resource_id=shared_company,
                resource_type="company",
                action="company.list",
                status="SUCCESS",
                source="REAL",
            ),
            _make_silver_row(
                tenant_id=shared_tenant,
                user_id=shared_user,
                role_id="UNKNOWN",
                resource_id=None,
                resource_type="company",
                action="company.list",
                status="SUCCESS",
                source="REAL",
            ),
        ]

        silver_df = spark.createDataFrame(rows, schema=get_silver_read_schema())

        # Extra invalid edges to verify graph-level edge validator
        real_user_vid = make_user_vertex_id("REAL", shared_tenant, shared_user)
        sim_res_vid = make_resource_vertex_id("SIMULATED", shared_tenant, "company", shared_company)
        extra_edges = spark.createDataFrame(
            [
                (
                    real_user_vid,
                    real_user_vid,
                    "ACCESSED",
                    "REAL",
                    shared_tenant,
                    False,
                    1,
                    ["company.list"],
                    [],
                    None,
                    None,
                    "ev-self-loop",
                ),
                (
                    real_user_vid,
                    "REAL:missing:RESOURCE:company:none",
                    "ACCESSED",
                    "REAL",
                    shared_tenant,
                    False,
                    1,
                    ["company.list"],
                    [],
                    None,
                    None,
                    "ev-dangling",
                ),
                (
                    real_user_vid,
                    sim_res_vid,
                    "ACCESSED",
                    "REAL",
                    shared_tenant,
                    False,
                    1,
                    ["company.list"],
                    [],
                    None,
                    None,
                    "ev-cross-source",
                ),
            ],
            schema=get_candidate_edge_schema(),
        )

        built = build_graph(spark, silver_df, rbac_policy="minicrm", extra_candidate_edges_df=extra_edges)
        vertices = built["vertices"]
        edges = built["edges"]
        rejected = built["rejected_relationships"]

        # Verify REAL and SIMULATED user vertices remain strictly distinct
        user_ids = {r["id"] for r in vertices.filter(F.col("vertex_type") == "USER").collect()}
        self.assertEqual(
            user_ids,
            {
                make_user_vertex_id("REAL", shared_tenant, shared_user),
                make_user_vertex_id("SIMULATED", shared_tenant, shared_user),
            },
        )

        # Verify ACCESSED edges exist only for company.create (REAL) and company.list (SIMULATED), never deal/auth.login
        accessed = edges.filter(F.col("relationship") == "ACCESSED").collect()
        self.assertEqual(len(accessed), 2)
        for row in accessed:
            self.assertFalse(row["is_authorized_edge"])
            self.assertNotIn("auth.login", row["actions"])
            self.assertNotIn("deal.create", row["actions"])

        # Verify CAN_ACCESS edges are separated and marked authorized
        can_access = edges.filter(F.col("relationship") == "CAN_ACCESS").collect()
        self.assertGreaterEqual(len(can_access), 2)
        self.assertTrue(all(r["is_authorized_edge"] for r in can_access))

        # Verify invalid edges were rejected with expected reasons
        rej_reasons = {r["rejection_reason"] for r in rejected.collect()}
        self.assertTrue(
            {
                "invalid_tenant_context",
                "invalid_role_id",
                "missing_resource_identifier",
                "self_loop",
                "dangling_endpoint",
                "cross_source_relationship",
            }.issubset(rej_reasons)
        )

    def test_degrees_motifs_and_all_anomaly_signals(self) -> None:
        spark = self.spark
        assert spark is not None

        tenant_a = str(uuid.uuid4())
        tenant_b = str(uuid.uuid4())
        multi_role_user = str(uuid.uuid4())
        member_user = str(uuid.uuid4())
        shared_res = str(uuid.uuid4())
        audit_res = str(uuid.uuid4())
        popular_res = str(uuid.uuid4())

        rows = [
            # Multi-role user in tenant_a (ADMIN + MEMBER)
            _make_silver_row(
                tenant_id=tenant_a,
                user_id=multi_role_user,
                role_id="ADMIN",
                resource_id=shared_res,
                resource_type="company",
                action="company.create",
                status="SUCCESS",
                source="REAL",
            ),
            _make_silver_row(
                tenant_id=tenant_a,
                user_id=multi_role_user,
                role_id="MEMBER",
                resource_id=shared_res,
                resource_type="company",
                action="company.list",
                status="SUCCESS",
                source="REAL",
            ),
            # Unauthorized access signal: MEMBER succeeds on audit.list
            _make_silver_row(
                tenant_id=tenant_a,
                user_id=member_user,
                role_id="MEMBER",
                resource_id=audit_res,
                resource_type="audit",
                action="audit.list",
                status="SUCCESS",
                source="REAL",
            ),
            # Cross-tenant resource signal: shared_res also appears under tenant_b in REAL
            _make_silver_row(
                tenant_id=tenant_b,
                user_id=str(uuid.uuid4()),
                role_id="ADMIN",
                resource_id=shared_res,
                resource_type="company",
                action="company.list",
                status="SUCCESS",
                source="REAL",
            ),
        ]

        # High fan-in resource: 11 distinct users access popular_res (> 10 threshold)
        for _ in range(11):
            rows.append(
                _make_silver_row(
                    tenant_id=tenant_a,
                    user_id=str(uuid.uuid4()),
                    role_id="MEMBER",
                    resource_id=popular_res,
                    resource_type="deal",
                    action="deal.list",
                    status="SUCCESS",
                    source="REAL",
                )
            )

        # Explicit cross-tenant candidate edge
        extra_cross = spark.createDataFrame(
            [
                (
                    make_user_vertex_id("REAL", tenant_a, member_user),
                    make_resource_vertex_id("REAL", tenant_b, "company", shared_res),
                    "ACCESSED",
                    "REAL",
                    tenant_a,
                    False,
                    1,
                    ["company.list"],
                    [],
                    None,
                    None,
                    "ev-cross-tenant",
                )
            ],
            schema=get_candidate_edge_schema(),
        )

        silver_df = spark.createDataFrame(rows, schema=get_silver_read_schema())
        built = build_graph(spark, silver_df, rbac_policy="minicrm", extra_candidate_edges_df=extra_cross)
        graph = built["graph"]
        degrees_df = analyze_degrees(graph)
        motifs_df = analyze_motifs(graph)
        anomalies_df = detect_anomalies(
            spark,
            graph=graph,
            degrees_df=degrees_df,
            motifs_df=motifs_df,
            rejected_relationships_df=built["rejected_relationships"],
            permission_scope_df=built["permission_scope"],
            high_fanin_threshold=10,
        )

        # Verify degrees for popular_res (11 ACCESSED in-degree + 2 CAN_ACCESS in-degree from ADMIN & MEMBER = 13)
        pop_deg = degrees_df.filter(
            F.col("id") == make_resource_vertex_id("REAL", tenant_a, "deal", popular_res)
        ).collect()[0]
        self.assertEqual(pop_deg["accessed_distinct_users"], 11)
        self.assertEqual(pop_deg["out_degree"], 0)
        self.assertGreaterEqual(pop_deg["in_degree"], 11)
        self.assertEqual(pop_deg["degree"], pop_deg["in_degree"] + pop_deg["out_degree"])

        # Verify multi-role user degree
        mr_deg = degrees_df.filter(
            F.col("id") == make_user_vertex_id("REAL", tenant_a, multi_role_user)
        ).collect()[0]
        self.assertEqual(mr_deg["assigned_role_count"], 2)

        # Verify all 4 anomaly types detected and flagged as REVIEW_SIGNAL
        anomalies = anomalies_df.collect()
        signal_types = {r["signal_type"] for r in anomalies}
        self.assertEqual(
            signal_types,
            {
                "MULTIPLE_ROLE_ASSIGNMENTS",
                "CROSS_TENANT_RELATIONSHIP",
                "UNAUTHORIZED_RESOURCE_ACCESS",
                "HIGH_FANIN_RESOURCE_ACCESS",
            },
        )
        self.assertTrue(all(r["classification"] == "REVIEW_SIGNAL" for r in anomalies))

        # Verify multi-role user (ADMIN + MEMBER) is NOT falsely flagged as unauthorized on company.create
        unauth_vertices = {
            r["vertex_id"] for r in anomalies if r["signal_type"] == "UNAUTHORIZED_RESOURCE_ACCESS"
        }
        self.assertIn(make_user_vertex_id("REAL", tenant_a, member_user), unauth_vertices)
        self.assertNotIn(make_user_vertex_id("REAL", tenant_a, multi_role_user), unauth_vertices)

    def test_permissions_unavailable_avoids_false_unauthorized_signals(self) -> None:
        spark = self.spark
        assert spark is not None

        tenant_a = str(uuid.uuid4())
        tenant_b = str(uuid.uuid4())
        user_a = str(uuid.uuid4())
        user_b = str(uuid.uuid4())
        res_a = str(uuid.uuid4())
        res_b = str(uuid.uuid4())

        rows = [
            _make_silver_row(
                tenant_id=tenant_a,
                user_id=user_a,
                role_id="MEMBER",
                resource_id=res_a,
                resource_type="company",
                action="company.create",
                status="SUCCESS",
                source="REAL",
            ),
            _make_silver_row(
                tenant_id=tenant_b,
                user_id=user_b,
                role_id="MEMBER",
                resource_id=res_b,
                resource_type="company",
                action="company.create",
                status="SUCCESS",
                source="REAL",
            ),
        ]
        silver_df = spark.createDataFrame(rows, schema=get_silver_read_schema())

        # Supply permission data ONLY for tenant_a (allowing only company.list)
        perm_df = spark.createDataFrame(
            [("REAL", tenant_a, "MEMBER", "company", res_a, ["company.list"])],
            schema=get_permissions_schema(),
        )
        built = build_graph(spark, silver_df, permissions_df=perm_df, rbac_policy="none")
        degrees_df = analyze_degrees(built["graph"])
        motifs_df = analyze_motifs(built["graph"])
        anomalies = detect_anomalies(
            spark,
            graph=built["graph"],
            degrees_df=degrees_df,
            motifs_df=motifs_df,
            rejected_relationships_df=built["rejected_relationships"],
            permission_scope_df=built["permission_scope"],
        ).collect()

        unauth_tenants = {
            r["tenant_id"] for r in anomalies if r["signal_type"] == "UNAUTHORIZED_RESOURCE_ACCESS"
        }
        self.assertEqual(unauth_tenants, {tenant_a})

    def test_deterministic_parquet_snapshot_export_for_graphx(self) -> None:
        spark = self.spark
        assert spark is not None

        tenant_id = str(uuid.uuid4())
        user_id = str(uuid.uuid4())
        comp_id = str(uuid.uuid4())

        rows = [
            _make_silver_row(
                tenant_id=tenant_id,
                user_id=user_id,
                role_id="ADMIN",
                resource_id=comp_id,
                resource_type="company",
                action="company.create",
                status="SUCCESS",
                source="REAL",
            )
        ]

        with tempfile.TemporaryDirectory() as tmp:
            silver_dir = os.path.join(tmp, "silver")
            out_dir = os.path.join(tmp, "graphs")
            spark.createDataFrame(rows, schema=get_silver_read_schema()).write.parquet(silver_dir)

            snap1 = run_graph_analytics(
                spark,
                silver_input_path=silver_dir,
                output_base=out_dir,
                snapshot_id="snap_1",
            )
            snap2 = run_graph_analytics(
                spark,
                silver_input_path=silver_dir,
                output_base=out_dir,
                snapshot_id="snap_2",
            )

            self.assertEqual(snap1["counts"], snap2["counts"])

            v1 = spark.read.parquet(snap1["paths"]["vertices"]).orderBy("id").collect()
            v2 = spark.read.parquet(snap2["paths"]["vertices"]).orderBy("id").collect()
            self.assertEqual(v1, v2)
            self.assertTrue(all(isinstance(r["graphx_id"], int) for r in v1))

            e1 = spark.read.parquet(snap1["paths"]["edges"]).orderBy("src", "dst", "relationship").collect()
            e2 = spark.read.parquet(snap2["paths"]["edges"]).orderBy("src", "dst", "relationship").collect()
            self.assertEqual(e1, e2)
            self.assertTrue(all(isinstance(r["src_graphx_id"], int) and isinstance(r["dst_graphx_id"], int) for r in e1))


if __name__ == "__main__":
    unittest.main()
