package com.minicrm.graphx

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

import org.apache.hadoop.fs.Path
import org.apache.spark.graphx.{Edge, Graph, PartitionStrategy, VertexId}
import org.apache.spark.sql.expressions.Window
import org.apache.spark.sql.{DataFrame, Dataset, SaveMode, SparkSession, functions => F}
import org.apache.spark.storage.StorageLevel

final case class LoadedGraph(
    graph: Graph[VertexAttr, EdgeAttr],
    mappingResult: VertexMappingResult,
    rejectedEdgeCount: Long,
    partitionStrategyName: String
)

final case class GraphXRunSummary(
    snapshotId: String,
    outputBase: String,
    mappingStrategy: String,
    partitionStrategy: String,
    vertexCount: Long,
    edgeCount: Long,
    rejectedEdgeCount: Long,
    vertexPartitions: Int,
    edgePartitions: Int,
    connectedComponentCount: Long,
    crossTenantComponentLeakCount: Long,
    anomalyCount: Long,
    comparisonRowCount: Long,
    degreeParityMismatches: Long,
    benchmark: BenchmarkRow
)

object GraphXAnalytics {

  def sha256Hex(input: String): String = {
    val digest = MessageDigest.getInstance("SHA-256").digest(input.getBytes(StandardCharsets.UTF_8))
    digest.map("%02x".format(_)).mkString
  }

  def createSparkSession(
      master: String,
      appName: String,
      minioEndpoint: Option[String] = None,
      minioAccessKey: Option[String] = None,
      minioSecretKey: Option[String] = None
  ): SparkSession = {
    val endpoint = minioEndpoint.getOrElse(sys.env.getOrElse("MINIO_ENDPOINT", "http://minio:9000"))
    val accessKey = minioAccessKey.getOrElse(sys.env.getOrElse("MINIO_ACCESS_KEY", "minicrm"))
    val secretKey = minioSecretKey.getOrElse(sys.env.getOrElse("MINIO_SECRET_KEY", "minicrm123"))
    val pathStyle = sys.env.getOrElse("S3_PATH_STYLE_ACCESS", "true")

    val spark = SparkSession
      .builder()
      .master(master)
      .appName(appName)
      .config("spark.sql.shuffle.partitions", sys.env.getOrElse("GRAPHX_SHUFFLE_PARTITIONS", "4"))
      .config("spark.hadoop.fs.s3a.endpoint", endpoint)
      .config("spark.hadoop.fs.s3a.access.key", accessKey)
      .config("spark.hadoop.fs.s3a.secret.key", secretKey)
      .config("spark.hadoop.fs.s3a.path.style.access", pathStyle)
      .config("spark.hadoop.fs.s3a.connection.ssl.enabled", "false")
      .config("spark.hadoop.fs.s3a.impl", "org.apache.hadoop.fs.s3a.S3AFileSystem")
      .getOrCreate()

    spark.sparkContext.setLogLevel("WARN")
    spark
  }

  def loadAndBuildGraph(
      spark: SparkSession,
      verticesPath: String,
      edgesPath: String,
      partitionStrategyName: String,
      sourceFilter: Option[String] = None,
      tenantFilter: Option[String] = None
  ): LoadedGraph = {
    val rawVertices = applyFilters(spark.read.parquet(verticesPath), sourceFilter, tenantFilter)
      .filter(
        F.col("vertex_type").isin(GraphXConstants.VertexTypes.toSeq: _*) &&
          F.col("source").isin(GraphXConstants.ValidSources.toSeq: _*) &&
          F.col("tenant_id").isNotNull &&
          F.length(F.trim(F.col("tenant_id"))) > 0
      )

    val rawEdges = applyFilters(spark.read.parquet(edgesPath), sourceFilter, tenantFilter)

    buildGraphFromDataFrames(spark, rawVertices, rawEdges, partitionStrategyName)
  }

