# CRM-16 — Kafka & Spark Structured Streaming

## Scope and Dependencies

Implement real-time event consumption and Bronze ingestion using Apache Kafka and Apache Spark Structured Streaming (`bigdata/streaming/`) on branch `CRM-16/structured-streaming` (branched from `main` `fd6b5a8`), keeping it independent of the Next.js frontend and Go backend while reusing `minicrm-kafka` (`saas_events`), `minicrm-spark-master`/`minicrm-spark-worker` (`Spark 3.5.5`), and `minicrm-minio` (`minicrm-datalake`). Execution requires Project Owner approval, live Kafka + Spark + MinIO infrastructure, and Python `3.8+`.

CRM-16 is strictly scoped to:
- Resolving version-matched Kafka (`spark-sql-kafka-0-10`) and S3A (`hadoop-aws`) connectors dynamically via `spark.jars.packages` with writable Ivy cache (`/tmp/.ivy2`), supporting both Spark `3.5.5` (Scala `2.12`, Hadoop `3.3.4`) and JupyterLab `4.3.0` (Scala `2.13`, Hadoop `3.5.0`).
- Updating `.gitignore` (`!infra/notebooks/crm16_kafka_structured_streaming.ipynb`, ignoring `bigdata/streaming/.venv/`).
- Implementing `bigdata/streaming/` (Python `3.8+` compatible):
  - `schema.py`: explicit `ACTIVITY_EVENT_SCHEMA` (`StructType` matching the 11-field CRM-8 contract) and native SQL Kafka header extraction helper.
  - `pipeline.py`:
    - `transform_kafka_stream(raw_df, watermark_delay="10 minutes")`: preserves `kafka_topic`, `kafka_partition`, `kafka_offset`, `kafka_timestamp`, `kafka_key`, extracts `event_source` (`REAL` / `SIMULATED` / `UNKNOWN`) from Kafka binary headers, parses JSON payload using `ACTIVITY_EVENT_SCHEMA`, retains `raw_value` + `_is_valid_json` flag cleanly, derives `event_timestamp` + `ingest_date`, and applies `.withWatermark("event_timestamp", "10 minutes")`.
    - Independent streaming sinks with dedicated checkpoint locations:
      1. Persistent Raw Bronze JSON sink writing `append`-mode JSON to `s3a://minicrm-datalake/bronze/saas_events` (partitioned by `event_source`, `ingest_date`) with checkpoint `s3a://minicrm-datalake/checkpoints/bronze/saas_events`.
      2. Console sink streaming compact event rows with dedicated checkpoint `/tmp/minicrm-checkpoints/console`.
    - Configurable triggers (`processingTime="5 seconds"` or `availableNow=True`), live throughput/latency/offset monitoring (`StreamingQuery.recentProgress`), CLI entrypoint (`spark-submit`), and `SIGINT`/`SIGTERM` graceful query shutdown.
  - `tests/test_streaming.py`: unit & live Kafka/MinIO integration tests covering schema parsing, header provenance (`REAL` vs. `SIMULATED`), 10-minute watermark registration, MinIO Bronze JSON writes, monitoring telemetry, and stateful checkpoint recovery without duplicate offset reprocessing.
- Building and executing `infra/notebooks/crm16_kafka_structured_streaming.ipynb` inside `minicrm-jupyterlab`, updating [development.md](../../foundation/development.md) and CRM-16 tracking records.
- Excluded: Silver deduplication/transformations, Gold aggregations, Delta Lake tables, graph analytics, BI dashboards, and Go/Next.js modifications.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `.gitignore`, `bigdata/streaming/{__init__.py,requirements.txt,.env.example}` | Whitelist executed CRM-16 notebook and configure Kafka/MinIO/checkpoint streaming defaults. |
| `bigdata/streaming/{schema.py,pipeline.py}` | Explicit event schema, header/metadata provenance, 10-minute watermark, Console + MinIO Bronze JSON sinks, progress monitor, and CLI. |
| `bigdata/streaming/tests/test_streaming.py` | Unit & live Kafka -> Spark Structured Streaming -> MinIO Bronze + checkpoint recovery tests. |
| `infra/notebooks/crm16_kafka_structured_streaming.ipynb` | Executed reproducible notebook showing `readStream`, sinks, `lastProgress` metrics, Bronze JSON round-trip, and micro-batch/output-mode explanation. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-16/{plan,progress}.md`. |

## Change Inventory

```text
.
├── .gitignore
├── bigdata/
│   └── streaming/
│       ├── A  .env.example, __init__.py, pipeline.py, requirements.txt, schema.py
│       └── tests/
│           ├── A  __init__.py
│           └── A  test_streaming.py
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-16/
│           └── A  plan.md, progress.md
└── infra/
    └── notebooks/
        └── A  crm16_kafka_structured_streaming.ipynb
```

## Execution and Acceptance

1. Create `CRM-16/structured-streaming` from `main`, register `CRM-16` as `In Progress` on `board.md`, and push tracking docs.
2. Update `.gitignore` and create `bigdata/streaming/` config, schema, pipeline, and tests.
3. Execute `test_streaming.py` inside `minicrm-spark-master` (`Spark 3.5.5` with Kafka + S3A connectors) against live `kafka:9092` and `minio:9000`, verifying `REAL`/`SIMULATED` provenance, Bronze JSON persistence, and checkpoint recovery.
4. Submit `pipeline.py` via `spark-submit --master spark://spark-master:7077 --available-now` against live `saas_events` and verify Bronze JSON files in `minicrm-datalake` via `mc`.
5. Build and execute `infra/notebooks/crm16_kafka_structured_streaming.ipynb` inside `minicrm-jupyterlab` via `jupyter nbconvert --execute`.
6. Update `docs/foundation/development.md`, close `CRM-16/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check origin/main...HEAD`, push cleanly, and stop for Owner review.
