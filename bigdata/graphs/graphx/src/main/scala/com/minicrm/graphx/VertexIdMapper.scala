package com.minicrm.graphx

import org.apache.spark.sql.{DataFrame, Dataset, SparkSession, functions => F}

final case class VertexMappingResult(
    mappingDf: Dataset[VertexIdMappingRow],
    strategyUsed: String,
    vertexCount: Long
)

object VertexIdMapper {

  /**
   * Map tenant-qualified vertex string identifiers deterministically to unique GraphX VertexId (Long) values.
   *
   * Reuses CRM-19's `graphx_id` (`xxhash64(id)`) when present and collision-free across all vertices;
   * otherwise falls back deterministically to 1-based sorted `zipWithIndex` ordered by `id`.
   */
  def mapVertices(spark: SparkSession, verticesDf: DataFrame): VertexMappingResult = {
    import spark.implicits._

    val cleanDf = verticesDf
      .filter(F.col("id").isNotNull && F.length(F.trim(F.col("id"))) > 0)
      .dropDuplicates("id")
      .orderBy(F.asc("id"))
      .cache()

    try {
      val totalCount = cleanDf.count()
      val hasGraphXIdCol = cleanDf.columns.contains("graphx_id")

      val canReuseGraphXId =
        if (!hasGraphXIdCol || totalCount == 0L) false
        else {
          val nonNullCount = cleanDf.filter(F.col("graphx_id").isNotNull).count()
          val distinctHashCount = cleanDf.select("graphx_id").distinct().count()
          nonNullCount == totalCount && distinctHashCount == totalCount
        }

      val (mappedDf, strategy) =
        if (canReuseGraphXId) {
          val df = cleanDf.select(
            F.col("id").cast("string").as("id"),
            F.col("graphx_id").cast("long").as("vertex_id"),
            F.col("graphx_id").cast("long").as("source_graphx_id"),
            F.lit("crm19_xxhash64").as("mapping_strategy"),
            F.col("vertex_type").cast("string").as("vertex_type"),
            F.col("source").cast("string").as("source"),
            F.col("tenant_id").cast("string").as("tenant_id"),
            F.col("entity_id").cast("string").as("entity_id")
          )
          (df, "crm19_xxhash64")
        } else {
          val hasCol = hasGraphXIdCol
          val indexedRdd = cleanDf
            .select(
              F.col("id").cast("string"),
              if (hasCol) F.col("graphx_id").cast("long") else F.lit(null).cast("long"),
              F.col("vertex_type").cast("string"),
              F.col("source").cast("string"),
              F.col("tenant_id").cast("string"),
              F.col("entity_id").cast("string")
            )
            .rdd
            .zipWithIndex()
            .map { case (row, idx) =>
              val srcHash = if (row.isNullAt(1)) None else Some(row.getLong(1))
              VertexIdMappingRow(
                id = row.getString(0),
                vertex_id = idx + 1L,
                source_graphx_id = srcHash,
                mapping_strategy = "deterministic_sorted_index",
                vertex_type = row.getString(2),
                source = row.getString(3),
                tenant_id = row.getString(4),
                entity_id = row.getString(5)
              )
            }
          (spark.createDataset(indexedRdd).toDF(), "deterministic_sorted_index")
        }

      val resultDs = mappedDf.as[VertexIdMappingRow].orderBy(F.asc("id")).cache()
      val uniqueMappedIds = resultDs.select("vertex_id").distinct().count()
      require(
        uniqueMappedIds == totalCount,
        s"VertexId bijection invariant violated: $uniqueMappedIds unique IDs for $totalCount vertices"
      )

      VertexMappingResult(resultDs, strategy, totalCount)
    } finally {
      cleanDf.unpersist()
    }
  }
}
