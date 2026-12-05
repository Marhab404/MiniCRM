# CRM-16 — Progress

**Status:** PASS  
**Implementation Commit:** `ec538f1` (`ec538f16271eb80335ffc2bc41796607078301f6`)

## Approval

The Project Owner approved the CRM-16 Kafka and Spark Structured Streaming plan ("Yes, implement this plan") on 2026-12-05, authorizing branch execution on `CRM-16/structured-streaming`, live cluster verification, and pull request preparation.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Created `CRM-16/structured-streaming` from `main` (`fd6b5a8`), added `docs/implementations/CRM-16/plan.md` & initial `progress.md`, and marked `CRM-16` `In Progress` on [board.md](../board.md) (`e750674`). |
| Implement Structured Streaming module (`bigdata/streaming/`) | Added `schema.py` (`get_activity_event_schema`, `SOURCE_HEADER_EXPR`), `pipeline.py` (`read_kafka_stream`, `transform_kafka_stream`, `start_streaming_queries`, `summarize_query_progress`, CLI `--available-now` / `processingTime` / `--timeout`), `.env.example`, and `requirements.txt`. |
| Add schema, Bronze, and recovery tests | Added `bigdata/streaming/tests/test_streaming.py` covering the 11-field CRM-8 schema, `REAL`/`SIMULATED`/`UNKNOWN` header provenance, malformed JSON preservation (`raw_value`, `is_valid_payload=False`), 10-minute watermark, MinIO S3A partitioned Bronze JSON writes, and stateful checkpoint recovery. |
| Build and execute reproducible notebook | Created and executed `infra/notebooks/crm16_kafka_structured_streaming.ipynb` in `minicrm-jupyterlab` demonstrating `REAL` and `SIMULATED` event consumption from Kafka. |
| Update docs and close CRM-16 | Documented CRM-16 setup and verification commands in [`development.md`](../../foundation/development.md) and marked `CRM-16` `Done` in [board.md](../board.md). |

## Verification

- **Schema unit tests (host venv):**
  `bigdata/producer/.venv/bin/pytest -v bigdata/streaming/tests/` -> `1 passed, 2 skipped in 0.01s` (`SchemaUnitTests.test_activity_event_schema_fields_match_crm8` passed; PySpark tests skipped on macOS host without JVM).
- **Live Spark + Kafka + MinIO integration suite (`minicrm-spark-master`):**
  `docker exec -e RUN_LIVE_STREAM_TEST=1 -e KAFKA_BOOTSTRAP_SERVERS=kafka:9092 minicrm-spark-master /bin/bash -c "PYTHONPATH=/opt/minicrm:/opt/spark/python:/opt/spark/python/lib/py4j-0.10.9.7-src.zip python3 -m unittest -v bigdata.streaming.tests.test_streaming"` -> `Ran 3 tests in 14.497s` -> `OK`. Verified `REAL`/`SIMULATED`/`UNKNOWN` header mapping, malformed JSON `raw_value` retention, 10-minute watermark, partitioned Bronze JSON writes to MinIO S3A, and checkpoint recovery (`Batch 1` appended only newly arrived offsets after restart).
- **Distributed cluster `spark-submit` (`minicrm-spark-master` -> `spark://spark-master:7077`):**
  Executed `pipeline.py --available-now --brokers kafka:9092 --topic saas_events` (`--packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4`, `--conf spark.jars.ivy=/tmp/.ivy2`) -> exit `0`, `total_input_rows: 94` (`bronze` `avg_processed_rows_per_sec: 14.56`, `batch_durations_ms: [6453]`; `console` `avg_processed_rows_per_sec: 22.15`, `batch_durations_ms: [4242]`; `latest_end_offsets: {"saas_events": {"2": 33, "1": 20, "0": 41}}`), writing Raw Bronze JSON partitions under `s3a://minicrm-datalake/bronze/saas_events/event_source=REAL/ingest_date=2026-12-05/` and `event_source=SIMULATED/ingest_date=2026-12-05/` with `_spark_metadata/0`.
- **Jupyter notebook execution (`minicrm-jupyterlab`):**
  `docker exec minicrm-jupyterlab jupyter nbconvert --to notebook --execute --inplace /home/jovyan/work/crm16_kafka_structured_streaming.ipynb` -> exit `0` (`Writing 11582 bytes to /home/jovyan/work/crm16_kafka_structured_streaming.ipynb`).
