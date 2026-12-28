package com.minicrm.graphx

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

import org.apache.hadoop.fs.Path
import org.apache.spark.graphx.{Edge, Graph, PartitionStrategy, VertexId}
import org.apache.spark.sql.expressions.Window
import org.apache.spark.sql.{DataFrame, Dataset, SaveMode, SparkSession, functions => F}
import org.apache.spark.storage.StorageLevel

object GraphXConstants {
  val VertexTypes: Set[String] = Set("USER", "ROLE", "RESOURCE")
  val EdgeTypes: Set[String] = Set("HAS_ROLE", "CAN_ACCESS", "ACCESSED")
  val ValidSources: Set[String] = Set("REAL", "SIMULATED")
  val ReviewClassification: String = "REVIEW_SIGNAL"
  val ReviewNote: String = "Potential anomaly signal for review; not a confirmed security violation."

  def resolvePartitionStrategy(name: String): PartitionStrategy =
    name.trim.toLowerCase match {
      case "edgepartition2d" | "2d"                => PartitionStrategy.EdgePartition2D
      case "edgepartition1d" | "1d"                => PartitionStrategy.EdgePartition1D
      case "randomvertexcut" | "random"            => PartitionStrategy.RandomVertexCut
      case "canonicalrandomvertexcut" | "canonical" => PartitionStrategy.CanonicalRandomVertexCut
      case other => throw new IllegalArgumentException(s"Unsupported partition strategy '$other'")
    }
}

final case class VertexAttr(id: String, vertexType: String, source: String, tenantId: String, entityId: String, roleId: Option[String], resourceType: Option[String], label: String) extends Serializable
final case class EdgeAttr(relationship: String, source: String, tenantId: String, isAuthorizedEdge: Boolean, eventCount: Long, actions: Seq[String], allowedActions: Seq[String]) extends Serializable
final case class VertexIdMappingRow(id: String, vertex_id: Long, source_graphx_id: Option[Long], mapping_strategy: String, vertex_type: String, source: String, tenant_id: String, entity_id: String)
final case class DegreeMetricRow(id: String, vertex_id: Long, vertex_type: String, source: String, tenant_id: String, entity_id: String, in_degree: Int, out_degree: Int, degree: Int, accessed_distinct_users: Int, assigned_role_count: Int)
final case class ConnectedComponentRow(id: String, vertex_id: Long, component_id: Long, component_size: Long, vertex_type: String, source: String, tenant_id: String, entity_id: String)
final case class PageRankRow(id: String, vertex_id: Long, pagerank_score: Double, rank_in_tenant_type: Int, vertex_type: String, source: String, tenant_id: String, entity_id: String)
final case class AnomalySignalRow(signal_id: String, signal_type: String, classification: String, severity: String, source: String, tenant_id: String, vertex_id: String, entity_id: String, metric_value: Long, details: String, review_note: String)
final case class ComparisonRow(id: String, vertex_type: String, source: String, tenant_id: String, graphx_in_degree: Int, graphframes_in_degree: Option[Long], graphx_out_degree: Int, graphframes_out_degree: Option[Long], graphx_degree: Int, graphframes_degree: Option[Long], graphx_accessed_distinct_users: Int, graphframes_accessed_distinct_users: Option[Long], graphx_assigned_role_count: Int, graphframes_assigned_role_count: Option[Long], degree_match: Boolean)
final case class BenchmarkRow(snapshot_id: String, engine: String, partition_strategy: String, vertex_count: Long, edge_count: Long, vertex_partitions: Int, edge_partitions: Int, load_ms: Long, build_partition_ms: Long, degrees_ms: Long, connected_components_ms: Long, pagerank_ms: Long, anomalies_ms: Long, comparison_ms: Long, export_ms: Long, total_ms: Long)

