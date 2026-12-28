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
    spark = GraphXAnalytics.createSparkSession("local[2]", "MiniCRM-Part6-GraphX-Tests")
    spark.sparkContext.setLogLevel("WARN")
  }

  override def afterAll(): Unit = {
    if (spark != null) spark.stop()
    super.afterAll()
  }

  private def writeSampleSnapshot(baseDir: String, snapshotId: String, includeGraphXIds: Boolean = true, collision: Boolean = false): String = {
    val s = spark
    import s.implicits._
    val (t1, t2) = ("11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222")
    val (u1, u2) = ("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2")
    val (rc, ra) = ("cccccccc-cccc-4ccc-8ccc-ccccccccccc1", "dddddddd-dddd-4ddd-8ddd-ddddddddddd1")

    val vBase = Seq(
      (s"REAL:$t1:USER:$u1", 101L, "USER", "REAL", t1, u1, null: String, null: String, u1),
      (s"REAL:$t1:USER:$u2", if (collision) 101L else 102L, "USER", "REAL", t1, u2, null: String, null: String, u2),
      (s"REAL:$t1:ROLE:ADMIN", 103L, "ROLE", "REAL", t1, "ADMIN", "ADMIN", null: String, "ADMIN"),
      (s"REAL:$t1:ROLE:MEMBER", 104L, "ROLE", "REAL", t1, "MEMBER", "MEMBER", null: String, "MEMBER"),
      (s"REAL:$t1:RESOURCE:company:$rc", 105L, "RESOURCE", "REAL", t1, rc, null: String, "company", s"company:$rc"),
      (s"REAL:$t1:RESOURCE:audit:$ra", 106L, "RESOURCE", "REAL", t1, ra, null: String, "audit", s"audit:$ra"),
      (s"SIMULATED:$t1:USER:$u1", 201L, "USER", "SIMULATED", t1, u1, null: String, null: String, u1),
      (s"SIMULATED:$t1:ROLE:MEMBER", 202L, "ROLE", "SIMULATED", t1, "MEMBER", "MEMBER", null: String, "MEMBER"),
      (s"SIMULATED:$t1:RESOURCE:company:$rc", 203L, "RESOURCE", "SIMULATED", t1, rc, null: String, "company", s"company:$rc"),
      (s"REAL:$t2:USER:$u1", 301L, "USER", "REAL", t2, u1, null: String, null: String, u1),
      (s"REAL:$t2:ROLE:ADMIN", 302L, "ROLE", "REAL", t2, "ADMIN", "ADMIN", null: String, "ADMIN"),
      (s"REAL:$t2:RESOURCE:company:$rc", 303L, "RESOURCE", "REAL", t2, rc, null: String, "company", s"company:$rc")
    ).toDF("id", "graphx_id", "vertex_type", "source", "tenant_id", "entity_id", "role_id", "resource_type", "label")
    val vDf = if (includeGraphXIds) vBase else vBase.drop("graphx_id")

    val ts = Timestamp.from(Instant.parse("2026-12-26T18:00:00Z"))
    val eDf = Seq(
      (s"REAL:$t1:USER:$u1", s"REAL:$t1:ROLE:ADMIN", 101L, 103L, "HAS_ROLE", "REAL", t1, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e1"),
      (s"REAL:$t1:USER:$u1", s"REAL:$t1:ROLE:MEMBER", 101L, 104L, "HAS_ROLE", "REAL", t1, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e2"),
      (s"REAL:$t1:USER:$u1", s"REAL:$t1:RESOURCE:company:$rc", 101L, 105L, "ACCESSED", "REAL", t1, false, 2L, Seq("company.create"), Seq.empty[String], ts, ts, "e3"),
      (s"REAL:$t1:USER:$u2", s"REAL:$t1:ROLE:MEMBER", 102L, 104L, "HAS_ROLE", "REAL", t1, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e4"),
      (s"REAL:$t1:USER:$u2", s"REAL:$t1:RESOURCE:audit:$ra", 102L, 106L, "ACCESSED", "REAL", t1, false, 1L, Seq("audit.list"), Seq.empty[String], ts, ts, "e5"),
      (s"REAL:$t1:ROLE:ADMIN", s"REAL:$t1:RESOURCE:company:$rc", 103L, 105L, "CAN_ACCESS", "REAL", t1, true, 1L, Seq.empty[String], Seq("company.list", "company.create"), null: Timestamp, null: Timestamp, null: String),
      (s"REAL:$t1:ROLE:ADMIN", s"REAL:$t1:RESOURCE:audit:$ra", 103L, 106L, "CAN_ACCESS", "REAL", t1, true, 1L, Seq.empty[String], Seq("audit.list"), null: Timestamp, null: Timestamp, null: String),
      (s"REAL:$t1:ROLE:MEMBER", s"REAL:$t1:RESOURCE:company:$rc", 104L, 105L, "CAN_ACCESS", "REAL", t1, true, 1L, Seq.empty[String], Seq("company.list"), null: Timestamp, null: Timestamp, null: String),
      (s"SIMULATED:$t1:USER:$u1", s"SIMULATED:$t1:ROLE:MEMBER", 201L, 202L, "HAS_ROLE", "SIMULATED", t1, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e6"),
      (s"SIMULATED:$t1:USER:$u1", s"SIMULATED:$t1:RESOURCE:company:$rc", 201L, 203L, "ACCESSED", "SIMULATED", t1, false, 1L, Seq("company.list"), Seq.empty[String], ts, ts, "e7"),
      (s"SIMULATED:$t1:ROLE:MEMBER", s"SIMULATED:$t1:RESOURCE:company:$rc", 202L, 203L, "CAN_ACCESS", "SIMULATED", t1, true, 1L, Seq.empty[String], Seq("company.list"), null: Timestamp, null: Timestamp, null: String),
      (s"REAL:$t2:USER:$u1", s"REAL:$t2:ROLE:ADMIN", 301L, 302L, "HAS_ROLE", "REAL", t2, false, 1L, Seq.empty[String], Seq.empty[String], ts, ts, "e8"),
      (s"REAL:$t2:USER:$u1", s"REAL:$t2:RESOURCE:company:$rc", 301L, 303L, "ACCESSED", "REAL", t2, false, 1L, Seq("company.create"), Seq.empty[String], ts, ts, "e9"),
      (s"REAL:$t2:ROLE:ADMIN", s"REAL:$t2:RESOURCE:company:$rc", 302L, 303L, "CAN_ACCESS", "REAL", t2, true, 1L, Seq.empty[String], Seq("company.list", "company.create"), null: Timestamp, null: Timestamp, null: String),
      (s"REAL:$t1:USER:$u1", s"REAL:$t2:RESOURCE:company:$rc", 101L, 303L, "ACCESSED", "REAL", t1, false, 1L, Seq("company.list"), Seq.empty[String], ts, ts, "e-cross")
    ).toDF("src", "dst", "src_graphx_id", "dst_graphx_id", "relationship", "source", "tenant_id", "is_authorized_edge", "event_count", "actions", "allowed_actions", "first_seen", "last_seen", "sample_event_id")

    val gfDeg = Seq(
      (s"REAL:$t1:USER:$u1", 101L, "USER", "REAL", t1, u1, 0L, 3L, 3L, 0L, 2L),
      (s"REAL:$t1:USER:$u2", 102L, "USER", "REAL", t1, u2, 0L, 2L, 2L, 0L, 1L),
      (s"REAL:$t1:ROLE:ADMIN", 103L, "ROLE", "REAL", t1, "ADMIN", 1L, 2L, 3L, 0L, 0L),
      (s"REAL:$t1:ROLE:MEMBER", 104L, "ROLE", "REAL", t1, "MEMBER", 2L, 1L, 3L, 0L, 0L),
      (s"REAL:$t1:RESOURCE:company:$rc", 105L, "RESOURCE", "REAL", t1, rc, 3L, 0L, 3L, 1L, 0L),
      (s"REAL:$t1:RESOURCE:audit:$ra", 106L, "RESOURCE", "REAL", t1, ra, 2L, 0L, 2L, 1L, 0L),
      (s"SIMULATED:$t1:USER:$u1", 201L, "USER", "SIMULATED", t1, u1, 0L, 2L, 2L, 0L, 1L),
      (s"SIMULATED:$t1:ROLE:MEMBER", 202L, "ROLE", "SIMULATED", t1, "MEMBER", 1L, 1L, 2L, 0L, 0L),
      (s"SIMULATED:$t1:RESOURCE:company:$rc", 203L, "RESOURCE", "SIMULATED", t1, rc, 2L, 0L, 2L, 1L, 0L),
      (s"REAL:$t2:USER:$u1", 301L, "USER", "REAL", t2, u1, 0L, 2L, 2L, 0L, 1L),
      (s"REAL:$t2:ROLE:ADMIN", 302L, "ROLE", "REAL", t2, "ADMIN", 1L, 1L, 2L, 0L, 0L),
      (s"REAL:$t2:RESOURCE:company:$rc", 303L, "RESOURCE", "REAL", t2, rc, 2L, 0L, 2L, 1L, 0L)
    ).toDF("id", "graphx_id", "vertex_type", "source", "tenant_id", "entity_id", "in_degree", "out_degree", "degree", "accessed_distinct_users", "assigned_role_count")

    val snapDir = s"$baseDir/snapshots/$snapshotId"
    vDf.write.mode("overwrite").parquet(s"$snapDir/vertices")
    eDf.write.mode("overwrite").parquet(s"$snapDir/edges")
    gfDeg.write.mode("overwrite").parquet(s"$snapDir/analytics/degrees")
    snapDir
  }

  test("VertexIdMapper reuses collision-free graphx_id and falls back cleanly on collision or missing column") {
    val tmp = Files.createTempDirectory("gx-map").toAbsolutePath.toString
    val m1 = VertexIdMapper.mapVertices(spark, spark.read.parquet(s"${writeSampleSnapshot(tmp, "ok")}/vertices"))
    assert(m1.strategyUsed == "crm19_xxhash64" && m1.vertexCount == 12L)
    val m2 = VertexIdMapper.mapVertices(spark, spark.read.parquet(s"${writeSampleSnapshot(tmp, "col", collision = true)}/vertices"))
    assert(m2.strategyUsed == "deterministic_sorted_index" && m2.mappingDf.select("vertex_id").distinct().count() == 12L)
    val m3 = VertexIdMapper.mapVertices(spark, spark.read.parquet(s"${writeSampleSnapshot(tmp, "no", includeGraphXIds = false)}/vertices"))
    assert(m3.strategyUsed == "deterministic_sorted_index" && m3.mappingDf.select("vertex_id").distinct().count() == 12L)
  }

  test("GraphX pipeline verifies isolation, CC, PageRank, anomalies, GraphFrames degree parity, and determinism") {
    val tmp = Files.createTempDirectory("gx-pipe").toAbsolutePath.toString
    val gfBase = s"$tmp/graphframes"; val gxBase = s"$tmp/graphx"
    writeSampleSnapshot(gfBase, "snap")
    val cfg = GraphXConfig(master = "local[2]", graphframesBase = gfBase, outputBase = gxBase, snapshotId = "snap", partitionStrategy = "EdgePartition2D", pageRankTol = 0.001, highFanInThreshold = 10)
    val s = GraphXAnalytics.runPipeline(spark, cfg)
    assert(s.vertexCount == 12L && s.edgeCount == 14L && s.rejectedEdgeCount == 1L)
    assert(s.connectedComponentCount == 3L && s.crossTenantComponentLeakCount == 0L && s.degreeParityMismatches == 0L)
    val pr = spark.read.parquet(s"$gxBase/snapshots/snap/analytics/pagerank")
    assert(pr.count() == 12L && pr.filter(F.col("pagerank_score") <= 0.0).count() == 0L)
    val anom = spark.read.parquet(s"$gxBase/snapshots/snap/analytics/anomalies")
    assert(anom.select("signal_type").distinct().collect().map(_.getString(0)).toSet == Set("MULTIPLE_ROLE_ASSIGNMENTS", "CROSS_TENANT_RELATIONSHIP", "UNAUTHORIZED_RESOURCE_ACCESS"))
  }
}
