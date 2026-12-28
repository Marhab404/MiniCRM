# CRM-23 — End-to-End Integration, Academic Validation & Project Finalization Plan

## Objective

Complete final integration, full-stack & Big Data verification, reproducible evidence collection, and academic finalization for MiniCRM on branch `CRM-23/end-to-end-validation-finalization` (incorporating `origin/CRM-18/gold-delta-streaming`).

## Scope & Architecture

- Preserve **Core + Plug-and-Play Modules + Lightweight CQRS** across Go (`backend/`) and Next.js (`frontend/`).
- Do not introduce new business features or speculative refactoring.
- All experimental measurements and evidence must come from real executions; record actual limitations honestly.

## Execution Plan

1. **Branch, CRM-18 Integration & Infrastructure Upgrade:** Merge `origin/CRM-18/gold-delta-streaming` cleanly into `CRM-23/end-to-end-validation-finalization`; add a second Spark Worker (`spark-worker-2`, UI `:8083`) in `compose.yaml` and `.env.example`; verify clean Docker Compose stack startup (`postgres`, `kafka`, `spark-master`, `spark-worker`, `spark-worker-2`, `minio`, `minio-init`, `jupyterlab`).
2. **Full Automated Verification:** Execute all unit, integration, build, lint, and E2E suites across `backend/`, `frontend/`, `bigdata/producer/`, `bigdata/batch/`, `bigdata/streaming/` (including `test_gold_delta.py`), `bigdata/graphs/graphframes/`, `bigdata/graphs/graphx/`, and `bigdata/export/`.
3. **End-to-End Pipeline & 6-Part Validation:** Run live transactional CRM events (`REAL`) through Outbox -> Kafka `saas_events`, synthetic streaming (`SIMULATED`), Spark Core/RDD, Spark SQL/DataFrames (`explain(True)`), Structured Streaming, Bronze/Silver/Gold Delta Lake + recovery + `DESCRIBE HISTORY`, GraphFrames + GraphX + parity checks, Analytics Exporter, and Next.js `/analytics` dashboards.
4. **Evidence & Benchmark Collection:** Capture screenshots (Spark Master UI with 2 workers, Spark Stages/DAG, MinIO buckets/storage, `/analytics` REAL vs SIMULATED dashboards & graph explorer) and structured JSON/text outputs under `docs/implementations/CRM-23/evidence/`.
5. **Final Deliverables:** Update `README.md`, create `docs/implementations/CRM-23/demo_guide.md` (10-minute reproducible demonstration), build & page-count-verify the <=10-page academic report (`docs/academic/minicrm_academic_report.pdf`), and close out `docs/foundation/development.md`, `CRM-23/progress.md`, and `docs/implementations/board.md`.

## Planned Repository Changes

```text
.
├── M  .gitignore, .env.example, README.md, compose.yaml
└── docs/
    ├── academic/
    │   ├── A  generate_report.mjs, minicrm_academic_report.html, minicrm_academic_report.pdf
    ├── foundation/
    │   └── M  development.md
    └── implementations/
        ├── M  board.md
        └── CRM-23/
            ├── A  demo_guide.md, plan.md, progress.md
            └── evidence/
                └── A  benchmarks.json, screenshots & captured CLI/Spark/Delta/Kafka logs
```

## Acceptance Criteria

- Spark Master UI shows two `ALIVE` workers; Docker Compose stack runs cleanly from scratch.
- All automated test suites pass after final code/config changes.
- End-to-end validation verifies tenant isolation, RBAC enforcement, event deduplication, and `REAL` vs `SIMULATED` separation.
- All 9 mandatory academic evidence categories exist from real runs.
- `README.md`, `demo_guide.md`, and `docs/academic/minicrm_academic_report.pdf` (`<= 10` pages) accurately reflect measured outputs and gaps.