final case class GraphXConfig(
    master: String = sys.env.getOrElse("SPARK_MASTER", "spark://spark-master:7077"),
    appName: String = sys.env.getOrElse("GRAPHX_APP_NAME", "MiniCRM-Part6-GraphX"),
    graphframesBase: String = sys.env.getOrElse("GRAPHFRAMES_SNAPSHOT_BASE", "s3a://minicrm-datalake/graphs/graphframes"),
    outputBase: String = sys.env.getOrElse("GRAPHX_OUTPUT_BASE", "s3a://minicrm-datalake/graphs/graphx"),
    snapshotId: String = sys.env.getOrElse("GRAPH_SNAPSHOT_ID", "latest"),
    partitionStrategy: String = sys.env.getOrElse("GRAPHX_PARTITION_STRATEGY", "EdgePartition2D"),
    pageRankTol: Double = sys.env.getOrElse("GRAPHX_PAGERANK_TOL", "0.001").toDouble,
    highFanInThreshold: Int = sys.env.getOrElse("GRAPH_HIGH_FANIN_THRESHOLD", "10").toInt,
    sourceFilter: Option[String] = None,
    tenantFilter: Option[String] = None,
    demo: Boolean = false
)

final case class VertexMappingResult(mappingDf: Dataset[VertexIdMappingRow], strategyUsed: String, vertexCount: Long)
final case class LoadedGraph(graph: Graph[VertexAttr, EdgeAttr], mappingResult: VertexMappingResult, rejectedEdgeCount: Long, partitionStrategyName: String)
final case class GraphXRunSummary(snapshotId: String, outputBase: String, mappingStrategy: String, partitionStrategy: String, vertexCount: Long, edgeCount: Long, rejectedEdgeCount: Long, vertexPartitions: Int, edgePartitions: Int, connectedComponentCount: Long, crossTenantComponentLeakCount: Long, anomalyCount: Long, comparisonRowCount: Long, degreeParityMismatches: Long, benchmark: BenchmarkRow)

object VertexIdMapper {
  /** Reuse collision-free GraphFrames xxhash64 graphx_id or fall back to deterministic 1-based index. */
  def mapVertices(spark: SparkSession, verticesDf: DataFrame): VertexMappingResult = {
    import spark.implicits._
    val cleanDf = verticesDf.filter(F.col("id").isNotNull && F.length(F.trim(F.col("id"))) > 0).dropDuplicates("id").orderBy(F.asc("id")).cache()
    try {
      val total = cleanDf.count()
      val hasCol = cleanDf.columns.contains("graphx_id")
      val canReuse = hasCol && total > 0L && cleanDf.filter(F.col("graphx_id").isNotNull).count() == total && cleanDf.select("graphx_id").distinct().count() == total
      val (mappedDf, strategy) = if (canReuse) {
        (cleanDf.select(F.col("id").cast("string").as("id"), F.col("graphx_id").cast("long").as("vertex_id"), F.col("graphx_id").cast("long").as("source_graphx_id"), F.lit("crm19_xxhash64").as("mapping_strategy"), F.col("vertex_type").cast("string").as("vertex_type"), F.col("source").cast("string").as("source"), F.col("tenant_id").cast("string").as("tenant_id"), F.col("entity_id").cast("string").as("entity_id")), "crm19_xxhash64")
      } else {
        val rdd = cleanDf.select(F.col("id").cast("string"), if (hasCol) F.col("graphx_id").cast("long") else F.lit(null).cast("long"), F.col("vertex_type").cast("string"), F.col("source").cast("string"), F.col("tenant_id").cast("string"), F.col("entity_id").cast("string"))
          .rdd.zipWithIndex().map { case (row, idx) =>
            VertexIdMappingRow(row.getString(0), idx + 1L, if (row.isNullAt(1)) None else Some(row.getLong(1)), "deterministic_sorted_index", row.getString(2), row.getString(3), row.getString(4), row.getString(5))
          }
        (spark.createDataset(rdd).toDF(), "deterministic_sorted_index")
      }
      val ds = mappedDf.as[VertexIdMappingRow].orderBy(F.asc("id")).cache()
      val unique = ds.select("vertex_id").distinct().count()
      require(unique == total, s"VertexId bijection invariant violated: $unique unique IDs for $total vertices")
      VertexMappingResult(ds, strategy, total)
    } finally {
      cleanDf.unpersist()
    }
  }
}

