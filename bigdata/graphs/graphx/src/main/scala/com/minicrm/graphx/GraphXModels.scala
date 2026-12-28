package com.minicrm.graphx

import org.apache.spark.graphx.PartitionStrategy

object GraphXConstants {
  val VertexTypes: Set[String] = Set("USER", "ROLE", "RESOURCE")
  val EdgeTypes: Set[String] = Set("HAS_ROLE", "CAN_ACCESS", "ACCESSED")
  val ValidSources: Set[String] = Set("REAL", "SIMULATED")
  val ReviewClassification: String = "REVIEW_SIGNAL"
  val ReviewNote: String = "Potential anomaly signal for review; not a confirmed security violation."

  def resolvePartitionStrategy(name: String): PartitionStrategy =
    name.trim.toLowerCase match {
      case "edgepartition2d" | "2d"               => PartitionStrategy.EdgePartition2D
      case "edgepartition1d" | "1d"               => PartitionStrategy.EdgePartition1D
      case "randomvertexcut" | "random"           => PartitionStrategy.RandomVertexCut
      case "canonicalrandomvertexcut" | "canonical" => PartitionStrategy.CanonicalRandomVertexCut
      case other =>
        throw new IllegalArgumentException(
          s"Unsupported partition strategy '$other'. Use EdgePartition2D, EdgePartition1D, RandomVertexCut, or CanonicalRandomVertexCut."
        )
    }
}

final case class VertexAttr(
    id: String,
    vertexType: String,
    source: String,
    tenantId: String,
    entityId: String,
    roleId: Option[String],
    resourceType: Option[String],
    label: String
) extends Serializable

final case class EdgeAttr(
    relationship: String,
    source: String,
    tenantId: String,
    isAuthorizedEdge: Boolean,
    eventCount: Long,
    actions: Seq[String],
    allowedActions: Seq[String]
) extends Serializable

final case class VertexIdMappingRow(
    id: String,
    vertex_id: Long,
    source_graphx_id: Option[Long],
    mapping_strategy: String,
    vertex_type: String,
    source: String,
    tenant_id: String,
    entity_id: String
)

final case class DegreeMetricRow(
    id: String,
    vertex_id: Long,
    vertex_type: String,
    source: String,
    tenant_id: String,
    entity_id: String,
    in_degree: Int,
    out_degree: Int,
    degree: Int,
    accessed_distinct_users: Int,
    assigned_role_count: Int
)

final case class ConnectedComponentRow(
    id: String,
    vertex_id: Long,
    component_id: Long,
    component_size: Long,
    vertex_type: String,
    source: String,
    tenant_id: String,
    entity_id: String
)

final case class PageRankRow(
    id: String,
    vertex_id: Long,
    pagerank_score: Double,
    rank_in_tenant_type: Int,
    vertex_type: String,
    source: String,
    tenant_id: String,
    entity_id: String
)

final case class AnomalySignalRow(
    signal_id: String,
    signal_type: String,
    classification: String,
    severity: String,
    source: String,
    tenant_id: String,
    vertex_id: String,
    entity_id: String,
    metric_value: Long,
    details: String,
    review_note: String
)

final case class ComparisonRow(
    id: String,
    vertex_type: String,
    source: String,
    tenant_id: String,
    graphx_in_degree: Int,
    graphframes_in_degree: Option[Long],
    graphx_out_degree: Int,
    graphframes_out_degree: Option[Long],
    graphx_degree: Int,
    graphframes_degree: Option[Long],
    graphx_accessed_distinct_users: Int,
    graphframes_accessed_distinct_users: Option[Long],
    graphx_assigned_role_count: Int,
    graphframes_assigned_role_count: Option[Long],
    degree_match: Boolean
)

final case class BenchmarkRow(
    snapshot_id: String,
    engine: String,
    partition_strategy: String,
    vertex_count: Long,
    edge_count: Long,
    vertex_partitions: Int,
    edge_partitions: Int,
    load_ms: Long,
    build_partition_ms: Long,
    degrees_ms: Long,
    connected_components_ms: Long,
    pagerank_ms: Long,
    anomalies_ms: Long,
    comparison_ms: Long,
    export_ms: Long,
    total_ms: Long
)

final case class GraphXConfig(
    master: String = sys.env.getOrElse("SPARK_MASTER", "spark://spark-master:7077"),
    appName: String = sys.env.getOrElse("GRAPHX_APP_NAME", "MiniCRM-GraphX-Analytics"),
    graphframesBase: String = sys.env.getOrElse("GRAPHFRAMES_SNAPSHOT_BASE", "s3a://minicrm-datalake/graphs/graphframes"),
    outputBase: String = sys.env.getOrElse("GRAPHX_OUTPUT_BASE", "s3a://minicrm-datalake/graphs/graphx"),
    snapshotId: String = sys.env.getOrElse("GRAPH_SNAPSHOT_ID", "crm19_v1"),
    partitionStrategy: String = sys.env.getOrElse("GRAPHX_PARTITION_STRATEGY", "EdgePartition2D"),
    pageRankTol: Double = sys.env.getOrElse("GRAPHX_PAGERANK_TOL", "0.001").toDouble,
    highFanInThreshold: Int = sys.env.getOrElse("GRAPH_HIGH_FANIN_THRESHOLD", "10").toInt,
    sourceFilter: Option[String] = None,
    tenantFilter: Option[String] = None,
    demo: Boolean = false
)
