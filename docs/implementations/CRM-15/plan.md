# CRM-15 — Spark DataFrames & SQL Analytics

## Scope and Dependencies

Implement distributed analytical processing over the 50,000+ historical JSON Lines SaaS events and 200 synthetic tenants generated in CRM-13 using Apache Spark DataFrames and Spark SQL (`bigdata/batch/`), executed on the existing Apache Spark `3.5.5` cluster (`spark://spark-master:7077`) and demonstrated in a reproducible Jupyter notebook (`infra/notebooks/crm15_spark_sql_analytics.ipynb`). Execution requires Project Owner approval, Docker Compose Spark + JupyterLab services, and Python `3.8+`.

CRM-15 is strictly scoped to:
- Updating `.gitignore` (`!infra/notebooks/crm15_spark_sql_analytics.ipynb`, ignoring `bigdata/datasets/parquet/` and `*.parquet`) and `bigdata/batch/.env.example`.
- Defining explicit typed Spark `StructType` schemas (`bigdata/batch/schemas.py`):
  - `EVENT_SCHEMA` aligned with the 11-field CRM-8 `ActivityEvent` contract plus `_corrupt_record` (`PERMISSIVE` mode) for malformed JSON isolation.
  - `TENANT_SCHEMA` for `tenants.jsonl`.
  - Pure helper `classify_duration_ms` implementing `FAST` (`< 200` ms), `MEDIUM` (`200..500` ms inclusive), and `SLOW` (`> 500` ms).
- Implementing `bigdata/batch/sql_analytics.py` (Python `3.8`-compatible) performing:
  - Explicit-schema JSONL ingestion, UUID/timestamp/status/duration cleaning, and `dropDuplicates(["event_id"])` deduplication.
  - Broadcast join (`broadcast(tenants_df)`) enriching events with `tenant_code`, `sector`, and `plan`.
  - Both DataFrame API and Spark SQL queries computing `total_operations`, `success_count`, `failure_count`, `denied_count`, `success_rate_pct`, `error_rate_pct`, `avg_duration_ms`, `total_success_duration_ms`, `avg_success_duration_ms`, and latency tier counts by **tenant**, **sector**, and **subscription plan**.
  - Python `@udf` vs. native `F.when/otherwise` execution benchmark + classification parity validation.
  - Query plan inspection via `explain(True)` highlighting Catalyst (predicate pushdown, column pruning, constant folding, `BroadcastHashJoin`) and Tungsten (`WholeStageCodegen`, off-heap binary memory management) optimizations.
  - Partitioned Parquet export (`parquet/events` partitioned by `sector`, `parquet/tenant_metrics` partitioned by `plan`) and runtime + metric parity comparison against CRM-14 RDD processing.
- Writing `bigdata/batch/tests/test_sql_analytics.py` verifying schema compliance, corrupt-record filtering, boundary classification (`199`/`200`/`500`/`501` ms), UDF vs. native parity, DataFrame vs. Spark SQL parity, Parquet round-trip, and numerical consistency with CRM-14 RDD metrics.
- Executing `infra/notebooks/crm15_spark_sql_analytics.ipynb` inside `minicrm-jupyterlab` and updating [development.md](../../foundation/development.md) and CRM-15 tracking records.
- Excluded: Structured Streaming, Bronze/Silver/Gold pipelines, Delta Lake, graph analytics, BI dashboards, and any coupling with Go or Next.js.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `.gitignore`, `bigdata/batch/.env.example` | Whitelist executed CRM-15 notebook, ignore Parquet artifacts, and configure Spark DataFrame/SQL paths. |
| `bigdata/batch/schemas.py` | Explicit `StructType` schemas (`EVENT_SCHEMA`, `TENANT_SCHEMA`) and `classify_duration_ms` helper. |
| `bigdata/batch/sql_analytics.py` | Spark DataFrames & Spark SQL analytical job, UDF benchmark, `explain(True)` diagnostics, Parquet export, and RDD comparison. |
| `bigdata/batch/tests/test_sql_analytics.py` | Unit and PySpark DataFrame/SQL tests verifying schemas, transformations, Parquet output, and RDD parity. |
| `infra/notebooks/crm15_spark_sql_analytics.ipynb` | Executed reproducible Jupyter notebook with Catalyst/Tungsten plan analysis and RDD vs. DataFrame/SQL benchmarks. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-15/{plan,progress}.md`. |

## Change Inventory

```text
.
├── .gitignore
├── bigdata/
│   └── batch/
│       ├── M  .env.example
│       ├── A  schemas.py, sql_analytics.py
│       └── tests/
│           └── A  test_sql_analytics.py
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-15/
│           └── A  plan.md, progress.md
└── infra/
    └── notebooks/
        └── A  crm15_spark_sql_analytics.ipynb
```

## Execution and Acceptance

1. Create `CRM-15/spark-sql-analytics` from `main`, register `CRM-15` as `In Progress` on `board.md`, and push tracking docs.
2. Update `.gitignore`, `bigdata/batch/.env.example`, and implement `schemas.py`, `sql_analytics.py`, and `test_sql_analytics.py`.
3. Build and execute `infra/notebooks/crm15_spark_sql_analytics.ipynb` inside `minicrm-jupyterlab` (`jupyter nbconvert --execute`).
4. Verify tests (`test_batch.py` and `test_sql_analytics.py`) inside `minicrm-spark-master`, execute `spark-submit --master spark://spark-master:7077 /opt/minicrm/bigdata/batch/sql_analytics.py`, inspect generated partitioned Parquet directories, and verify 100% numeric consistency with CRM-14 RDD outputs.
5. Update `docs/foundation/development.md`, close `CRM-15/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check origin/main...HEAD`, push cleanly, and stop for Owner review.