object GraphXAnalytics {
  def sha256Hex(input: String): String =
    MessageDigest.getInstance("SHA-256").digest(input.getBytes(StandardCharsets.UTF_8)).map("%02x".format(_)).mkString

  def createSparkSession(master: String, appName: String, minioEndpoint: Option[String] = None, minioAccessKey: Option[String] = None, minioSecretKey: Option[String] = None): SparkSession = {
    val spark = SparkSession.builder().master(master).appName(appName)
      .config("spark.sql.shuffle.partitions", sys.env.getOrElse("GRAPHX_SHUFFLE_PARTITIONS", "4"))
      .config("spark.hadoop.fs.s3a.endpoint", minioEndpoint.getOrElse(sys.env.getOrElse("MINIO_ENDPOINT", "http://minio:9000")))
      .config("spark.hadoop.fs.s3a.access.key", minioAccessKey.getOrElse(sys.env.getOrElse("MINIO_ACCESS_KEY", "minicrm")))
      .config("spark.hadoop.fs.s3a.secret.key", minioSecretKey.getOrElse(sys.env.getOrElse("MINIO_SECRET_KEY", "minicrm123")))
      .config("spark.hadoop.fs.s3a.path.style.access", sys.env.getOrElse("S3_PATH_STYLE_ACCESS", "true"))
      .config("spark.hadoop.fs.s3a.connection.ssl.enabled", "false")
      .config("spark.hadoop.fs.s3a.impl", "org.apache.hadoop.fs.s3a.S3AFileSystem")
      .getOrCreate()
    spark.sparkContext.setLogLevel("WARN")
    spark
  }

  def buildGraphFromDataFrames(spark: SparkSession, verticesDf: DataFrame, edgesDf: DataFrame, partitionStrategyName: String): LoadedGraph = {
    val strategy = GraphXConstants.resolvePartitionStrategy(partitionStrategyName)
    val mapping = VertexIdMapper.mapVertices(spark, verticesDf)
    val idLookup = mapping.mappingDf.select(F.col("id").as("_v_id"), F.col("vertex_id").as("_mapped_vid"))

    val vertexRdd = verticesDf.dropDuplicates("id").join(idLookup, F.col("id") === F.col("_v_id"), "inner").rdd.map { row =>
      val rIdx = row.fieldIndex("role_id"); val rtIdx = row.fieldIndex("resource_type"); val lIdx = row.fieldIndex("label")
      (row.getAs[Long]("_mapped_vid"), VertexAttr(row.getAs[String]("id"), row.getAs[String]("vertex_type"), row.getAs[String]("source"), row.getAs[String]("tenant_id"), row.getAs[String]("entity_id"), if (row.isNullAt(rIdx)) None else Option(row.getString(rIdx)), if (row.isNullAt(rtIdx)) None else Option(row.getString(rtIdx)), if (row.isNullAt(lIdx)) row.getAs[String]("entity_id") else Option(row.getString(lIdx)).getOrElse("")))
    }

    val srcL = mapping.mappingDf.select(F.col("id").as("_s"), F.col("vertex_id").as("_svid"), F.col("source").as("_ssrc"), F.col("tenant_id").as("_sten"))
    val dstL = mapping.mappingDf.select(F.col("id").as("_d"), F.col("vertex_id").as("_dvid"), F.col("source").as("_dsrc"), F.col("tenant_id").as("_dten"))
    val edgesCls = edgesDf.join(srcL, F.col("src") === F.col("_s"), "left").join(dstL, F.col("dst") === F.col("_d"), "left")
      .withColumn("_valid", F.col("relationship").isin(GraphXConstants.EdgeTypes.toSeq: _*) && F.col("_svid").isNotNull && F.col("_dvid").isNotNull && F.col("_svid") =!= F.col("_dvid") && F.col("source") === F.col("_ssrc") && F.col("source") === F.col("_dsrc") && F.col("tenant_id") === F.col("_sten") && F.col("tenant_id") === F.col("_dten"))
      .cache()

    try {
      val rejected = edgesCls.filter(!F.col("_valid")).count()
      val edgeRdd = edgesCls.filter(F.col("_valid")).rdd.map { row =>
        val aIdx = row.fieldIndex("actions"); val alIdx = row.fieldIndex("allowed_actions")
        Edge(row.getAs[Long]("_svid"), row.getAs[Long]("_dvid"), EdgeAttr(row.getAs[String]("relationship"), row.getAs[String]("source"), row.getAs[String]("tenant_id"), row.getAs[Boolean]("is_authorized_edge"), row.getAs[Long]("event_count"), if (row.isNullAt(aIdx)) Seq.empty else row.getSeq[String](aIdx), if (row.isNullAt(alIdx)) Seq.empty else row.getSeq[String](alIdx)))
      }
      val graph = Graph(vertexRdd, edgeRdd, VertexAttr("MISSING", "UNKNOWN", "UNKNOWN", "unknown", "unknown", None, None, "MISSING"), StorageLevel.MEMORY_AND_DISK, StorageLevel.MEMORY_AND_DISK).partitionBy(strategy).cache()
      graph.vertices.count(); graph.edges.count()
      LoadedGraph(graph, mapping, rejected, strategy.getClass.getSimpleName.stripSuffix("$"))
    } finally {
      edgesCls.unpersist()
    }
  }

