# CRM-18 — Progress

**Status:** PASS
**Branch:** `CRM-18/gold-delta-streaming`
**Implementation Commit:** `041415c` (`041415cb4c8f1de4886d0a81bb7cd3ec64e369de`)

## Approval

The Project Owner approved the CRM-18 Gold Aggregations, Delta Lake & Streaming Recovery plan ("Yes, implement this plan") on 2026-12-07.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Branched `CRM-18/gold-delta-streaming` from `origin/main` (`73bfcba`), added `CRM-18/plan.md` & initial `CRM-18/progress.md`, and marked `CRM-18` `In Progress` on [board.md](../board.md) (`d107f18`). |
| Extend schemas, config, and Gold Delta pipeline | Updated `.gitignore`, `bigdata/streaming/requirements.txt`, `.env.example`, and `schema.py` (`get_silver_read_schema()`); implemented `bigdata/streaming/gold_aggregations.py` (`create_gold_spark_session` with Delta `3.3.3` & `S3SingleDriverLogStore`, `read_silver_stream`, `build_windowed_kpi_dataframe` for 10m tumbling / 10m-5m sliding / 5m session windows with `approx_count_distinct(user_id, rsd=0.01)`, serialized ACID `MERGE` / session snapshot writes, `describe_delta_history`, and `summarize_gold_metrics`). |
| Implement 2-minute outage & checkpoint recovery harness | Added `bigdata/streaming/recovery_experiment.py` automating Phase 1 baseline, Phase 2 configurable producer-active outage (`120s`), Phase 3 checkpoint recovery across Kafka -> Bronze -> Silver -> Gold, offset continuity checks, and layer KPI consistency checks. |
| Add unit and live Delta + recovery tests | Added `bigdata/streaming/tests/test_gold_delta.py` covering KPI window math, `REAL`/`SIMULATED` & `tenant_id` isolation, Delta `DESCRIBE HISTORY`, `VERSION AS OF 0` time travel, schema enforcement errors, and end-to-end Kafka-to-Gold checkpoint recovery (`041415c`). |
| Execute distributed `spark-submit` & 2-minute live outage experiment | Submitted `gold_aggregations.py --available-now` against MinIO Silver (`kpi_tumbling_10m`: 55 windows, `kpi_sliding_10m_5m`: 110, `kpi_session_5m`: 55) and ran `recovery_experiment.py --outage-seconds 120 --warmup-seconds 10` with active synthetic producer (`20` events/s, `5%` dup, `5%` late). |
| Build and execute reproducible notebook | Created and executed `infra/notebooks/crm18_gold_delta_recovery.ipynb` in `minicrm-jupyterlab` (`1409354`). |
| Update docs and close CRM-18 | Updated [development.md](../../foundation/development.md) and marked `CRM-18` `Done` in [board.md](../board.md). |

## Verification

- **Host schema checks (`pytest`):**
  `bigdata/producer/.venv/bin/pytest -v bigdata/streaming/tests/` -> `3 passed, 6 skipped in 0.01s` (`GoldSchemaAndPackageUnitTests`, `BronzeSchemaUnitTests`, and `SchemaUnitTests` passed; PySpark tests skipped on host without JVM).
- **Live Spark + MinIO Delta Lake integration suite (`minicrm-spark-master`):**
  `docker exec -e RUN_LIVE_STREAM_TEST=1 -e KAFKA_BOOTSTRAP_SERVERS=kafka:9092 minicrm-spark-master /bin/bash -c "PYTHONPATH=/opt/minicrm:/opt/spark/python:/opt/spark/python/lib/py4j-0.10.9.7-src.zip python3 -m unittest -v bigdata.streaming.tests.test_gold_delta"` -> `Ran 3 tests in 64.739s` -> `OK`.
- **Distributed cluster `spark-submit` (`minicrm-spark-master` -> `spark://spark-master:7077`):**
  Executed `gold_aggregations.py --available-now` against live MinIO `s3a://minicrm-datalake/silver/saas_events` -> exit `0`, creating `gold/kpi_tumbling_10m` (`55` window rows), `gold/kpi_sliding_10m_5m` (`110` window rows), and `gold/kpi_session_5m` (`55` window rows) at Delta `version 0`.
- **Live 2-minute producer-active outage & checkpoint recovery experiment (`spark://spark-master:7077`):**
  `recovery_experiment.py --experiment-base s3a://minicrm-datalake/experiments/crm18_recovery --outage-seconds 120 --warmup-seconds 10` alongside `bigdata/producer/main.py stream` (`20` events/s, `5%` duplicate, `5%` late) -> exit `0` (`Duration: 6m53s`):
  - **Kafka offset continuity:** Phase 1 consumed `269`/`269` expected offsets (`phase1_committed_offsets`: `{"0": 2613, "1": 3018, "2": 2517}`). After `120.1s` outage while producer stayed active, Phase 3 recovered from checkpoints consuming `3,743`/`3,743` queued catch-up offsets (`phase3_committed_offsets`: `{"0": 3815, "1": 4442, "2": 3634}`, `exact_offset_continuity: true`).
  - **Duplicate prevention:** Silver processed `264` unique rows in Phase 1 (`5` dupes dropped) and `3,423` unique rows in Phase 3 (`173` dupes dropped, `147` late events past watermark), yielding `3,687` Silver rows == `3,687` distinct `(source, event_id)` keys (`silver_duplicate_leak_count: 0`).
  - **Gold Delta recovery & watermark semantics:** `kpi_tumbling_10m` (`404` windows, `3,683` events sum, versions `0..10` `WRITE` + 10x `MERGE`, catching 4 late events past 10m watermark), `kpi_sliding_10m_5m` (`637` windows, `7,369` events sum, versions `0..10`), and `kpi_session_5m` (`226` windows, `3,686` events sum, versions `0..10`).
- **Jupyter notebook execution (`minicrm-jupyterlab`):**
  `docker exec minicrm-jupyterlab jupyter nbconvert --to notebook --execute --inplace /home/jovyan/work/crm18_gold_delta_recovery.ipynb` -> exit `0` (`Writing 18293 bytes to /home/jovyan/work/crm18_gold_delta_recovery.ipynb`).
