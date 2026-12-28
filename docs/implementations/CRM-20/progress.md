# CRM-20 — Progress

**Status:** PASS
**Branch:** `CRM-20/graphx-analytics`
**Base Branch:** `CRM-19/graphframes-analytics` (`f0a1467`)
**Implementation Commit:** `51bf59d` / Docs Commit: `3f4cf84` (`3f4cf84b7f94378dfc9e70e96a99fc68e952ecff`)

## Approval

The Project Owner approved the CRM-20 GraphX & Distributed Graph Analytics plan ("Yes") on 2026-12-27.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Branched `CRM-20/graphx-analytics` from `CRM-19/graphframes-analytics` (`f0a1467`), created `CRM-20/plan.md` and `CRM-20/progress.md`, and registered `CRM-20` (`To Do` -> `In Progress`) on [board.md](../board.md) (`def2016`). |
| Implement Scala GraphX project, models, and VertexId mapper | Added `bigdata/graphs/graphx/` (`build.sbt`, `project/build.properties`, `.gitignore`, `.env.example`, `GraphXModels.scala`, `VertexIdMapper.scala`, `GraphXAnalytics.scala`, `examples/demo_queries.scala`) targeting Scala `2.12.18` / Spark `3.5.5`, supporting bijective `VertexId` mapping (`crm19_xxhash64` reuse with `deterministic_sorted_index` fallback), tenant & `REAL`/`SIMULATED` isolation, configurable GraphX edge partitioning, degrees, Connected Components, PageRank, anomaly detection (`REVIEW_SIGNAL`), GraphFrames parity comparison, stage timing telemetry, and Parquet exports (`51bf59d`). |
| Add ScalaTest suite, build JAR, and run cluster jobs | Added `GraphXAnalyticsSpec.scala`, passed `sbt test package` (`2/2` suites/tests passed), verified distributed `spark-submit --master spark://spark-master:7077` against MinIO `crm19_v1` with both `EdgePartition2D` and `RandomVertexCut`, and executed `examples/demo_queries.scala` in `spark-shell` (`51bf59d`). |
| Update foundation documentation | Updated [development.md](../../foundation/development.md) with CRM-20 architecture summary, `sbt`/`spark-submit`/`spark-shell` commands, and test verification row (`3f4cf84`). |
| Finalize closure and open PR | Marked `CRM-20` `Done` on [board.md](../board.md), verified `git diff --check`, pushed closure, and opened PR for Owner review. |

## Verification

- **ScalaTest & JAR build (`sbt test package` in `sbtscala/scala-sbt:eclipse-temurin-jammy-11.0.22_7_1.9.9_2.12.18`):**
  `Ran in 14s 741ms` -> `Total number of tests run: 2, Suites: completed 1, Tests: succeeded 2, failed 0` (`VertexIdMapper` collision/missing fallback + full GraphX pipeline, isolation, Connected Components, PageRank, anomalies, GraphFrames parity, and deterministic Parquet re-run).
- **Distributed cluster `spark-submit` (`EdgePartition2D` with `--demo`, `spark://spark-master:7077`):**
  `snapshot_id: crm19_v1`, `mapping_strategy: crm19_xxhash64`, `vertex_count: 128`, `edge_count: 283`, `rejected_edge_count: 0`, `connected_component_count: 7`, `cross_tenant_component_leak_count: 0`, `anomaly_count: 4` (`CROSS_TENANT_RELATIONSHIP`, `HIGH_FANIN_RESOURCE_ACCESS`, `MULTIPLE_ROLE_ASSIGNMENTS`, `UNAUTHORIZED_RESOURCE_ACCESS`), `comparison_row_count: 128`, `degree_parity_mismatches: 0`.
  Timings (`EdgePartition2D`): `load=4424ms`, `build_partition=3786ms`, `degrees=581ms`, `connected_components=929ms`, `pagerank=775ms`, `anomalies=1572ms`, `comparison=601ms`, `export=2233ms`, `total=14945ms`.
- **Distributed cluster `spark-submit` (`RandomVertexCut`, `spark://spark-master:7077`):**
  Same snapshot (`128` vertices, `283` edges, `0` parity mismatches, `4` anomalies), timings: `load=3915ms`, `build_partition=3505ms`, `degrees=445ms`, `connected_components=920ms`, `pagerank=687ms`, `anomalies=1544ms`, `comparison=616ms`, `export=2235ms`, `total=13917ms`.
- **Academic `spark-shell` walkthrough (`examples/demo_queries.scala`):**
  Executed cleanly on `spark://spark-master:7077` -> exit `0`, `Degree Parity Mismatches: 0`, displaying Top 5 influential resources by PageRank and 7 isolated tenant/source communities.
- **Git hygiene:** `git diff --check origin/CRM-19/graphframes-analytics...HEAD` -> clean.

## GraphX vs. GraphFrames Comparison & Scalability Notes

- **API Model:** GraphFrames operates over Catalyst-optimized DataFrames/SQL with declarative structural pattern matching (`g.find("(u)-[hr]->(r); (u)-[acc]->(res)")`), whereas GraphX operates over strongly typed, immutable `VertexRDD[VertexAttr]` / `EdgeRDD[EdgeAttr]` vertex-cut partitions using Pregel/message passing.
- **Algorithmic Strength:** GraphFrames required `.localCheckpoint(eager=True)` in CRM-19 to prevent Catalyst logical plan explosion across chained joins/unions, while GraphX natively executes iterative `connectedComponents()`, `pageRank(tol)`, and `subgraph` degree aggregations directly over partitioned RDDs with zero Catalyst plan overhead (`581ms` degrees, `929ms` CC, `775ms` PageRank on `EdgePartition2D`).
- **Partitioning & Scalability:** On the 128-vertex / 283-edge snapshot (`1` partition per RDD on a 1-core worker), `RandomVertexCut` (`13917ms`) and `EdgePartition2D` (`14945ms`) performed within noise; at multi-executor scale with skewed high-fan-in `RESOURCE` / `ROLE` hubs, `EdgePartition2D` bounds vertex replication to $O(\sqrt{P})$ per hub compared to $O(P)$ under naive 1D cuts.