  def buildGraphFromDataFrames(
      spark: SparkSession,
      verticesDf: DataFrame,
      edgesDf: DataFrame,
      partitionStrategyName: String
  ): LoadedGraph = {
    val strategy: PartitionStrategy = GraphXConstants.resolvePartitionStrategy(partitionStrategyName)
    val mappingResult = VertexIdMapper.mapVertices(spark, verticesDf)

    val idLookup = mappingResult.mappingDf.select(
      F.col("id").as("_v_id"),
      F.col("vertex_id").as("_mapped_vid")
    )

    val verticesJoined = verticesDf
      .dropDuplicates("id")
      .join(idLookup, F.col("id") === F.col("_v_id"), "inner")

    val vertexRdd = verticesJoined.rdd.map { row =>
      val vid = row.getAs[Long]("_mapped_vid")
      val roleIdx = row.fieldIndex("role_id")
      val rtypeIdx = row.fieldIndex("resource_type")
      val labelIdx = row.fieldIndex("label")
      val attr = VertexAttr(
        id = row.getAs[String]("id"),
        vertexType = row.getAs[String]("vertex_type"),
        source = row.getAs[String]("source"),
        tenantId = row.getAs[String]("tenant_id"),
        entityId = row.getAs[String]("entity_id"),
        roleId = if (row.isNullAt(roleIdx)) None else Option(row.getString(roleIdx)),
        resourceType = if (row.isNullAt(rtypeIdx)) None else Option(row.getString(rtypeIdx)),
        label = if (row.isNullAt(labelIdx)) row.getAs[String]("entity_id") else Option(row.getString(labelIdx)).getOrElse("")
      )
      (vid, attr)
    }

    val srcLookup = mappingResult.mappingDf.select(
      F.col("id").as("_src_str"),
      F.col("vertex_id").as("_src_vid"),
      F.col("source").as("_src_source"),
      F.col("tenant_id").as("_src_tenant")
    )
    val dstLookup = mappingResult.mappingDf.select(
      F.col("id").as("_dst_str"),
      F.col("vertex_id").as("_dst_vid"),
      F.col("source").as("_dst_source"),
      F.col("tenant_id").as("_dst_tenant")
    )

    val edgesWithEndpoints = edgesDf
      .join(srcLookup, F.col("src") === F.col("_src_str"), "left")
      .join(dstLookup, F.col("dst") === F.col("_dst_str"), "left")
      .withColumn(
        "_is_valid",
        F.col("relationship").isin(GraphXConstants.EdgeTypes.toSeq: _*) &&
          F.col("_src_vid").isNotNull &&
          F.col("_dst_vid").isNotNull &&
          F.col("_src_vid") =!= F.col("_dst_vid") &&
          F.col("source") === F.col("_src_source") &&
          F.col("source") === F.col("_dst_source") &&
          F.col("tenant_id") === F.col("_src_tenant") &&
          F.col("tenant_id") === F.col("_dst_tenant")
      )
      .cache()

    try {
      val rejectedCount = edgesWithEndpoints.filter(!F.col("_is_valid")).count()
      val validEdgeRdd = edgesWithEndpoints
        .filter(F.col("_is_valid"))
        .rdd
        .map { row =>
          val srcVid = row.getAs[Long]("_src_vid")
          val dstVid = row.getAs[Long]("_dst_vid")
          val actionsIdx = row.fieldIndex("actions")
          val allowedIdx = row.fieldIndex("allowed_actions")
          val actions =
            if (row.isNullAt(actionsIdx)) Seq.empty[String]
            else row.getSeq[String](actionsIdx)
          val allowed =
            if (row.isNullAt(allowedIdx)) Seq.empty[String]
            else row.getSeq[String](allowedIdx)

          val attr = EdgeAttr(
            relationship = row.getAs[String]("relationship"),
            source = row.getAs[String]("source"),
            tenantId = row.getAs[String]("tenant_id"),
            isAuthorizedEdge = row.getAs[Boolean]("is_authorized_edge"),
            eventCount = row.getAs[Long]("event_count"),
            actions = actions,
            allowedActions = allowed
          )
          Edge(srcVid, dstVid, attr)
        }

      val defaultVertex = VertexAttr("MISSING", "UNKNOWN", "UNKNOWN", "unknown", "unknown", None, None, "MISSING")
      val baseGraph = Graph(vertexRdd, validEdgeRdd, defaultVertex, StorageLevel.MEMORY_AND_DISK, StorageLevel.MEMORY_AND_DISK)
      val partitionedGraph = baseGraph.partitionBy(strategy).cache()

      // Materialize vertex and edge RDDs once so subsequent timings reflect algorithm cost cleanly.
      partitionedGraph.vertices.count()
      partitionedGraph.edges.count()

      LoadedGraph(partitionedGraph, mappingResult, rejectedCount, strategy.getClass.getSimpleName.stripSuffix("$"))
    } finally {
      edgesWithEndpoints.unpersist()
    }
  }