  def computeDegrees(spark: SparkSession, graph: Graph[VertexAttr, EdgeAttr]): Dataset[DegreeMetricRow] = {
    import spark.implicits._
    val accIn = graph.subgraph(epred = _.attr.relationship == "ACCESSED").inDegrees
    val roleOut = graph.subgraph(epred = _.attr.relationship == "HAS_ROLE").outDegrees
    val rows = graph.vertices
      .leftJoin(graph.inDegrees) { (_, a, d) => (a, d.getOrElse(0)) }
      .leftJoin(graph.outDegrees) { (_, t, d) => (t._1, t._2, d.getOrElse(0)) }
      .leftJoin(graph.degrees) { (_, t, d) => (t._1, t._2, t._3, d.getOrElse(0)) }
      .leftJoin(accIn) { (_, t, d) => (t._1, t._2, t._3, t._4, d.getOrElse(0)) }
      .leftJoin(roleOut) { (vid, t, d) => val a = t._1; DegreeMetricRow(a.id, vid, a.vertexType, a.source, a.tenantId, a.entityId, t._2, t._3, t._4, t._5, d.getOrElse(0)) }
      .values
    spark.createDataset(rows).orderBy(F.asc("id"))
  }

  def computeConnectedComponents(spark: SparkSession, graph: Graph[VertexAttr, EdgeAttr]): Dataset[ConnectedComponentRow] = {
    import spark.implicits._
    val cc = graph.connectedComponents()
    val raw = graph.vertices.innerJoin(cc.vertices) { (vid, a, cid) => (a.id, vid, cid, a.vertexType, a.source, a.tenantId, a.entityId) }.values
    spark.createDataset(raw).toDF("id", "vertex_id", "component_id", "vertex_type", "source", "tenant_id", "entity_id")
      .withColumn("component_size", F.count("*").over(Window.partitionBy("component_id")))
      .select("id", "vertex_id", "component_id", "component_size", "vertex_type", "source", "tenant_id", "entity_id")
      .as[ConnectedComponentRow].orderBy(F.asc("component_id"), F.asc("id"))
  }

  def computePageRank(spark: SparkSession, graph: Graph[VertexAttr, EdgeAttr], tol: Double): Dataset[PageRankRow] = {
    import spark.implicits._
    val pr = graph.pageRank(tol)
    val raw = graph.vertices.leftJoin(pr.vertices) { (vid, a, s) => (a.id, vid, s.getOrElse(0.0), a.vertexType, a.source, a.tenantId, a.entityId) }.values
    val win = Window.partitionBy("source", "tenant_id", "vertex_type").orderBy(F.desc("pagerank_score"), F.asc("id"))
    spark.createDataset(raw).toDF("id", "vertex_id", "pagerank_score", "vertex_type", "source", "tenant_id", "entity_id")
      .withColumn("rank_in_tenant_type", F.dense_rank().over(win))
      .select("id", "vertex_id", "pagerank_score", "rank_in_tenant_type", "vertex_type", "source", "tenant_id", "entity_id")
      .as[PageRankRow].orderBy(F.desc("pagerank_score"), F.asc("id"))
  }

