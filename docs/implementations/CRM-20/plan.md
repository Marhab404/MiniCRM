# CRM-20 — GraphX & Distributed Graph Analytics

## Scope and Dependencies

Implement distributed graph analytics under `bigdata/graphs/graphx/` using Apache Spark GraphX and Scala on branch `CRM-20/graphx-analytics` (branched from `CRM-19/graphframes-analytics` `f0a1467`), reusing CRM-19's deterministic GraphFrames Parquet snapshot (`s3a://minicrm-datalake/graphs/graphframes/snapshots/<snapshot_id>/`), `minicrm-spark-master`/`minicrm-spark-worker` (`apache/spark:3.5.5`, Scala `2.12`, Java `11`), and `minicrm-minio` (`s3a://minicrm-datalake`) while keeping complete independence from Next.js and Go services.

CRM-20 is strictly scoped to:
- Adding `bigdata/graphs/graphx/`:
  - `build.sbt`, `project/build.properties`, `.gitignore`, `.env.example` targeting **Scala 2.12.18** and **Spark 3.5.5** (`spark-core`, `spark-sql`, `spark-graphx` in `provided` scope; `scalatest` in `test` scope).
  - `GraphXModels.scala`: typed `VertexAttr` (`USER`, `ROLE`, `RESOURCE`), `EdgeAttr` (`HAS_ROLE`, `CAN_ACCESS`, `ACCESSED`), `PartitionStrategy` resolver (`EdgePartition2D` default, `RandomVertexCut`, `CanonicalRandomVertexCut`, `EdgePartition1D`), stage timing & benchmark models, and review-signal anomaly models.
  - `VertexIdMapper.scala`: deterministic, bijective `VertexId: Long` mapping over CRM-19 tenant-qualified vertex IDs (`{source}:{tenant_id}:...`), reusing `graphx_id` (`xxhash64`) when present and collision-free, with deterministic sorted `zipWithIndex` (`1L + idx`) fallback on collision/missing IDs, exporting `vertex_id_map/` in Parquet.
  - `GraphXAnalytics.scala`:
    - Loads CRM-19 Parquet `vertices/`, `edges/`, and optional `analytics/degrees/` & `analytics/anomalies/`.
    - Validates vertex/edge types and enforces strict tenant isolation and `REAL`/`SIMULATED` provenance separation before building `Graph[VertexAttr, EdgeAttr]`.
    - Computes GraphX `inDegrees`, `outDegrees`, `degrees` (plus subgraph `ACCESSED` distinct users and `HAS_ROLE` role counts), `connectedComponents()`, and `pageRank(tol)` per `(source, tenant_id)`.
    - Identifies influential vertices, connected communities, and anomaly review signals (`MULTIPLE_ROLE_ASSIGNMENTS`, `HIGH_FANIN_RESOURCE_ACCESS`, `UNAUTHORIZED_RESOURCE_ACCESS` via `aggregateMessages`, `CROSS_TENANT_COMMUNITY_LEAK`).
    - Compares GraphX vs. GraphFrames degree & anomaly results on the same snapshot and benchmarks stage timings and partition counts.
    - Exports deterministic Parquet results (`vertex_id_map/`, `analytics/degrees/`, `analytics/connected_components/`, `analytics/pagerank/`, `analytics/anomalies/`, `analytics/comparison/`, `analytics/benchmarks/`) plus `--demo` academic summary output.
  - `examples/demo_queries.scala`: reproducible `spark-shell` academic demonstration script.
- Adding `bigdata/graphs/graphx/src/test/scala/com/minicrm/graphx/GraphXAnalyticsSpec.scala` verifying deterministic `VertexId` mapping & collision fallback, vertex/edge preservation, tenant & provenance isolation, Connected Components / PageRank / degree accuracy, GraphX vs. GraphFrames parity, and Parquet export round-trip.
- Updating [development.md](../../foundation/development.md), [board.md](../board.md), and CRM-20 records.
- Excluded: analytics exporters, Next.js frontend / Go backend changes, dashboard integration, and new CRM business features.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `bigdata/graphs/graphx/{build.sbt,project/build.properties,.gitignore,.env.example}` | Scala 2.12 / Spark 3.5.5 GraphX project configuration and runtime defaults. |
| `bigdata/graphs/graphx/src/main/scala/com/minicrm/graphx/*.scala` | `GraphXModels`, `VertexIdMapper`, and `GraphXAnalytics` (degrees, Connected Components, PageRank, anomalies, GraphFrames parity & benchmark, Parquet exports, `--demo`). |
| `bigdata/graphs/graphx/examples/demo_queries.scala` | Academic `spark-shell` demonstration script over CRM-19/CRM-20 Parquet snapshots. |
| `bigdata/graphs/graphx/src/test/scala/com/minicrm/graphx/GraphXAnalyticsSpec.scala` | ScalaTest + Spark GraphX unit and integration suite. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-20/{plan,progress}.md`. |

## Change Inventory

```text
.
├── docs/
│   ├── foundation/
│   │   ├── M  development.md
│   │   └── U  architecture.md, production.md
│   └── implementations/
│       ├── M  board.md
│       └── A  CRM-20/
│           └── A  plan.md, progress.md
└── bigdata/
    └── graphs/
        ├── U  __init__.py, graphframes/
        └── graphx/
            ├── A  .env.example, .gitignore, build.sbt
            ├── A  examples/
            │   └── A  demo_queries.scala
            ├── A  project/
            │   └── A  build.properties
            └── A  src/
                ├── main/scala/com/minicrm/graphx/
                │   └── A  GraphXAnalytics.scala, GraphXModels.scala, VertexIdMapper.scala
                └── test/scala/com/minicrm/graphx/
                    └── A  GraphXAnalyticsSpec.scala
```

## Execution and Acceptance

1. Branch `CRM-20/graphx-analytics` from `CRM-19/graphframes-analytics` (`f0a1467`), register `CRM-20` (`To Do` -> `In Progress`) on `board.md`, and push tracking docs.
2. Implement `build.sbt`, `GraphXModels.scala`, `VertexIdMapper.scala`, `GraphXAnalytics.scala`, and `examples/demo_queries.scala`.
3. Implement `GraphXAnalyticsSpec.scala` and run `sbt test` + `sbt package` (via Scala 2.12 / Java 11 container).
4. Submit packaged GraphX JAR via `spark-submit --master spark://spark-master:7077` against CRM-19 MinIO snapshot `s3a://minicrm-datalake/graphs/graphframes/snapshots/crm19_v1` and verify parity, benchmarks, and Parquet exports.
5. Update `docs/foundation/development.md`, close `CRM-20/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check`, push cleanly, open PR for Owner review, and stop.