  def computeDegrees(spark: SparkSession, graph: Graph[VertexAttr, EdgeAttr]): Dataset[DegreeMetricRow] = {
    import spark.implicits._

    val inDeg = graph.inDegrees
    val outDeg = graph.outDegrees
    val totDeg = graph.degrees

    val accessedIn = graph
      .subgraph(epred = e => e.attr.relationship == "ACCESSED")
      .inDegrees
    val roleOut = graph
      .subgraph(epred = e => e.attr.relationship == "HAS_ROLE")
      .outDegrees

    val rowsRdd = graph.vertices
      .leftJoin(inDeg) { (_, attr, d) => (attr, d.getOrElse(0)) }
      .leftJoin(outDeg) { (_, tup, d) => (tup._1, tup._2, d.getOrElse(0)) }
      .leftJoin(totDeg) { (_, tup, d) => (tup._1, tup._2, tup._3, d.getOrElse(0)) }
      .leftJoin(accessedIn) { (_, tup, d) => (tup._1, tup._2, tup._3, tup._4, d.getOrElse(0)) }
      .leftJoin(roleOut) { (vid, tup, d) =>
        val attr = tup._1
        DegreeMetricRow(
          id = attr.id,
          vertex_id = vid,
          vertex_type = attr.vertexType,
          source = attr.source,
          tenant_id = attr.tenantId,
          entity_id = attr.entityId,
          in_degree = tup._2,
          out_degree = tup._3,
          degree = tup._4,
          accessed_distinct_users = tup._5,
          assigned_role_count = d.getOrElse(0)
        )
      }
      .values

    spark.createDataset(rowsRdd).orderBy(F.asc("id"))
  }

  def computeConnectedComponents(
      spark: SparkSession,
      graph: Graph[VertexAttr, EdgeAttr]
  ): Dataset[ConnectedComponentRow] = {
    import spark.implicits._

    val ccGraph = graph.connectedComponents()
    val rawRows = graph.vertices
      .innerJoin(ccGraph.vertices) { (vid, attr, compId) =>
        (
          attr.id,
          vid,
          compId,
          attr.vertexType,
          attr.source,
          attr.tenantId,
          attr.entityId
        )
      }
      .values

    val df = spark.createDataset(rawRows).toDF(
      "id", "vertex_id", "component_id", "vertex_type", "source", "tenant_id", "entity_id"
    )
    val win = Window.partitionBy("component_id")
    df.withColumn("component_size", F.count("*").over(win))
      .select(
        "id", "vertex_id", "component_id", "component_size",
        "vertex_type", "source", "tenant_id", "entity_id"
      )
      .as[ConnectedComponentRow]
      .orderBy(F.asc("component_id"), F.asc("id"))
  }

  def computePageRank(
      spark: SparkSession,
      graph: Graph[VertexAttr, EdgeAttr],
      tol: Double
  ): Dataset[PageRankRow] = {
    import spark.implicits._

    val prGraph = graph.pageRank(tol)
    val rawRows = graph.vertices
      .leftJoin(prGraph.vertices) { (vid, attr, scoreOpt) =>
        (
          attr.id,
          vid,
          scoreOpt.getOrElse(0.0),
          attr.vertexType,
          attr.source,
          attr.tenantId,
          attr.entityId
        )
      }
      .values

    val df = spark.createDataset(rawRows).toDF(
      "id", "vertex_id", "pagerank_score", "vertex_type", "source", "tenant_id", "entity_id"
    )
    val rankWin = Window
      .partitionBy("source", "tenant_id", "vertex_type")
      .orderBy(F.desc("pagerank_score"), F.asc("id"))

    df.withColumn("rank_in_tenant_type", F.dense_rank().over(rankWin))
      .select(
        "id", "vertex_id", "pagerank_score", "rank_in_tenant_type",
        "vertex_type", "source", "tenant_id", "entity_id"
      )
      .as[PageRankRow]
      .orderBy(F.desc("pagerank_score"), F.asc("id"))
  }

