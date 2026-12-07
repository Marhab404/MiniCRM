# CRM-17 — Bronze & Silver Data Lake Processing

## Scope and Dependencies

Implement the Bronze-to-Silver data processing pipeline under `bigdata/streaming/` on branch `CRM-17/bronze-silver-datalake` (branched from `main` `4bf6766`), reusing CRM-16's Bronze ingestion output (`s3a://minicrm-datalake/bronze/saas_events`), `minicrm-spark-master`/`minicrm-spark-worker` (`Spark 3.5.5`), `minicrm-minio`, and `minicrm-jupyterlab` while keeping full independence from Next.js and Go services.

CRM-17 is strictly scoped to:
- Updating `.gitignore` (`!infra/notebooks/crm17_bronze_silver_datalake.ipynb`).
- Extending `bigdata/streaming/schema.py` (`UUID_REGEX`, `VALID_STATUSES`, `VALID_SOURCES`, and `get_bronze_read_schema()`) and `bigdata/streaming/.env.example` while leaving CRM-16's `pipeline.py` and `test_streaming.py` untouched.
- Implementing `bigdata/streaming/bronze_to_silver.py`:
  - `read_bronze_stream()`: incremental JSON streaming over MinIO Bronze (`s3a://minicrm-datalake/bronze/saas_events`) with `basePath`, `*.json` path glob filter, and `maxFilesPerTrigger`.
  - `normalize_bronze_events()`: trims/normalizes case across UUIDs (`event_id`, `tenant_id`, `user_id`, `resource_id`), `source`, `status`, `role_id`, `error_code`, `resource_type`, and `action`; resolves `event_timestamp` via `try_to_timestamp(event_time)` and `event_date = to_date(event_timestamp)`; maps legitimately null un-tenanted `tenant_id` to `"global"` while rejecting malformed/empty non-null tenant strings.
  - `validate_and_classify_events()`: assigns deterministic `rejection_reason` (`corrupt_payload`, `invalid_source_provenance`, `invalid_event_id`, `invalid_tenant_id`, `invalid_user_id`, `invalid_status`, `missing_required_fields`, `invalid_duration_ms`, `invalid_event_time`) to route invalid records cleanly away from Silver.
  - Independent dual `writeStream` queries with separate checkpoints and triggers (`availableNow=True` or `processingTime`):
    1. **Silver Parquet Sink (`minicrm_silver_parquet`):** applies `.withWatermark("event_timestamp", "10 minutes").dropDuplicates(["source", "event_id"])` for provenance-isolated deduplication and writes Parquet partitioned by `("source", "tenant_id", "event_date")` to `s3a://minicrm-datalake/silver/saas_events` with checkpoint `s3a://minicrm-datalake/checkpoints/silver/saas_events`.
    2. **Quarantine Parquet Sink (`minicrm_quarantine_parquet`):** writes rejected/corrupt events with `rejection_reason`, `quarantined_at`, `raw_value`, and Kafka provenance metadata partitioned by `("source", "quarantine_date")` to `s3a://minicrm-datalake/quarantine/saas_events` with checkpoint `s3a://minicrm-datalake/checkpoints/quarantine/saas_events`.
  - Quality, duplicate-drop, watermark-drop, quarantine-count, and performance monitoring via `summarize_silver_and_quarantine_metrics()`, plus CLI (`spark-submit`) and clean `SIGINT`/`SIGTERM` shutdown.
- Adding `bigdata/streaming/tests/test_bronze_to_silver.py` verifying schema validation, normalization, quarantine classification, `(source, event_id)` deduplication & `REAL` vs. `SIMULATED` isolation, Silver Parquet partitioning, and MinIO checkpoint recovery across restarts.
- Building and executing `infra/notebooks/crm17_bronze_silver_datalake.ipynb` inside `minicrm-jupyterlab` and updating [development.md](../../foundation/development.md), [board.md](../board.md), and CRM-17 records.
- Excluded: Gold aggregations, Delta Lake processing, graph analytics, analytics exporters, and analytics dashboards.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `.gitignore`, `bigdata/streaming/{schema.py,.env.example}` | Whitelist CRM-17 notebook; define Bronze read schema, validation regex/constants, and Silver/Quarantine defaults. |
| `bigdata/streaming/bronze_to_silver.py` | Incremental Bronze-to-Silver streaming normalization, validation, Quarantine split, `(source, event_id)` 10-min watermark deduplication, Silver Parquet writer, and quality metrics. |
| `bigdata/streaming/tests/test_bronze_to_silver.py` | Unit and live Spark + MinIO tests covering validation, quarantine, deduplication, provenance isolation, partitioning, and checkpoint recovery. |
| `infra/notebooks/crm17_bronze_silver_datalake.ipynb` | Executed reproducible notebook showing Bronze-to-Silver streaming, Silver partitions, Quarantine records, and quality/throughput metrics. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-17/{plan,progress}.md`. |

## Change Inventory

```text
.
├── M  .gitignore
├── bigdata/
│   └── streaming/
│       ├── A  bronze_to_silver.py
│       ├── M  .env.example, schema.py
│       ├── U  __init__.py, pipeline.py, requirements.txt
│       └── tests/
│           ├── A  test_bronze_to_silver.py
│           └── U  __init__.py, test_streaming.py
├── docs/
│   ├── foundation/
│   │   ├── M  development.md
│   │   └── U  architecture.md, production.md
│   └── implementations/
│       ├── M  board.md
│       └── A  CRM-17/
│           └── A  plan.md, progress.md
└── infra/
    └── notebooks/
        └── A  crm17_bronze_silver_datalake.ipynb
```

## Execution and Acceptance

1. Create `CRM-17/bronze-silver-datalake` from `main` (`4bf6766`), register `CRM-17` as `In Progress` in `board.md`, and push tracking docs.
2. Extend `schema.py` & `.env.example`, whitelist CRM-17 notebook in `.gitignore`, and implement `bronze_to_silver.py`.
3. Add `tests/test_bronze_to_silver.py` and run host `pytest` plus live Spark + MinIO integration tests inside `minicrm-spark-master`.
4. Submit `bronze_to_silver.py` via `spark-submit --master spark://spark-master:7077 --available-now` against MinIO `s3a://minicrm-datalake/bronze/saas_events` and inspect Silver/Quarantine Parquet partitions.
5. Build and execute `infra/notebooks/crm17_bronze_silver_datalake.ipynb` inside `minicrm-jupyterlab` via `jupyter nbconvert --execute`.
6. Update `docs/foundation/development.md`, close `CRM-17/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check origin/main...HEAD`, push cleanly, and stop for Owner review.
