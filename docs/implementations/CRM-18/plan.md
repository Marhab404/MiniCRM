# CRM-18 — Gold Aggregations, Delta Lake & Streaming Recovery

## Scope and Dependencies

Implement the Gold analytical layer under `bigdata/streaming/` using PySpark Structured Streaming and Delta Lake on branch `CRM-18/gold-delta-streaming` (branched from `origin/main` `73bfcba`), reusing CRM-17's Silver Parquet dataset (`s3a://minicrm-datalake/silver/saas_events`), `minicrm-kafka`, `minicrm-spark-master`/`minicrm-spark-worker` (`Spark 3.5.5`), `minicrm-minio`, and `minicrm-jupyterlab` (`Spark 4.3.0`) while remaining completely independent of Next.js and Go services.

CRM-18 is strictly scoped to:
- Updating `.gitignore` (`!infra/notebooks/crm18_gold_delta_recovery.ipynb`), `bigdata/streaming/requirements.txt` (`delta-spark`), and `bigdata/streaming/.env.example` (Gold Delta paths & independent checkpoints).
- Extending `bigdata/streaming/schema.py` (`get_silver_read_schema()`, keeping CRM-16/17 exports intact).
- Implementing `bigdata/streaming/gold_aggregations.py`:
  - `create_gold_spark_session()`: Configures Delta Lake runtime packages (`io.delta:delta-spark_2.12:3.3.3` on Spark `3.5.5`; `io.delta:delta-spark_2.13:4.3.1` on Spark `4.3.0`), `DeltaSparkSessionExtension`, `DeltaCatalog`, and `spark.delta.logStore.s3a.impl=io.delta.storage.S3SingleDriverLogStore`.
  - `read_silver_stream()`: Incrementally streams CRM-17 Silver Parquet (`s3a://minicrm-datalake/silver/saas_events`) with explicit schema, `basePath`, `*.parquet` glob filter, and `maxFilesPerTrigger`.
  - Event-time windowed KPI aggregations preserving `source` (`REAL` vs `SIMULATED`) and `tenant_id` isolation (`event_count`, `success_count`, `failure_count`, `denied_count`, `success_rate_pct`, `error_rate_pct`, `avg_duration_ms`, `throughput_events_per_sec`, `active_users` via `approx_count_distinct`):
    - **Tumbling window (`tumbling_10m`):** `10 minutes` → `s3a://minicrm-datalake/gold/kpi_tumbling_10m` (`checkpoints/gold/kpi_tumbling_10m`).
    - **Sliding window (`sliding_10m_5m`):** `10 minutes` slide `5 minutes` → `s3a://minicrm-datalake/gold/kpi_sliding_10m_5m` (`checkpoints/gold/kpi_sliding_10m_5m`).
    - **Session window (`session_5m`):** `5 minutes` inactivity gap → `s3a://minicrm-datalake/gold/kpi_session_5m` (`checkpoints/gold/kpi_session_5m`).
  - Independent streaming writers with `outputMode("update")` + idempotent ACID Delta `MERGE` (`foreachBatch`), dedicated S3A checkpoints, schema enforcement, `DESCRIBE HISTORY`, and `versionAsOf` inspection helpers.
- Implementing `bigdata/streaming/recovery_experiment.py` for the 2-minute streaming recovery experiment:
  - Runs Bronze (`pipeline.py`), Silver (`bronze_to_silver.py`), and Gold (`gold_aggregations.py`) while CRM-13's synthetic producer streams continuously (`saas_events`).
  - Stops all streaming queries for `--outage-seconds 120` while keeping the producer active, then restarts from the exact same checkpoints and verifies Kafka offset recovery, duplicate prevention, Gold Delta consistency, throughput, and catch-up latency.
- Adding `bigdata/streaming/tests/test_gold_delta.py` covering window KPI accuracy, provenance/tenant isolation, Delta ACID `MERGE`, schema enforcement, `DESCRIBE HISTORY` + time travel, and cross-restart checkpoint recovery.
- Building and executing `infra/notebooks/crm18_gold_delta_recovery.ipynb` inside `minicrm-jupyterlab` and updating [development.md](../../foundation/development.md), [board.md](../board.md), and CRM-18 records.
- Excluded: GraphFrames, GraphX, analytics exporters, dashboard integration, and CRM business features.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `.gitignore`, `bigdata/streaming/{requirements.txt,.env.example,schema.py}` | Whitelist CRM-18 notebook; add Delta dependencies, Gold/checkpoint config defaults, and `get_silver_read_schema()`. |
| `bigdata/streaming/gold_aggregations.py` | Delta-configured Spark session, tumbling/sliding/session KPI aggregations, ACID Delta `MERGE` streaming writers, history & schema checks. |
| `bigdata/streaming/recovery_experiment.py` | Automated 3-phase Kafka -> Bronze -> Silver -> Gold 2-minute outage & checkpoint recovery verification harness. |
| `bigdata/streaming/tests/test_gold_delta.py` | Unit and live Spark + MinIO Delta integration tests for window math, isolation, ACID/schema/time-travel, and recovery. |
| `infra/notebooks/crm18_gold_delta_recovery.ipynb` | Executed reproducible notebook demonstrating windowed Gold Delta tables, ACID `DESCRIBE HISTORY`, schema enforcement, and recovery experiment metrics. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-18/{plan,progress}.md`. |

## Change Inventory

```text
.
├── M  .gitignore
├── bigdata/
│   └── streaming/
│       ├── A  gold_aggregations.py, recovery_experiment.py
│       ├── M  .env.example, requirements.txt, schema.py
│       ├── U  __init__.py, bronze_to_silver.py, pipeline.py
│       └── tests/
│           ├── A  test_gold_delta.py
│           └── U  __init__.py, test_bronze_to_silver.py, test_streaming.py
├── docs/
│   ├── foundation/
│   │   ├── M  development.md
│   │   └── U  architecture.md, production.md
│   └── implementations/
│       ├── M  board.md
│       └── A  CRM-18/
│           └── A  plan.md, progress.md
└── infra/
    └── notebooks/
        └── A  crm18_gold_delta_recovery.ipynb
```

## Execution and Acceptance

1. Create `CRM-18/gold-delta-streaming` from `origin/main` (`73bfcba`), register `CRM-18` `In Progress` in `board.md`, and push `CRM-18/{plan,progress}.md`.
2. Update `.gitignore`, `requirements.txt`, `.env.example`, and `schema.py`, then implement `gold_aggregations.py` and `recovery_experiment.py`.
3. Add `tests/test_gold_delta.py` and run host `pytest` + live Spark & MinIO Delta tests inside `minicrm-spark-master`.
4. Submit `gold_aggregations.py` via `spark-submit --master spark://spark-master:7077 --available-now` against live MinIO Silver and run the live 2-minute producer-active outage & checkpoint recovery experiment (`recovery_experiment.py --outage-seconds 120`).
5. Build and execute `infra/notebooks/crm18_gold_delta_recovery.ipynb` inside `minicrm-jupyterlab` via `jupyter nbconvert --execute`.
6. Update `docs/foundation/development.md`, close `CRM-18/progress.md` (`PASS`) and `board.md` (`Done`), run `git diff --check origin/main...HEAD`, push cleanly, and stop for Owner review.