  def detectAnomalies(
      spark: SparkSession,
      graph: Graph[VertexAttr, EdgeAttr],
      degreesDs: Dataset[DegreeMetricRow],
      ccDs: Dataset[ConnectedComponentRow],
      highFanInThreshold: Int
  ): Dataset[AnomalySignalRow] = {
    import spark.implicits._

    // 1. Multiple role assignments
    val multiRole = degreesDs
      .filter(r => r.vertex_type == "USER" && r.assigned_role_count > 1)
      .map { r =>
        val details = s"User assigned ${r.assigned_role_count} distinct roles in tenant"
        buildAnomaly(
          "MULTIPLE_ROLE_ASSIGNMENTS", "MEDIUM", r.source, r.tenant_id,
          r.id, r.entity_id, r.assigned_role_count.toLong, details
        )
      }

    // 2. High fan-in resources (> threshold distinct users)
    val highFanIn = degreesDs
      .filter(r => r.vertex_type == "RESOURCE" && r.accessed_distinct_users > highFanInThreshold)
      .map { r =>
        val details = s"Resource accessed by ${r.accessed_distinct_users} distinct users (threshold > $highFanInThreshold)"
        buildAnomaly(
          "HIGH_FANIN_RESOURCE_ACCESS", "MEDIUM", r.source, r.tenant_id,
          r.id, r.entity_id, r.accessed_distinct_users.toLong, details
        )
      }

    // 3. Cross-tenant / cross-provenance community leaks via Connected Components
    val ccLeak = ccDs
      .groupBy("component_id")
      .agg(
        F.countDistinct(F.concat_ws(":", F.col("source"), F.col("tenant_id"))).as("scope_count"),
        F.min("source").as("source"),
        F.concat_ws(",", F.array_sort(F.collect_set("tenant_id"))).as("tenants"),
        F.min("id").as("vertex_id"),
        F.count("*").as("member_count")
      )
      .filter(F.col("scope_count") > 1)
      .as[(Long, Long, String, String, String, Long)]
      .map { case (compId, scopeCnt, src, tenants, vid, members) =>
        val details = s"Connected component $compId ($members vertices) spans $scopeCnt tenant/source scopes"
        buildAnomaly(
          "CROSS_TENANT_COMMUNITY_LEAK", "HIGH", src, tenants,
          vid, compId.toString, scopeCnt, details
        )
      }

    // 3b. Raw resource UUID observed across multiple tenants within the same provenance source
    val crossTenantResource = spark
      .createDataset(
        graph.vertices.values
          .filter(_.vertexType == "RESOURCE")
          .map(v => ((v.source, v.resourceType.getOrElse("unknown"), v.entityId), (v.tenantId, v.id)))
      )
      .toDF("key", "val")
      .select(
        F.col("key._1").as("source"),
        F.col("key._2").as("resource_type"),
        F.col("key._3").as("entity_id"),
        F.col("val._1").as("tenant_id"),
        F.col("val._2").as("vertex_id")
      )
      .groupBy("source", "resource_type", "entity_id")
      .agg(
        F.countDistinct("tenant_id").as("tenant_count"),
        F.concat_ws(",", F.array_sort(F.collect_set("tenant_id"))).as("tenants"),
        F.min("vertex_id").as("vertex_id")
      )
      .filter(F.col("tenant_count") > 1)
      .as[(String, String, String, Long, String, String)]
      .map { case (src, rtype, eid, tCnt, tenants, vid) =>
        val details = s"Resource $rtype:$eid referenced across $tCnt tenants"
        buildAnomaly(
          "CROSS_TENANT_RELATIONSHIP", "HIGH", src, tenants,
          vid, eid, tCnt, details
        )
      }

    // 4. Unauthorized resource access via distributed GraphX triplets when CAN_ACCESS permission data exists
    val scopedTenantsRdd = graph.edges
      .filter(_.attr.relationship == "CAN_ACCESS")
      .map(e => ((e.attr.source, e.attr.tenantId), ()))
      .distinct()

    val rolePermRdd = graph.edges
      .filter(_.attr.relationship == "CAN_ACCESS")
      .map(e => ((e.srcId, e.dstId), e.attr.allowedActions.toSet))

    val userRolesRdd = graph.triplets
      .filter(_.attr.relationship == "HAS_ROLE")
      .map(t => (t.srcId, (t.dstId, t.dstAttr.roleId.getOrElse(t.dstAttr.entityId))))
      .groupByKey()
      .mapValues(_.toSeq)

    val accessedTriplets = graph.triplets
      .filter(_.attr.relationship == "ACCESSED")
      .map { t =>
        (
          (t.attr.source, t.attr.tenantId),
          (t.srcId, t.srcAttr.id, t.dstId, t.dstAttr.id, t.dstAttr.resourceType.getOrElse("unknown"), t.attr.actions.toSet, t.attr.eventCount)
        )
      }
      .join(scopedTenantsRdd)
      .map { case (_, (accessInfo, _)) => (accessInfo._1, accessInfo) }
      .leftOuterJoin(userRolesRdd)
      .flatMap { case (uVid, (accessInfo, rolesOpt)) =>
        val roles = rolesOpt.getOrElse(Seq.empty)
        if (roles.isEmpty) Seq.empty
        else {
          val (_, uStr, resVid, resStr, resType, obsActions, evCount) = accessInfo
          roles.map { case (roleVid, roleName) =>
            ((roleVid, resVid), (uVid, uStr, resVid, resStr, resType, roleName, obsActions, evCount))
          }
        }
      }
      .leftOuterJoin(rolePermRdd)
      .map { case (_, (info, allowedOpt)) =>
        val (uVid, uStr, resVid, resStr, resType, roleName, obsActions, evCount) = info
        val authorized = allowedOpt.exists(allowed => obsActions.subsetOf(allowed))
        ((uVid, resVid), (uStr, resStr, resType, roleName, obsActions, evCount, authorized))
      }
      .groupByKey()
      .flatMap { case (_, entries) =>
        val list = entries.toList
        val anyAuthorized = list.exists(_._7)
        if (anyAuthorized) None
        else {
          val first = list.head
          val roles = list.map(_._4).distinct.sorted.mkString(",")
          val actions = list.flatMap(_._5).distinct.sorted.mkString(",")
          val maxCount = list.map(_._6).max
          val parts = first._1.split(":")
          val src = if (parts.nonEmpty) parts(0) else "UNKNOWN"
          val tid = if (parts.length > 1) parts(1) else "unknown"
          val details = s"Roles [$roles] lack CAN_ACCESS for ${first._3} actions [$actions]"
          Some(
            buildAnomaly(
              "UNAUTHORIZED_RESOURCE_ACCESS", "HIGH", src, tid,
              first._1, first._2, maxCount, details
            )
          )
        }
      }

    val unauthDs = spark.createDataset(accessedTriplets)

    multiRole
      .union(highFanIn)
      .union(ccLeak)
      .union(crossTenantResource)
      .union(unauthDs)
      .dropDuplicates("signal_id")
      .orderBy(F.asc("signal_type"), F.asc("source"), F.asc("tenant_id"), F.asc("vertex_id"))
  }

