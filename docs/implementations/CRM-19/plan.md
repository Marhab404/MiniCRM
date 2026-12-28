# CRM-19 — GraphFrames & Graph Analytics

## Scope and Dependencies

Implement graph-based analytics under `bigdata/graphs/graphframes/` using PySpark and GraphFrames on branch `CRM-19/graphframes-analytics` (branched from `main` `73bfcba`), reusing CRM-17's validated Silver Parquet dataset (`s3a://minicrm-datalake/silver/saas_events`), `minicrm-spark-master`/`minicrm-spark-worker` (`apache/spark:3.5.5`), `minicrm-minio`, and `minicrm-jupyterlab` (`quay.io/jupyter/pyspark-notebook:latest`) while remaining independent of the Next.js frontend and Go backend.

CRM-19 is strictly scoped to:
- Updating `.gitignore` (`!infra/notebooks/crm19_graphframes_analytics.ipynb`).
- Adding `bigdata/graphs/__init__.py` and `bigdata/graphs/graphframes/` (`__init__.py`, `.env.example`, `requirements.txt`, `schema.py`, `graph_analytics.py`):
  - **Runtime & GraphFrames Compatibility (`schema.py`, `graph_analytics.py`):** auto-detects `$SPARK_HOME/RELEASE` (with `SPARK_GRAPHFRAMES_PACKAGES` override) to select `io.graphframes:graphframes-spark3_2.12:0.12.3` + `org.apache.hadoop:hadoop-aws:3.3.4` on Spark 3.5.5 (`spark-master`/`spark-worker`) and `io.graphframes:graphframes-spark4_2.13:0.12.3` + `org.apache.hadoop:hadoop-aws:3.5.0` on Spark 4.x (`jupyterlab`), paired with `graphframes-py==0.12.3` and MinIO S3A configuration.
  - **Graph Construction & Isolation:**
    - Vertex types: `USER`, `ROLE`, `RESOURCE` with tenant-qualified and provenance-isolated IDs (`{source}:{tenant_id}:USER:{user_id}`, `{source}:{tenant_id}:ROLE:{role_id}`, `{source}:{tenant_id}:RESOURCE:{resource_type}:{resource_id}`), explicit `source`, `tenant_id`, `vertex_type`, `entity_id` metadata, and deterministic `graphx_id = xxhash64(id)` (`LongType`).
    - Edge types: `HAS_ROLE` (`USER -> ROLE`), `CAN_ACCESS` (`ROLE -> RESOURCE`), `ACCESSED` (`USER -> RESOURCE`), each carrying `source`, `tenant_id`, event provenance/counts/timestamps, and deterministic `src_graphx_id` / `dst_graphx_id` (`LongType`).
    - Access edges (`ACCESSED`): built exclusively from `status == "SUCCESS"`, non-login (`action != "auth.login"`), tenant-scoped (`tenant_id != "global"`) Silver events, keeping observed access strictly distinct from `CAN_ACCESS` authorized permissions (derived when `--permissions-path` or `--rbac-policy minicrm` permission data is available).
    - Invalid relationship rejection: structural/contract-invalid, un-tenanted (`global`), `UNKNOWN` role, self-loop, dangling, or cross-tenant/cross-source relationships are rejected from the `GraphFrame` and exported to `rejected_relationships/` with `rejection_reason`.
  - **Graph Analytics & Anomaly Review Signals:**
    - GraphFrames motif finding (`g.find(...)`), `inDegrees`, `outDegrees`, and `degrees` analysis.
    - Anomaly detection emitting `REVIEW_SIGNAL` records (never confirmed security violations) for:
      1. `MULTIPLE_ROLE_ASSIGNMENTS` (`USER` with `> 1` distinct `HAS_ROLE` edges in the same `(source, tenant_id)`).
      2. `CROSS_TENANT_RELATIONSHIP` (rejected cross-tenant edges or raw `resource_id`/`user_id` shared across multiple `tenant_id`s within the same `source`).
      3. `UNAUTHORIZED_RESOURCE_ACCESS` (`(u)-[:HAS_ROLE]->(r)` and `(u)-[:ACCESSED]->(res)` without authorizing `(r)-[:CAN_ACCESS]->(res)` where permission data is available).
      4. `HIGH_FANIN_RESOURCE_ACCESS` (`RESOURCE` accessed via `ACCESSED` by `> 10` distinct `USER` vertices).
  - **Deterministic Parquet Snapshot:** exports `vertices/`, `edges/`, `rejected_relationships/`, `analytics/degrees/`, `analytics/motifs/`, and `analytics/anomalies/` in deterministic sorted order with `graphx_id` / `src_graphx_id` / `dst_graphx_id` (`LongType`) reusable by GraphX.
