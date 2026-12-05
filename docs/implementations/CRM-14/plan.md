# CRM-14 — Spark RDD & Distributed Batch Processing

## Scope and Dependencies

Implement distributed batch analytics over the 50,000+ historical JSON Lines SaaS events generated in CRM-13 using strictly the Apache Spark RDD API (`bigdata/batch/`), executed on the existing Apache Spark `3.5.5` cluster (`minicrm-spark-master` + `minicrm-spark-worker`) and demonstrated in a reproducible Jupyter notebook (`infra/notebooks/crm14_spark_rdd_batch.ipynb`). Execution requires Project Owner approval, Docker Compose Spark + JupyterLab services, and Python `3.8+`.

CRM-14 is strictly scoped to:
- Mounting `./bigdata:/opt/minicrm/bigdata` in `compose.yaml` across `spark-master`, `spark-worker`, and `jupyterlab` (preserving existing container images, commands, and ports) so distributed Spark workers and JupyterLab share access to `bigdata/batch/` and `bigdata/datasets/`.
- Updating `.gitignore` to whitelist `!infra/notebooks/crm14_spark_rdd_batch.ipynb` and ignore temporary outputs/venvs.
- Implementing Python `3.8`-compatible PySpark RDD modules under `bigdata/batch/`:
  - `parser.py`: strict 11-field CRM-8 `ActivityEvent` JSON parser/validator (rejecting malformed lines, invalid status/timestamp, negative `duration_ms`, missing IDs) and synthetic tenant reference parser.
  - `rdd_job.py`: pure RDD API transformations & actions (`sc.textFile`, `map`, `filter`, `reduceByKey` for `event_id` deduplication and per-tenant aggregation, `leftOuterJoin` for sector/plan enrichment, `takeOrdered(5)` for Top-5 active tenants, `glom` partition distribution, `toDebugString` DAG lineage inspection, uncached vs cached runtime benchmark, and summary JSON report).
  - `tests/test_batch.py`: `unittest` + `pytest` suite covering parser validation, deduplication, tenant aggregation accuracy, Top-5 tie-breaking, and live PySpark RDD execution.
- Building and executing `infra/notebooks/crm14_spark_rdd_batch.ipynb` demonstrating RDD parsing, validation, deduplication, Top-5 tenants, partitioning/DAG stages, caching speedup, and a concise architectural comparison of Spark's execution model vs. traditional MapReduce.
- Updating [development.md](../../foundation/development.md) and CRM-14 tracking records.
- Excluded: DataFrames, Spark SQL, Structured Streaming, data lake writes (Parquet/Delta/MinIO), graph analytics, BI dashboards, and any coupling with Go or Next.js.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `compose.yaml`, `.gitignore` | Share `./bigdata:/opt/minicrm/bigdata` across Spark Master/Worker & JupyterLab and whitelist the executed CRM-14 notebook. |
| `bigdata/batch/{__init__,parser,rdd_job}.py`, `requirements.txt`, `.env.example` | Pure-RDD PySpark pipeline, validation, deduplication, Top-5 aggregation, lineage/partition diagnostics, and env config. |
| `bigdata/batch/tests/test_batch.py` | Unit and PySpark RDD tests runnable both standalone (`pytest`) and inside `minicrm-spark-master` (`unittest`). |
| `infra/notebooks/crm14_spark_rdd_batch.ipynb` | Executed reproducible Jupyter notebook with outputs and Spark vs. MapReduce explanation. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-14/{plan,progress}.md`. |

## Change Inventory

```text
.
├── .gitignore
├── compose.yaml
├── bigdata/
│   └── batch/
│       ├── A  .env.example, __init__.py, parser.py, rdd_job.py, requirements.txt
│       └── tests/
│           └── A  test_batch.py
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-14/
│           └── A  plan.md, progress.md
└── infra/
    └── notebooks/
        └── A  crm14_spark_rdd_batch.ipynb
```

## Execution and Acceptance

1. Create `CRM-14/spark-rdd-batch` from `main`, register `CRM-14` as `In Progress` on `board.md`, and push tracking docs.
2. Add `./bigdata:/opt/minicrm/bigdata` volume mounts in `compose.yaml` (recreate containers with `--no-deps` or `up -d`), update `.gitignore`.
3. Implement `bigdata/batch/` (`parser.py`, `rdd_job.py`, `tests/test_batch.py`, `.env.example`, `requirements.txt`).
4. Build and execute `infra/notebooks/crm14_spark_rdd_batch.ipynb` via `jupyter nbconvert --execute`.
5. Run parser tests + Spark RDD tests inside `minicrm-spark-master`, submit the full 50,000-event batch job via `spark-submit --master spark://spark-master:7077`, and cross-verify exact aggregation accuracy.
6. Update `docs/foundation/development.md`, close `CRM-14/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check origin/main...HEAD`, push cleanly, and stop for Owner review.