  def compareWithGraphFrames(
      spark: SparkSession,
      degreesDs: Dataset[DegreeMetricRow],
      gfDegreesPath: String
  ): Dataset[ComparisonRow] = {
    import spark.implicits._

    val fs = new Path(gfDegreesPath).getFileSystem(spark.sparkContext.hadoopConfiguration)
    if (!fs.exists(new Path(gfDegreesPath))) {
      return spark.emptyDataset[ComparisonRow]
    }

    val gfDf = spark.read.parquet(gfDegreesPath).select(
      F.col("id").as("_gf_id"),
      F.col("vertex_type").as("_gf_vtype"),
      F.col("source").as("_gf_source"),
      F.col("tenant_id").as("_gf_tenant"),
      F.col("in_degree").cast("long").as("graphframes_in_degree"),
      F.col("out_degree").cast("long").as("graphframes_out_degree"),
      F.col("degree").cast("long").as("graphframes_degree"),
      F.col("accessed_distinct_users").cast("long").as("graphframes_accessed_distinct_users"),
      F.col("assigned_role_count").cast("long").as("graphframes_assigned_role_count")
    )

    val gxDf = degreesDs.toDF().select(
      F.col("id").as("_gx_id"),
      F.col("vertex_type").as("_gx_vtype"),
      F.col("source").as("_gx_source"),
      F.col("tenant_id").as("_gx_tenant"),
      F.col("in_degree").as("graphx_in_degree"),
      F.col("out_degree").as("graphx_out_degree"),
      F.col("degree").as("graphx_degree"),
      F.col("accessed_distinct_users").as("graphx_accessed_distinct_users"),
      F.col("assigned_role_count").as("graphx_assigned_role_count")
    )

    gxDf
      .join(gfDf, F.col("_gx_id") === F.col("_gf_id"), "full_outer")
      .select(
        F.coalesce(F.col("_gx_id"), F.col("_gf_id")).as("id"),
        F.coalesce(F.col("_gx_vtype"), F.col("_gf_vtype")).as("vertex_type"),
        F.coalesce(F.col("_gx_source"), F.col("_gf_source")).as("source"),
        F.coalesce(F.col("_gx_tenant"), F.col("_gf_tenant")).as("tenant_id"),
        F.coalesce(F.col("graphx_in_degree"), F.lit(-1)).as("graphx_in_degree"),
        F.col("graphframes_in_degree"),
        F.coalesce(F.col("graphx_out_degree"), F.lit(-1)).as("graphx_out_degree"),
        F.col("graphframes_out_degree"),
        F.coalesce(F.col("graphx_degree"), F.lit(-1)).as("graphx_degree"),
        F.col("graphframes_degree"),
        F.coalesce(F.col("graphx_accessed_distinct_users"), F.lit(-1)).as("graphx_accessed_distinct_users"),
        F.col("graphframes_accessed_distinct_users"),
        F.coalesce(F.col("graphx_assigned_role_count"), F.lit(-1)).as("graphx_assigned_role_count"),
        F.col("graphframes_assigned_role_count"),
        (
          F.col("graphx_in_degree").cast("long") === F.col("graphframes_in_degree") &&
            F.col("graphx_out_degree").cast("long") === F.col("graphframes_out_degree") &&
            F.col("graphx_degree").cast("long") === F.col("graphframes_degree") &&
            F.col("graphx_accessed_distinct_users").cast("long") === F.col("graphframes_accessed_distinct_users") &&
            F.col("graphx_assigned_role_count").cast("long") === F.col("graphframes_assigned_role_count")
        ).as("degree_match")
      )
      .as[ComparisonRow]
      .orderBy(F.asc("id"))
  }