  def detectAnomalies(spark: SparkSession, graph: Graph[VertexAttr, EdgeAttr], degreesDs: Dataset[DegreeMetricRow], ccDs: Dataset[ConnectedComponentRow], highFanInThreshold: Int): Dataset[AnomalySignalRow] = {
    import spark.implicits._
    val multiRole = degreesDs.filter(r => r.vertex_type == "USER" && r.assigned_role_count > 1).map(r => anomaly("MULTIPLE_ROLE_ASSIGNMENTS", "MEDIUM", r.source, r.tenant_id, r.id, r.entity_id, r.assigned_role_count.toLong, s"User assigned ${r.assigned_role_count} distinct roles in tenant"))
    val highFanIn = degreesDs.filter(r => r.vertex_type == "RESOURCE" && r.accessed_distinct_users > highFanInThreshold).map(r => anomaly("HIGH_FANIN_RESOURCE_ACCESS", "MEDIUM", r.source, r.tenant_id, r.id, r.entity_id, r.accessed_distinct_users.toLong, s"Resource accessed by ${r.accessed_distinct_users} distinct users (threshold > $highFanInThreshold)"))
    val ccLeak = ccDs.groupBy("component_id").agg(F.countDistinct(F.concat_ws(":", F.col("source"), F.col("tenant_id"))).as("sc"), F.min("source").as("source"), F.concat_ws(",", F.array_sort(F.collect_set("tenant_id"))).as("ts"), F.min("id").as("vid"), F.count("*").as("cnt")).filter(F.col("sc") > 1).as[(Long, Long, String, String, String, Long)].map { case (cid, sc, src, ts, vid, m) => anomaly("CROSS_TENANT_COMMUNITY_LEAK", "HIGH", src, ts, vid, cid.toString, sc, s"Connected component $cid ($m vertices) spans $sc tenant/source scopes") }
    val crossRes = spark.createDataset(graph.vertices.values.filter(_.vertexType == "RESOURCE").map(v => (v.source, v.resourceType.getOrElse("unknown"), v.entityId, v.tenantId, v.id))).toDF("source", "resource_type", "entity_id", "tenant_id", "vertex_id")
      .groupBy("source", "resource_type", "entity_id").agg(F.countDistinct("tenant_id").as("tc"), F.concat_ws(",", F.array_sort(F.collect_set("tenant_id"))).as("ts"), F.min("vertex_id").as("vid")).filter(F.col("tc") > 1).as[(String, String, String, Long, String, String)]
      .map { case (src, rt, eid, tc, ts, vid) => anomaly("CROSS_TENANT_RELATIONSHIP", "HIGH", src, ts, vid, eid, tc, s"Resource $rt:$eid referenced across $tc tenants") }

    val scopedTenants = graph.edges.filter(_.attr.relationship == "CAN_ACCESS").map(e => ((e.attr.source, e.attr.tenantId), ())).distinct()
    val rolePerms = graph.edges.filter(_.attr.relationship == "CAN_ACCESS").map(e => ((e.srcId, e.dstId), e.attr.allowedActions.toSet))
    val userRoles = graph.triplets.filter(_.attr.relationship == "HAS_ROLE").map(t => (t.srcId, (t.dstId, t.dstAttr.roleId.getOrElse(t.dstAttr.entityId)))).groupByKey().mapValues(_.toSeq)
    val unauthRdd = graph.triplets.filter(_.attr.relationship == "ACCESSED")
      .map(t => ((t.attr.source, t.attr.tenantId), (t.srcId, t.srcAttr.id, t.dstId, t.dstAttr.id, t.dstAttr.resourceType.getOrElse("unknown"), t.attr.actions.toSet, t.attr.eventCount)))
      .join(scopedTenants).map { case (_, (info, _)) => (info._1, info) }.leftOuterJoin(userRoles)
      .flatMap { case (uVid, (info, rolesOpt)) => rolesOpt.getOrElse(Seq.empty).map { case (rVid, rName) => ((rVid, info._3), (uVid, info._2, info._3, info._4, info._5, rName, info._6, info._7)) } }
      .leftOuterJoin(rolePerms).map { case (_, (i, allow)) => ((i._1, i._3), (i._2, i._4, i._5, i._6, i._7, i._8, allow.exists(a => i._7.subsetOf(a)))) }
      .groupByKey().flatMap { case (_, entries) =>
        val list = entries.toList
        if (list.exists(_._7)) None else {
          val f = list.head; val p = f._1.split(":")
          Some(anomaly("UNAUTHORIZED_RESOURCE_ACCESS", "HIGH", if (p.nonEmpty) p(0) else "UNKNOWN", if (p.length > 1) p(1) else "unknown", f._1, f._2, list.map(_._6).max, s"Roles [${list.map(_._4).distinct.sorted.mkString(",")}] lack CAN_ACCESS for ${f._3} actions [${list.flatMap(_._5).distinct.sorted.mkString(",")}]"))
        }
      }

    multiRole.union(highFanIn).union(ccLeak).union(crossRes).union(spark.createDataset(unauthRdd)).dropDuplicates("signal_id").orderBy(F.asc("signal_type"), F.asc("source"), F.asc("tenant_id"), F.asc("vertex_id"))
  }

