package com.minicrm.graphx

import java.nio.file.Files
import java.sql.Timestamp
import java.time.Instant

import org.apache.spark.sql.{SparkSession, functions => F}
import org.scalatest.BeforeAndAfterAll
import org.scalatest.funsuite.AnyFunSuite

final class GraphXAnalyticsSpec extends AnyFunSuite with BeforeAndAfterAll {

  private var spark: SparkSession = _

  override def beforeAll(): Unit = {
    super.beforeAll()
    spark = GraphXAnalytics.createSparkSession("local[2]", "CRM20-GraphX-Tests")
    spark.sparkContext.setLogLevel("WARN")
  }

  override def afterAll(): Unit = {
    if (spark != null) {
      spark.stop()
    }
    super.afterAll()
  }

  private def writeSampleSnapshot(
      baseDir: String,
      snapshotId: String,
      includeGraphXIds: Boolean = true,
      duplicateGraphXIdCollision: Boolean = false
  ): String = {
    val session = spark
    import session.implicits._

    val t1 = "11111111-1111-4111-8111-111111111111"
    val t2 = "22222222-2222-4222-8222-222222222222"
    val u1 = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1"
    val u2 = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2"
    val resCompany = "cccccccc-cccc-4ccc-8ccc-ccccccccccc1"
    val resAudit = "dddddddd-dddd-4ddd-8ddd-ddddddddddd1"

    val rawVertices = Seq(
      (s"REAL:$t1:USER:$u1", 101L, "USER", "REAL", t1, u1, null: String, null: String, u1),
      (s"REAL:$t1:USER:$u2", if (duplicateGraphXIdCollision) 101L else 102L, "USER", "REAL", t1, u2, null: String, null: String, u2),
      (s"REAL:$t1:ROLE:ADMIN", 103L, "ROLE", "REAL", t1, "ADMIN", "ADMIN", null: String, "ADMIN"),
      (s"REAL:$t1:ROLE:MEMBER", 104L, "ROLE", "REAL", t1, "MEMBER", "MEMBER", null: String, "MEMBER"),
      (s"REAL:$t1:RESOURCE:company:$resCompany", 105L, "RESOURCE", "REAL", t1, resCompany, null: String, "company", s"company:$resCompany"),
      (s"REAL:$t1:RESOURCE:audit:$resAudit", 106L, "RESOURCE", "REAL", t1, resAudit, null: String, "audit", s"audit:$resAudit"),
      // Isolated SIMULATED tenant with identical raw UUIDs to verify provenance isolation
      (s"SIMULATED:$t1:USER:$u1", 201L, "USER", "SIMULATED", t1, u1, null: String, null: String, u1),
      (s"SIMULATED:$t1:ROLE:MEMBER", 202L, "ROLE", "SIMULATED", t1, "MEMBER", "MEMBER", null: String, "MEMBER"),
      (s"SIMULATED:$t1:RESOURCE:company:$resCompany", 203L, "RESOURCE", "SIMULATED", t1, resCompany, null: String, "company", s"company:$resCompany"),
      // Isolated second tenant t2 under REAL
      (s"REAL:$t2:USER:$u1", 301L, "USER", "REAL", t2, u1, null: String, null: String, u1),
      (s"REAL:$t2:ROLE:ADMIN", 302L, "ROLE", "REAL", t2, "ADMIN", "ADMIN", null: String, "ADMIN"),
      (s"REAL:$t2:RESOURCE:company:$resCompany", 303L, "RESOURCE", "REAL", t2, resCompany, null: String, "company", s"company:$resCompany")
    )

    val vDfBase = rawVertices.toDF(
      "id", "graphx_id", "vertex_type", "source", "tenant_id", "entity_id", "role_id", "resource_type", "label"
    )
    val vDf = if (includeGraphXIds) vDfBase else vDfBase.drop("graphx_id")

    val ts = Timestamp.from(Instant.parse("2026-12-26T18:00:00Z"))
    val rawEdges = Seq(
      // u1 has multiple roles in REAL:t1 (ADMIN + MEMBER) and accesses company
      (s"REAL:$t1:USER:$u1", s"REAL:$t1:ROLE:ADMIN", 101L, 103L, "HAS_ROLE", "REAL", t1, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e1"),
      (s"REAL:$t1:USER:$u1", s"REAL:$t1:ROLE:MEMBER", 101L, 104L, "HAS_ROLE", "REAL", t1, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e2"),
      (s"REAL:$t1:USER:$u1", s"REAL:$t1:RESOURCE:company:$resCompany", 101L, 105L, "ACCESSED", "REAL", t1, false, 2L, Seq("company.create"), Seq.empty[String], ts, ts, "e3"),
      // u2 has MEMBER only and accesses audit (unauthorized)
      (s"REAL:$t1:USER:$u2", s"REAL:$t1:ROLE:MEMBER", 102L, 104L, "HAS_ROLE", "REAL", t1, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e4"),
      (s"REAL:$t1:USER:$u2", s"REAL:$t1:RESOURCE:audit:$resAudit", 102L, 106L, "ACCESSED", "REAL", t1, false, 1L, Seq("audit.list"), Seq.empty[String], ts, ts, "e5"),
      // CAN_ACCESS permissions in REAL:t1
      (s"REAL:$t1:ROLE:ADMIN", s"REAL:$t1:RESOURCE:company:$resCompany", 103L, 105L, "CAN_ACCESS", "REAL", t1, true, 1L, Seq.empty[String], Seq("company.list", "company.create"), null: Timestamp, null: Timestamp, null: String),
      (s"REAL:$t1:ROLE:ADMIN", s"REAL:$t1:RESOURCE:audit:$resAudit", 103L, 106L, "CAN_ACCESS", "REAL", t1, true, 1L, Seq.empty[String], Seq("audit.list"), null: Timestamp, null: Timestamp, null: String),
      (s"REAL:$t1:ROLE:MEMBER", s"REAL:$t1:RESOURCE:company:$resCompany", 104L, 105L, "CAN_ACCESS", "REAL", t1, true, 1L, Seq.empty[String], Seq("company.list"), null: Timestamp, null: Timestamp, null: String),
      // SIMULATED:t1 isolated subgraph
      (s"SIMULATED:$t1:USER:$u1", s"SIMULATED:$t1:ROLE:MEMBER", 201L, 202L, "HAS_ROLE", "SIMULATED", t1, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e6"),
      (s"SIMULATED:$t1:USER:$u1", s"SIMULATED:$t1:RESOURCE:company:$resCompany", 201L, 203L, "ACCESSED", "SIMULATED", t1, false, 1L, Seq("company.list"), Seq.empty[String], ts, ts, "e7"),
      (s"SIMULATED:$t1:ROLE:MEMBER", s"SIMULATED:$t1:RESOURCE:company:$resCompany", 202L, 203L, "CAN_ACCESS", "SIMULATED", t1, true, 1L, Seq.empty[String], Seq("company.list"), null: Timestamp, null: Timestamp, null: String),
      // REAL:t2 isolated subgraph
      (s"REAL:$t2:USER:$u1", s"REAL:$t2:ROLE:ADMIN", 301L, 302L, "HAS_ROLE", "REAL", t2, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e8"),
      (s"REAL:$t2:USER:$u1", s"REAL:$t2:RESOURCE:company:$resCompany", 301L, 303L, "ACCESSED", "REAL", t2, false, 1L, Seq("company.create"), Seq.empty[String], ts, ts, "e9"),
      (s"REAL:$t2:ROLE:ADMIN", s"REAL:$t2:RESOURCE:company:$resCompany", 302L, 303L, "CAN_ACCESS", "REAL", t2, true, 1L, Seq.empty[String], Seq("company.list", "company.create"), null: Timestamp, null: Timestamp, null: String),
      // Invalid cross-tenant edge that GraphX must reject
      (s"REAL:$t1:USER:$u1", s"REAL:$t2:RESOURCE:company:$resCompany", 101L, 303L, "ACCESSED", "REAL", t1, false, 1L, Seq("company.list"), Seq.empty[String], ts, ts, "e-cross")
    )

    val eDf = rawEdges.toDF(
      "src", "dst", "src_graphx_id", "dst_graphx_id", "relationship",
      "source", "tenant_id", "is_authorized_edge", "event_count", "actions",
      "allowed_actions", "first_seen", "last_seen", "sample_event_id"
    )

    // GraphFrames reference degrees matching valid edges (excluding rejected cross-tenant edge)
    val gfDegrees = Seq(
      (s"REAL:$t1:USER:$u1", 101L, "USER", "REAL", t1, u1, 0L, 3L, 3L, 0L, 2L),
      (s"REAL:$t1:USER:$u2", 102L, "USER", "REAL", t1, u2, 0L, 2L, 2L, 0L, 1L),
      (s"REAL:$t1:ROLE:ADMIN", 103L, "ROLE", "REAL", t1, "ADMIN", 1L, 2L, 3L, 0L, 0L),
      (s"REAL:$t1:ROLE:MEMBER", 104L, "ROLE", "REAL", t1, "MEMBER", 2L, 1L, 3L, 0L, 0L),
      (s"REAL:$t1:RESOURCE:company:$resCompany", 105L, "RESOURCE", "REAL", t1, resCompany, 3L, 0L, 3L, 1L, 0L),
      (s"REAL:$t1:RESOURCE:audit:$resAudit", 106L, "RESOURCE", "REAL", t1, resAudit, 2L, 0L, 2L, 1L, 0L),
      (s"SIMULATED:$t1:USER:$u1", 201L, "USER", "SIMULATED", t1, u1, 0L, 2L, 2L, 0L, 1L),
      (s"SIMULATED:$t1:ROLE:MEMBER", 202L, "ROLE", "SIMULATED", t1, "MEMBER", 1L, 1L, 2L, 0L, 0L),
      (s"SIMULATED:$t1:RESOURCE:company:$resCompany", 203L, "RESOURCE", "SIMULATED", t1, resCompany, 2L, 0L, 2L, 1L, 0L),
      (s"REAL:$t2:USER:$u1", 301L, "USER", "REAL", t2, u1, 0L, 2L, 2L, 0L, 1L),
      (s"REAL:$t2:ROLE:ADMIN", 302L, "ROLE", "REAL", t2, "ADMIN", 1L, 1L, 2L, 0L, 0L),
      (s"REAL:$t2:RESOURCE:company:$resCompany", 303L, "RESOURCE", "REAL", t2, resCompany, 2L, 0L, 2L, 1L, 0L)
    ).toDF(
      "id", "graphx_id", "vertex_type", "source", "tenant_id", "entity_id",
      "in_degree", "out_degree", "degree", "accessed_distinct_users", "assigned_role_count"
    )

    val snapDir = s"$baseDir/snapshots/$snapshotId"
    vDf.write.mode("overwrite").parquet(s"$snapDir/vertices")
    eDf.write.mode("overwrite").parquet(s"$snapDir/edges")
    gfDegrees.write.mode("overwrite").parquet(s"$snapDir/analytics/degrees")
    snapDir
  }

  test("VertexIdMapper reuses collision-free CRM-19 graphx_id and falls back deterministically on collision or missing column") {
    val tmpDir = Files.createTempDirectory("crm20-mapper-test").toAbsolutePath.toString
    val snapNormal = writeSampleSnapshot(tmpDir, "normal", includeGraphXIds = true, duplicateGraphXIdCollision = false)
    val normalMapping = VertexIdMapper.mapVertices(spark, spark.read.parquet(s"$snapNormal/vertices"))
    assert(normalMapping.strategyUsed == "crm19_xxhash64")
    assert(normalMapping.vertexCount == 12L)

    val snapCollision = writeSampleSnapshot(tmpDir, "collision", includeGraphXIds = true, duplicateGraphXIdCollision = true)
    val collisionMapping = VertexIdMapper.mapVertices(spark, spark.read.parquet(s"$snapCollision/vertices"))
    assert(collisionMapping.strategyUsed == "deterministic_sorted_index")
    assert(collisionMapping.mappingDf.select("vertex_id").distinct().count() == 12L)

    val snapNoCol = writeSampleSnapshot(tmpDir, "nocol", includeGraphXIds = false)
    val noColMapping = VertexIdMapper.mapVertices(spark, spark.read.parquet(s"$snapNoCol/vertices"))
    assert(noColMapping.strategyUsed == "deterministic_sorted_index")
    assert(noColMapping.mappingDf.select("vertex_id").distinct().count() == 12L)
  }

  test("GraphX pipeline preserves types, tenant/provenance isolation, Connected Components, PageRank, anomalies, GraphFrames parity, and Parquet exports") {
    val tmpDir = Files.createTempDirectory("crm20-pipeline-test").toAbsolutePath.toString
    val gfBase = s"$tmpDir/graphframes"
    val gxBase = s"$tmpDir/graphx"
    writeSampleSnapshot(gfBase, "test_snap")

    val cfg = GraphXConfig(
      master = "local[2]",
      graphframesBase = gfBase,
      outputBase = gxBase,
      snapshotId = "test_snap",
      partitionStrategy = "EdgePartition2D",
      pageRankTol = 0.001,
      highFanInThreshold = 10
    )

    val summary = GraphXAnalytics.runPipeline(spark, cfg)
    assert(summary.mappingStrategy == "crm19_xxhash64")
    assert(summary.vertexCount == 12L)
    assert(summary.edgeCount == 14L)
    assert(summary.rejectedEdgeCount == 1L)
    assert(summary.connectedComponentCount == 3L)
    assert(summary.crossTenantComponentLeakCount == 0L)
    assert(summary.comparisonRowCount == 12L)
    assert(summary.degreeParityMismatches == 0L)

    val outSnap = s"$gxBase/snapshots/test_snap"
    val ccDf = spark.read.parquet(s"$outSnap/analytics/connected_components")
    assert(ccDf.select("component_id").distinct().count() == 3L)

    val prDf = spark.read.parquet(s"$outSnap/analytics/pagerank")
    assert(prDf.count() == 12L)
    assert(prDf.filter(F.col("pagerank_score") <= 0.0).count() == 0L)

    val anomDf = spark.read.parquet(s"$outSnap/analytics/anomalies")
    val signalTypes = anomDf.select("signal_type").distinct().collect().map(_.getString(0)).toSet
    assert(signalTypes == Set("MULTIPLE_ROLE_ASSIGNMENTS", "CROSS_TENANT_RELATIONSHIP", "UNAUTHORIZED_RESOURCE_ACCESS"))
    assert(anomDf.filter(F.col("classification") =!= "REVIEW_SIGNAL").count() == 0L)

    // Verify deterministic re-run produces identical degree & PageRank scores
    val gxBase2 = s"$tmpDir/graphx_repeat"
    GraphXAnalytics.runPipeline(spark, cfg.copy(outputBase = gxBase2))
    val pr1 = spark.read.parquet(s"$outSnap/analytics/pagerank").orderBy("id").collect()
    val pr2 = spark.read.parquet(s"$gxBase2/snapshots/test_snap/analytics/pagerank").orderBy("id").collect()
    assert(pr1 sameElements pr2)
  }
}