  def runPipeline(spark: SparkSession, config: GraphXConfig): GraphXRunSummary = {
    import spark.implicits._

    val tStart = System.nanoTime()
    val gfSnapBase = s"${config.graphframesBase.stripSuffix("/")}/snapshots/${config.snapshotId}"
    val verticesPath = s"$gfSnapBase/vertices"
    val edgesPath = s"$gfSnapBase/edges"
    val gfDegreesPath = s"$gfSnapBase/analytics/degrees"

    val tLoad0 = System.nanoTime()
    val rawVertices = applyFilters(spark.read.parquet(verticesPath), config.sourceFilter, config.tenantFilter)
      .filter(
        F.col("vertex_type").isin(GraphXConstants.VertexTypes.toSeq: _*) &&
          F.col("source").isin(GraphXConstants.ValidSources.toSeq: _*) &&
          F.col("tenant_id").isNotNull &&
          F.length(F.trim(F.col("tenant_id"))) > 0
      )
      .cache()
    val rawEdges = applyFilters(spark.read.parquet(edgesPath), config.sourceFilter, config.tenantFilter).cache()
    rawVertices.count()
    rawEdges.count()
    val loadMs = elapsedMs(tLoad0)

    val tBuild0 = System.nanoTime()
    val loaded = buildGraphFromDataFrames(spark, rawVertices, rawEdges, config.partitionStrategy)
    rawVertices.unpersist()
    rawEdges.unpersist()
    val buildPartitionMs = elapsedMs(tBuild0)

    val graph = loaded.graph
    val vCount = graph.vertices.count()
    val eCount = graph.edges.count()
    val vParts = graph.vertices.partitions.length
    val eParts = graph.edges.partitions.length

    val tDeg0 = System.nanoTime()
    val degreesDs = computeDegrees(spark, graph).cache()
    degreesDs.count()
    val degreesMs = elapsedMs(tDeg0)

    val tCc0 = System.nanoTime()
    val ccDs = computeConnectedComponents(spark, graph).cache()
    ccDs.count()
    val ccMs = elapsedMs(tCc0)

    val tPr0 = System.nanoTime()
    val prDs = computePageRank(spark, graph, config.pageRankTol).cache()
    prDs.count()
    val prMs = elapsedMs(tPr0)

    val tAnom0 = System.nanoTime()
    val anomaliesDs = detectAnomalies(spark, graph, degreesDs, ccDs, config.highFanInThreshold).cache()
    val anomalyCount = anomaliesDs.count()
    val anomaliesMs = elapsedMs(tAnom0)

    val tCmp0 = System.nanoTime()
    val comparisonDs = compareWithGraphFrames(spark, degreesDs, gfDegreesPath).cache()
    val comparisonCount = comparisonDs.count()
    val mismatches = comparisonDs.filter(!F.col("degree_match")).count()
    val comparisonMs = elapsedMs(tCmp0)

    val outSnapBase = s"${config.outputBase.stripSuffix("/")}/snapshots/${config.snapshotId}"
    val tExp0 = System.nanoTime()
    loaded.mappingResult.mappingDf.write.mode(SaveMode.Overwrite).parquet(s"$outSnapBase/vertex_id_map")
    degreesDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnapBase/analytics/degrees")
    ccDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnapBase/analytics/connected_components")
    prDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnapBase/analytics/pagerank")
    anomaliesDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnapBase/analytics/anomalies")
    comparisonDs.write.mode(SaveMode.Overwrite).parquet(s"$outSnapBase/analytics/comparison")
    val exportMs = elapsedMs(tExp0)

    val totalMs = elapsedMs(tStart)
    val benchmark = BenchmarkRow(
      snapshot_id = config.snapshotId,
      engine = "GraphX",
      partition_strategy = loaded.partitionStrategyName,
      vertex_count = vCount,
      edge_count = eCount,
      vertex_partitions = vParts,
      edge_partitions = eParts,
      load_ms = loadMs,
      build_partition_ms = buildPartitionMs,
      degrees_ms = degreesMs,
      connected_components_ms = ccMs,
      pagerank_ms = prMs,
      anomalies_ms = anomaliesMs,
      comparison_ms = comparisonMs,
      export_ms = exportMs,
      total_ms = totalMs
    )
    spark.createDataset(Seq(benchmark)).write.mode(SaveMode.Overwrite).parquet(s"$outSnapBase/analytics/benchmarks")

    val ccCount = ccDs.select("component_id").distinct().count()
    val crossTenantLeakCount = ccDs
      .groupBy("component_id")
      .agg(F.countDistinct(F.concat_ws(":", F.col("source"), F.col("tenant_id"))).as("cnt"))
      .filter(F.col("cnt") > 1)
      .count()

    if (config.demo) {
      printDemoReport(prDs, ccDs, anomaliesDs, comparisonDs, benchmark)
    }

    degreesDs.unpersist()
    ccDs.unpersist()
    prDs.unpersist()
    anomaliesDs.unpersist()
    comparisonDs.unpersist()
    loaded.mappingResult.mappingDf.unpersist()
    graph.unpersist(blocking = false)

    GraphXRunSummary(
      snapshotId = config.snapshotId,
      outputBase = outSnapBase,
      mappingStrategy = loaded.mappingResult.strategyUsed,
      partitionStrategy = loaded.partitionStrategyName,
      vertexCount = vCount,
      edgeCount = eCount,
      rejectedEdgeCount = loaded.rejectedEdgeCount,
      vertexPartitions = vParts,
      edgePartitions = eParts,
      connectedComponentCount = ccCount,
      crossTenantComponentLeakCount = crossTenantLeakCount,
      anomalyCount = anomalyCount,
      comparisonRowCount = comparisonCount,
      degreeParityMismatches = mismatches,
      benchmark = benchmark
    )
  }