  def compareWithGraphFrames(spark: SparkSession, degreesDs: Dataset[DegreeMetricRow], gfDegreesPath: String): Dataset[ComparisonRow] = {
    import spark.implicits._
    val fs = new Path(gfDegreesPath).getFileSystem(spark.sparkContext.hadoopConfiguration)
    if (!fs.exists(new Path(gfDegreesPath))) return spark.emptyDataset[ComparisonRow]
    val gf = spark.read.parquet(gfDegreesPath).select(F.col("id").as("_gid"), F.col("vertex_type").as("_gv"), F.col("source").as("_gs"), F.col("tenant_id").as("_gt"), F.col("in_degree").cast("long").as("graphframes_in_degree"), F.col("out_degree").cast("long").as("graphframes_out_degree"), F.col("degree").cast("long").as("graphframes_degree"), F.col("accessed_distinct_users").cast("long").as("graphframes_accessed_distinct_users"), F.col("assigned_role_count").cast("long").as("graphframes_assigned_role_count"))
    val gx = degreesDs.toDF().select(F.col("id").as("_xid"), F.col("vertex_type").as("_xv"), F.col("source").as("_xs"), F.col("tenant_id").as("_xt"), F.col("in_degree").as("graphx_in_degree"), F.col("out_degree").as("graphx_out_degree"), F.col("degree").as("graphx_degree"), F.col("accessed_distinct_users").as("graphx_accessed_distinct_users"), F.col("assigned_role_count").as("graphx_assigned_role_count"))
    gx.join(gf, F.col("_xid") === F.col("_gid"), "full_outer").select(
      F.coalesce(F.col("_xid"), F.col("_gid")).as("id"), F.coalesce(F.col("_xv"), F.col("_gv")).as("vertex_type"), F.coalesce(F.col("_xs"), F.col("_gs")).as("source"), F.coalesce(F.col("_xt"), F.col("_gt")).as("tenant_id"),
      F.coalesce(F.col("graphx_in_degree"), F.lit(-1)).as("graphx_in_degree"), F.col("graphframes_in_degree"),
      F.coalesce(F.col("graphx_out_degree"), F.lit(-1)).as("graphx_out_degree"), F.col("graphframes_out_degree"),
      F.coalesce(F.col("graphx_degree"), F.lit(-1)).as("graphx_degree"), F.col("graphframes_degree"),
      F.coalesce(F.col("graphx_accessed_distinct_users"), F.lit(-1)).as("graphx_accessed_distinct_users"), F.col("graphframes_accessed_distinct_users"),
      F.coalesce(F.col("graphx_assigned_role_count"), F.lit(-1)).as("graphx_assigned_role_count"), F.col("graphframes_assigned_role_count"),
      (F.col("graphx_in_degree").cast("long") === F.col("graphframes_in_degree") && F.col("graphx_out_degree").cast("long") === F.col("graphframes_out_degree") && F.col("graphx_degree").cast("long") === F.col("graphframes_degree") && F.col("graphx_accessed_distinct_users").cast("long") === F.col("graphframes_accessed_distinct_users") && F.col("graphx_assigned_role_count").cast("long") === F.col("graphframes_assigned_role_count")).as("degree_match")
    ).as[ComparisonRow].orderBy(F.asc("id"))
  }

