# CRM-15 — Progress

## Approval

The Project Owner approved the CRM-15 Spark DataFrames & SQL analytics plan ("Yes, implement this plan") on 2026-12-05, authorizing branch execution on `CRM-15/spark-sql-analytics`, Spark cluster verification, and pull request preparation.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Created `CRM-15/spark-sql-analytics` from `main` (`003e4f3`) and registered `CRM-15` on [board.md](../board.md) as `In Progress`. |
| Schema, DataFrames/SQL pipeline & tests | Implemented [schemas.py](../../../bigdata/batch/schemas.py) (`EVENT_SCHEMA` with `_corrupt_record`, `TENANT_SCHEMA`, `classify_duration_ms`), [sql_analytics.py](../../../bigdata/batch/sql_analytics.py) (DataFrame & Spark SQL aggregations across tenant/sector/plan, broadcast join, Python `@udf` vs. native `when/otherwise` benchmark, `explain(True)` plans, partitioned Parquet export, CRM-14 RDD comparison), updated [.gitignore](../../../.gitignore) & [.env.example](../../../bigdata/batch/.env.example), and added [test_sql_analytics.py](../../../bigdata/batch/tests/test_sql_analytics.py). |
| Reproducible Jupyter notebook | Built and executed [crm15_spark_sql_analytics.ipynb](../../../infra/notebooks/crm15_spark_sql_analytics.ipynb) inside `minicrm-jupyterlab` showing DataFrame/SQL parity, Catalyst `BroadcastHashJoin`, Tungsten `*(N)` codegen vs. `BatchEvalPython`, and Parquet round-trip verification. |
| Update foundation documentation | Updated [development.md](../../foundation/development.md) with Spark DataFrames/SQL commands and Parquet workflow. |

## Verification

| Check | Evidence |
| --- | --- |
| Spark unit & parity tests | `test_batch` + `test_sql_analytics` inside `minicrm-spark-master` (`Spark 3.5.5`) passed 5/5 tests, verifying latency boundaries (`199`/`200`/`500`/`501` ms), corrupt-record exclusion, `event_id` deduplication, DataFrame vs. Spark SQL equality, `BroadcastHashJoin`, `CASE WHEN` vs. `BatchEvalPython`, partitioned Parquet round-trips, and CRM-14 RDD count parity (`pytest` on host passed 3 parser/unit tests with 2 Spark tests skipped cleanly where no JVM is installed). |
| Distributed 50,000-event cluster run | `spark-submit --master spark://spark-master:7077 /opt/minicrm/bigdata/batch/sql_analytics.py` processed `50,000` lines (`0` invalid, `972` duplicates removed, `49,028` unique events, `31,280` `SUCCESS` ops, `total_success_duration_ms=829319`, `avg=26.51` ms), confirmed 100% `df_sql_parity` and `rdd_comparison` match, recorded `native_sec=0.4889` vs. `python_udf_sec=0.7578`, and wrote partitioned Parquet under `bigdata/datasets/parquet/events` (`sector=*`, 8 partitions) and `bigdata/datasets/parquet/tenant_metrics` (`plan=*`, 4 partitions). |
| Notebook execution & Git hygiene | `jupyter nbconvert --to notebook --execute --inplace /home/jovyan/work/crm15_spark_sql_analytics.ipynb` succeeded (`exit 0`, all 3 code cells executed); `git diff --check origin/main...HEAD` passed cleanly with generated Parquet outputs ignored. |

## Closure

- **Result:** `PASS`
- **Branch:** `CRM-15/spark-sql-analytics`
- **Latest Verified Application Commit:** `6a3b506` (`feat(bigdata): add Spark DataFrames and SQL analytics, Parquet export, and notebook`)
- **Status:** Closed on [board.md](../board.md) as `Done` and pushed to `origin/CRM-15/spark-sql-analytics`. Ready for Project Owner pull request review and acceptance.