  private def buildAnomaly(
      signalType: String,
      severity: String,
      source: String,
      tenantId: String,
      vertexId: String,
      entityId: String,
      metricValue: Long,
      details: String
  ): AnomalySignalRow =
    AnomalySignalRow(
      signal_id = sha256Hex(s"$signalType|$source|$tenantId|$vertexId|$details"),
      signal_type = signalType,
      classification = GraphXConstants.ReviewClassification,
      severity = severity,
      source = source,
      tenant_id = tenantId,
      vertex_id = vertexId,
      entity_id = entityId,
      metric_value = metricValue,
      details = details,
      review_note = GraphXConstants.ReviewNote
    )

  private def applyFilters(
      df: DataFrame,
      sourceFilter: Option[String],
      tenantFilter: Option[String]
  ): DataFrame = {
    val withSource = sourceFilter match {
      case Some(s) if s.trim.nonEmpty => df.filter(F.upper(F.trim(F.col("source"))) === s.trim.toUpperCase)
      case _                          => df
    }
    tenantFilter match {
      case Some(t) if t.trim.nonEmpty => withSource.filter(F.lower(F.trim(F.col("tenant_id"))) === t.trim.toLowerCase)
      case _                          => withSource
    }
  }

  private def elapsedMs(startNs: Long): Long = (System.nanoTime() - startNs) / 1000000L