- Adding `bigdata/graphs/graphframes/tests/test_graphframes.py` verifying schema/config, graph integrity, `ACCESSED` vs `CAN_ACCESS` separation, invalid relationship rejection, motif & degree accuracy, all 4 anomaly detectors, tenant & provenance isolation, and deterministic Parquet snapshot round-trip.
- Building and executing `infra/notebooks/crm19_graphframes_analytics.ipynb` inside `minicrm-jupyterlab` and updating [development.md](../../foundation/development.md), [board.md](../board.md), and CRM-19 records.
- Excluded: GraphX implementation, analytics exporters, Next.js frontend / Go backend changes, dashboard integration, and new CRM business features.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `.gitignore`, `bigdata/graphs/graphframes/{schema.py,.env.example,requirements.txt}` | Whitelist CRM-19 notebook; define vertex/edge constants, GraphFrames Spark 3/4 Maven resolver, canonical MiniCRM RBAC permission mapping, and explicit schemas. |
| `bigdata/graphs/graphframes/graph_analytics.py` | PySpark + GraphFrames job building tenant-isolated graphs from CRM-17 Silver Parquet, rejecting invalid edges, computing motifs/degrees/anomalies, and exporting deterministic GraphX-ready Parquet snapshots. |
| `bigdata/graphs/graphframes/tests/test_graphframes.py` | Host unit tests and PySpark + GraphFrames integration tests verifying integrity, isolation, motifs, degrees, anomalies, rejection logic, and deterministic snapshots. |
| `infra/notebooks/crm19_graphframes_analytics.ipynb` | Executed reproducible notebook demonstrating graph construction, visualization, motif queries, anomaly review signals, and Parquet snapshot export. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-19/{plan,progress}.md`. |

## Change Inventory

```text
.
├── M  .gitignore
├── bigdata/
│   └── graphs/
│       ├── A  __init__.py
│       └── graphframes/
│           ├── A  .env.example, __init__.py, graph_analytics.py, requirements.txt, schema.py
│           └── tests/
│               └── A  __init__.py, test_graphframes.py
├── docs/
│   ├── foundation/
│   │   ├── M  development.md
│   │   └── U  architecture.md, production.md
│   └── implementations/
│       ├── M  board.md
│       └── A  CRM-19/
│           └── A  plan.md, progress.md
└── infra/
    └── notebooks/
        └── A  crm19_graphframes_analytics.ipynb
```

## Execution and Acceptance

1. Create `CRM-19/graphframes-analytics` from `main` (`73bfcba`), register `CRM-19` (`To Do` -> `In Progress`) on `board.md`, and push tracking records.
2. Whitelist CRM-19 notebook in `.gitignore`; implement `schema.py`, `.env.example`, `requirements.txt`, and `graph_analytics.py`.
3. Add `tests/test_graphframes.py` and run host `pytest` plus PySpark + GraphFrames tests inside `minicrm-spark-master`.
4. Submit `graph_analytics.py` via `spark-submit --master spark://spark-master:7077` against MinIO `s3a://minicrm-datalake/silver/saas_events` and verify deterministic snapshot Parquet outputs.
5. Build and execute `infra/notebooks/crm19_graphframes_analytics.ipynb` inside `minicrm-jupyterlab` via `jupyter nbconvert --execute`.
6. Update `docs/foundation/development.md`, close `CRM-19/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check origin/main...HEAD`, push cleanly, open PR for Owner review, and stop.