  def runPipeline(spark: SparkSession, config: GraphXConfig): GraphXRunSummary = {
    import spark.implicits._
    val t0 = System.nanoTime()
    val gfSnap = s"${config.graphframesBase.stripSuffix("/")}/snapshots/${config.snapshotId}"
    val tl = System.nanoTime()
    val rawV = filterScope(spark.read.parquet(s"$gfSnap/vertices"), config.sourceFilter, config.tenantFilter).filter(F.col("vertex_type").isin(GraphXConstants.VertexTypes.toSeq: _*) && F.col("source").isin(GraphXConstants.ValidSources.toSeq: _*) && F.col("tenant_id").isNotNull && F.length(F.trim(F.col("tenant_id"))) > 0).cache()
    val rawE = filterScope(spark.read.parquet(s"$gfSnap/edges"), config.sourceFilter, config.tenantFilter).cache()
    rawV.count(); rawE.count(); val loadMs = ms(tl)

    val tb = System.nanoTime(); val loaded = buildGraphFromDataFrames(spark, rawV, rawE, config.partitionStrategy); rawV.unpersist(); rawE.unpersist(); val buildMs = ms(tb)
    val g = loaded.graph; val vc = g.vertices.count(); val ec = g.edges.count(); val vp = g.vertices.partitions.length; val ep = g.edges.partitions.length
    val td = System.nanoTime(); val degDs = computeDegrees(spark, g).cache(); degDs.count(); val degMs = ms(td)
    val tc = System.nanoTime(); val ccDs = computeConnectedComponents(spark, g).cache(); ccDs.count(); val ccMs = ms(tc)
    val tp = System.nanoTime(); val prDs = computePageRank(spark, g, config.pageRankTol).cache(); prDs.count(); val prMs = ms(tp)
    val ta = System.nanoTime(); val anDs = detectAnomalies(spark, g, degDs, ccDs, config.highFanInThreshold).cache(); val ac = anDs.count(); val anMs = ms(ta)
    val tm = System.nanoTime(); val cmpDs = compareWithGraphFrames(spark, degDs, s"$gfSnap/analytics/degrees").cache(); val cmc = cmpDs.count(); val mis = cmpDs.filter(!F.col("degree_match")).count(); val cmpMs = ms(tm)

    val outSnap = s"${config.outputBase.stripSuffix("/")}/snapshots/${config.snapshotId}"
    val te = System.nanoTime()
    loaded.mappingResult.mappingDf.write.mode(SaveMode.Overwrite).parquet(s"$outSnap/vertex_id_map")
    degDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnap/analytics/degrees")
    ccDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnap/analytics/connected_components")
    prDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnap/analytics/pagerank")
    anDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnap/analytics/anomalies")
    cmpDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnap/analytics/comparison")
    val expMs = ms(te)

    val bench = BenchmarkRow(config.snapshotId, "GraphX", loaded.partitionStrategyName, vc, ec, vp, ep, loadMs, buildMs, degMs, ccMs, prMs, anMs, cmpMs, expMs, ms(t0))
    spark.createDataset(Seq(bench)).write.mode(SaveMode.Overwrite).parquet(s"$outSnap/analytics/benchmarks")
    val ccCount = ccDs.select("component_id").distinct().count()
    val leakCount = ccDs.groupBy("component_id").agg(F.countDistinct(F.concat_ws(":", F.col("source"), F.col("tenant_id"))).as("c")).filter(F.col("c") > 1).count()
    if (config.demo) { prDs.show(10, false); ccDs.show(10, false); anDs.show(10, false); cmpDs.show(10, false) }
    Seq(degDs, ccDs, prDs, anDs, cmpDs).foreach(_.unpersist()); loaded.mappingResult.mappingDf.unpersist(); g.unpersist(false)
    GraphXRunSummary(config.snapshotId, outSnap, loaded.mappingResult.strategyUsed, loaded.partitionStrategyName, vc, ec, loaded.rejectedEdgeCount, vp, ep, ccCount, leakCount, ac, cmc, mis, bench)
  }