  private def printDemoReport(
      prDs: Dataset[PageRankRow],
      ccDs: Dataset[ConnectedComponentRow],
      anomaliesDs: Dataset[AnomalySignalRow],
      comparisonDs: Dataset[ComparisonRow],
      benchmark: BenchmarkRow
  ): Unit = {
    println("=== GraphX Top Influential Vertices (PageRank) ===")
    prDs.select("source", "tenant_id", "vertex_type", "entity_id", "pagerank_score", "rank_in_tenant_type")
      .show(10, truncate = false)

    println("=== GraphX Connected Communities Summary ===")
    ccDs.groupBy("component_id", "source", "tenant_id")
      .agg(
        F.count("*").as("members"),
        F.sum(F.when(F.col("vertex_type") === "USER", 1).otherwise(0)).as("users"),
        F.sum(F.when(F.col("vertex_type") === "ROLE", 1).otherwise(0)).as("roles"),
        F.sum(F.when(F.col("vertex_type") === "RESOURCE", 1).otherwise(0)).as("resources")
      )
      .orderBy(F.desc("members"), F.asc("component_id"))
      .show(10, truncate = false)

    println("=== GraphX Anomaly Review Signals ===")
    anomaliesDs.select("signal_type", "classification", "severity", "source", "metric_value", "details")
      .show(10, truncate = false)

    println("=== GraphX vs GraphFrames Degree Parity Sample ===")
    comparisonDs.select(
      "id", "graphx_in_degree", "graphframes_in_degree",
      "graphx_out_degree", "graphframes_out_degree", "graphx_degree", "graphframes_degree", "degree_match"
    ).show(10, truncate = false)

    println(
      s"=== GraphX Execution Timing (${benchmark.partition_strategy}) === " +
        s"load=${benchmark.load_ms}ms build=${benchmark.build_partition_ms}ms " +
        s"degrees=${benchmark.degrees_ms}ms cc=${benchmark.connected_components_ms}ms " +
        s"pagerank=${benchmark.pagerank_ms}ms anomalies=${benchmark.anomalies_ms}ms " +
        s"compare=${benchmark.comparison_ms}ms export=${benchmark.export_ms}ms total=${benchmark.total_ms}ms"
    )
  }

  def parseArgs(args: Array[String]): GraphXConfig = {
    @scala.annotation.tailrec
    def loop(rem: List[String], acc: GraphXConfig): GraphXConfig = rem match {
      case Nil => acc
      case "--master" :: v :: tail             => loop(tail, acc.copy(master = v))
      case "--app-name" :: v :: tail           => loop(tail, acc.copy(appName = v))
      case "--graphframes-base" :: v :: tail   => loop(tail, acc.copy(graphframesBase = v))
      case "--output-base" :: v :: tail        => loop(tail, acc.copy(outputBase = v))
      case "--snapshot-id" :: v :: tail        => loop(tail, acc.copy(snapshotId = v))
      case "--partition-strategy" :: v :: tail => loop(tail, acc.copy(partitionStrategy = v))
      case "--pagerank-tol" :: v :: tail       => loop(tail, acc.copy(pageRankTol = v.toDouble))
      case "--high-fanin-threshold" :: v :: tail => loop(tail, acc.copy(highFanInThreshold = v.toInt))
      case "--source" :: v :: tail             => loop(tail, acc.copy(sourceFilter = Some(v)))
      case "--tenant-id" :: v :: tail          => loop(tail, acc.copy(tenantFilter = Some(v)))
      case "--demo" :: tail                    => loop(tail, acc.copy(demo = true))
      case unknown :: _ =>
        throw new IllegalArgumentException(s"Unknown argument: $unknown")
    }
    loop(args.toList, GraphXConfig())
  }

  def main(args: Array[String]): Unit = {
    val cfg = parseArgs(args)
    val spark = createSparkSession(cfg.master, cfg.appName)
    try {
      val summary = runPipeline(spark, cfg)
      println(summaryToJson(summary))
    } finally {
      spark.stop()
    }
  }

  def summaryToJson(s: GraphXRunSummary): String = {
    val b = s.benchmark
    s"""{
       |  "snapshot_id": "${s.snapshotId}",
       |  "output_base": "${s.outputBase}",
       |  "mapping_strategy": "${s.mappingStrategy}",
       |  "partition_strategy": "${s.partitionStrategy}",
       |  "vertex_count": ${s.vertexCount},
       |  "edge_count": ${s.edgeCount},
       |  "rejected_edge_count": ${s.rejectedEdgeCount},
       |  "vertex_partitions": ${s.vertexPartitions},
       |  "edge_partitions": ${s.edgePartitions},
       |  "connected_component_count": ${s.connectedComponentCount},
       |  "cross_tenant_component_leak_count": ${s.crossTenantComponentLeakCount},
       |  "anomaly_count": ${s.anomalyCount},
       |  "comparison_row_count": ${s.comparisonRowCount},
       |  "degree_parity_mismatches": ${s.degreeParityMismatches},
       |  "timings_ms": {
       |    "load": ${b.load_ms},
       |    "build_partition": ${b.build_partition_ms},
       |    "degrees": ${b.degrees_ms},
       |    "connected_components": ${b.connected_components_ms},
       |    "pagerank": ${b.pagerank_ms},
       |    "anomalies": ${b.anomalies_ms},
       |    "comparison": ${b.comparison_ms},
       |    "export": ${b.export_ms},
       |    "total": ${b.total_ms}
       |  }
       |}""".stripMargin
  }
}
