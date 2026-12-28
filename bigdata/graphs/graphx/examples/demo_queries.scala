// Academic spark-shell demonstration for MiniCRM CRM-20 (GraphX & Distributed Graph Analytics).
// Usage inside minicrm-spark-master:
//   /opt/spark/bin/spark-shell --master spark://spark-master:7077 \
//     --jars /opt/minicrm/bigdata/graphs/graphx/target/scala-2.12/minicrm-graphx_2.12-0.1.0.jar \
//     --packages org.apache.hadoop:hadoop-aws:3.3.4 \
//     -i /opt/minicrm/bigdata/graphs/graphx/examples/demo_queries.scala

import com.minicrm.graphx.{GraphXAnalytics, GraphXConfig}
import org.apache.spark.sql.{functions => F}

// Configure S3A MinIO access on active spark-shell SparkSession
spark.sparkContext.hadoopConfiguration.set("fs.s3a.endpoint", sys.env.getOrElse("MINIO_ENDPOINT", "http://minio:9000"))
spark.sparkContext.hadoopConfiguration.set("fs.s3a.access.key", sys.env.getOrElse("MINIO_ACCESS_KEY", "minicrm"))
spark.sparkContext.hadoopConfiguration.set("fs.s3a.secret.key", sys.env.getOrElse("MINIO_SECRET_KEY", "minicrm123"))
spark.sparkContext.hadoopConfiguration.set("fs.s3a.path.style.access", "true")
spark.sparkContext.hadoopConfiguration.set("fs.s3a.connection.ssl.enabled", "false")
spark.sparkContext.hadoopConfiguration.set("fs.s3a.impl", "org.apache.hadoop.fs.s3a.S3AFileSystem")

val snapshotId = sys.env.getOrElse("GRAPH_SNAPSHOT_ID", "crm19_v1")
val gfBase = sys.env.getOrElse("GRAPHFRAMES_SNAPSHOT_BASE", "s3a://minicrm-datalake/graphs/graphframes")
val gxBase = sys.env.getOrElse("GRAPHX_OUTPUT_BASE", "s3a://minicrm-datalake/graphs/graphx")

// 1. Run full GraphX distributed pipeline with demo summary
val summary = GraphXAnalytics.runPipeline(
  spark,
  GraphXConfig(
    master = spark.sparkContext.master,
    graphframesBase = gfBase,
    outputBase = gxBase,
    snapshotId = snapshotId,
    partitionStrategy = "EdgePartition2D",
    demo = true
  )
)
println(GraphXAnalytics.summaryToJson(summary))

// 2. Inspect deterministic GraphX vs GraphFrames degree parity & PageRank in Spark SQL
val snapPath = s"$gxBase/snapshots/$snapshotId"
val prDf = spark.read.parquet(s"$snapPath/analytics/pagerank")
val ccDf = spark.read.parquet(s"$snapPath/analytics/connected_components")
val cmpDf = spark.read.parquet(s"$snapPath/analytics/comparison")

println("Top 5 Influential Resources by PageRank:")
prDf.filter(F.col("vertex_type") === "RESOURCE")
  .select("source", "tenant_id", "entity_id", "pagerank_score", "rank_in_tenant_type")
  .orderBy(F.desc("pagerank_score"))
  .show(5, truncate = false)

println("Connected Components by Source & Tenant:")
ccDf.groupBy("source", "tenant_id", "component_id", "component_size")
  .count()
  .orderBy(F.desc("component_size"))
  .show(10, truncate = false)

println("Degree Parity Mismatches (expected 0):")
println(cmpDf.filter(!F.col("degree_match")).count())
