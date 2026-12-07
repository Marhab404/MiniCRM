# CRM-17 — Progress

**Status:** PASS
**Branch:** `CRM-17/bronze-silver-datalake`
**Implementation Commit:** `bb39eba` (`bb39ebad8a99fb0f9f4a55f70e1727918059aead`)

## Approval

The Project Owner approved the CRM-17 Bronze & Silver Data Lake Processing plan ("Yes, implement this plan") on 2026-12-07.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Branched `CRM-17/bronze-silver-datalake` from `origin/main` (`4bf6766`), added `CRM-17/plan.md` & `CRM-17/progress.md`, and marked `CRM-17` `In Progress` on [board.md](../board.md) (`d801936`). |
| Implement Bronze-to-Silver streaming pipeline & schema | Extended `bigdata/streaming/schema.py` (`UUID_REGEX`, `VALID_STATUSES`, `VALID_SOURCES`, `get_bronze_read_schema`), `.env.example`, and `.gitignore`; implemented `bigdata/streaming/bronze_to_silver.py` (incremental Bronze JSON `readStream`, field cleaning/normalization, deterministic `rejection_reason` classification, Quarantine Parquet sink, `(source, event_id)` 10-min watermark stateful deduplication, Silver Parquet partitioned by `(source, tenant_id, event_date)`, independent S3A checkpoints, and `summarize_silver_and_quarantine_metrics`). |
| Add schema, quarantine, dedup, and recovery tests | Added `bigdata/streaming/tests/test_bronze_to_silver.py` covering CRM-16 Bronze schema alignment, all `rejection_reason` paths, `REAL`/`SIMULATED` isolation on shared `event_id`, Hive-style MinIO partition existence, late-event watermark drops, and cross-restart incremental checkpoint recovery (`bb39eba`). |
| Execute distributed `spark-submit` on cluster | Submitted `bronze_to_silver.py --available-now` against live MinIO `s3a://minicrm-datalake/bronze/saas_events`, writing partitioned Silver Parquet (`source=REAL` and `source=SIMULATED`) cleanly. |
| Build and execute reproducible notebook | Created and executed `infra/notebooks/crm17_bronze_silver_datalake.ipynb` in `minicrm-jupyterlab` (`5260d41`). |
| Update docs and close CRM-17 | Updated [development.md](../../foundation/development.md) and marked `CRM-17` `Done` in [board.md](../board.md). |

## Verification

- **Host schema checks (`pytest`):**
  `bigdata/producer/.venv/bin/pytest -v bigdata/streaming/tests/` -> `2 passed, 4 skipped in 0.01s` (`BronzeSchemaUnitTests` & `SchemaUnitTests` passed; PySpark integration tests skipped on host without JVM).
- **Live Spark + MinIO Bronze-to-Silver suite (`minicrm-spark-master`):**
  `docker exec -e RUN_LIVE_STREAM_TEST=1 -e KAFKA_BOOTSTRAP_SERVERS=kafka:9092 minicrm-spark-master /bin/bash -c "PYTHONPATH=/opt/minicrm:/opt/spark/python:/opt/spark/python/lib/py4j-0.10.9.7-src.zip python3 -m unittest -v bigdata.streaming.tests.test_bronze_to_silver"` -> `Ran 3 tests in 13.426s` -> `OK` (verified Batch 1: `8` Bronze rows -> `5` valid before dedup, `4` unique Silver rows, `1` duplicate dropped, `3` quarantined; Batch 2 restart from same checkpoints: `4` new rows only -> `3` valid before dedup, `1` new Silver row, `1` cross-batch duplicate dropped, `1` late event dropped past 10m watermark, `1` newly quarantined).
- **Distributed cluster `spark-submit` (`minicrm-spark-master` -> `spark://spark-master:7077`):**
  Executed `bronze_to_silver.py --available-now` against live MinIO `s3a://minicrm-datalake/bronze/saas_events` -> exit `0`, `total_evaluated_rows: 94`, `valid_rows_before_dedup: 94`, `silver_unique_rows: 78`, `duplicates_dropped: 16`, `late_events_dropped: 0`, `quarantined_rows: 0`, `rejection_rate_pct: 0.0`, writing Silver Parquet partitions under `/data/minicrm-datalake/silver/saas_events/` (`source=REAL` and `source=SIMULATED`).
- **Jupyter notebook execution (`minicrm-jupyterlab`):**
  `docker exec minicrm-jupyterlab jupyter nbconvert --to notebook --execute --inplace /home/jovyan/work/crm17_bronze_silver_datalake.ipynb` -> exit `0` (`Writing 15851 bytes to /home/jovyan/work/crm17_bronze_silver_datalake.ipynb`).