  private def anomaly(st: String, sev: String, src: String, tid: String, vid: String, eid: String, mv: Long, det: String): AnomalySignalRow =
    AnomalySignalRow(sha256Hex(s"$st|$src|$tid|$vid|$det"), st, GraphXConstants.ReviewClassification, sev, src, tid, vid, eid, mv, det, GraphXConstants.ReviewNote)

  private def filterScope(df: DataFrame, s: Option[String], t: Option[String]): DataFrame = {
    val ds = s.filter(_.trim.nonEmpty).map(v => df.filter(F.upper(F.trim(F.col("source"))) === v.trim.toUpperCase)).getOrElse(df)
    t.filter(_.trim.nonEmpty).map(v => ds.filter(F.lower(F.trim(F.col("tenant_id"))) === v.trim.toLowerCase)).getOrElse(ds)
  }

  private def ms(t0: Long): Long = (System.nanoTime() - t0) / 1000000L

  def parseArgs(args: Array[String]): GraphXConfig = {
    @scala.annotation.tailrec
    def loop(rem: List[String], acc: GraphXConfig): GraphXConfig = rem match {
      case Nil => acc
      case "--master" :: v :: t               => loop(t, acc.copy(master = v))
      case "--app-name" :: v :: t             => loop(t, acc.copy(appName = v))
      case "--graphframes-base" :: v :: t     => loop(t, acc.copy(graphframesBase = v))
      case "--output-base" :: v :: t          => loop(t, acc.copy(outputBase = v))
      case "--snapshot-id" :: v :: t          => loop(t, acc.copy(snapshotId = v))
      case "--partition-strategy" :: v :: t   => loop(t, acc.copy(partitionStrategy = v))
      case "--pagerank-tol" :: v :: t         => loop(t, acc.copy(pageRankTol = v.toDouble))
      case "--high-fanin-threshold" :: v :: t => loop(t, acc.copy(highFanInThreshold = v.toInt))
      case "--source" :: v :: t               => loop(t, acc.copy(sourceFilter = Some(v)))
      case "--tenant-id" :: v :: t            => loop(t, acc.copy(tenantFilter = Some(v)))
      case "--demo" :: t                      => loop(t, acc.copy(demo = true))
      case u :: _                             => throw new IllegalArgumentException(s"Unknown argument: $u")
    }
    loop(args.toList, GraphXConfig())
  }

  def main(args: Array[String]): Unit = {
    val cfg = parseArgs(args)
    val spark = createSparkSession(cfg.master, cfg.appName)
    try {
      val s = runPipeline(spark, cfg)
      val b = s.benchmark
      println(s"""{"snapshot_id":"${s.snapshotId}","output_base":"${s.outputBase}","mapping_strategy":"${s.mappingStrategy}","partition_strategy":"${s.partitionStrategy}","vertex_count":${s.vertexCount},"edge_count":${s.edgeCount},"rejected_edge_count":${s.rejectedEdgeCount},"connected_component_count":${s.connectedComponentCount},"cross_tenant_component_leak_count":${s.crossTenantComponentLeakCount},"anomaly_count":${s.anomalyCount},"degree_parity_mismatches":${s.degreeParityMismatches},"total_ms":${b.total_ms}}""")
    } finally {
      spark.stop()
    }
  }
}
