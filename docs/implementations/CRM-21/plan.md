# CRM-21 — Analytics Exporter & PostgreSQL Snapshot Integration

## Scope and Dependencies

Implement the analytics serving foundation under `bigdata/export/` (Python) and `backend/migrations/000007_analytics_snapshots.{up,down}.sql` on branch `CRM-21/analytics-exporter` (branched from `main` `3d36b8d`), reusing CRM-18 Gold Delta tables (`s3a://minicrm-datalake/gold/*`), CRM-19 GraphFrames Parquet (`s3a://minicrm-datalake/graphs/graphframes/snapshots/<snapshot_id>/`), CRM-20 GraphX Parquet (`s3a://minicrm-datalake/graphs/graphx/snapshots/<snapshot_id>/`), and PostgreSQL (`minicrm-postgres`) while keeping complete independence from the Next.js frontend and Go backend runtime.

CRM-21 is strictly scoped to:
- Updating `.gitignore` (`bigdata/export/.venv/`).
- Adding `backend/migrations/000007_analytics_snapshots.{up,down}.sql`:
  - Creates `analytics_snapshots` with `id`, `tenant_id`, `source` (`REAL`/`SIMULATED`), `metric_key`, `window_start`, `window_end`, `metric_value` (`JSONB`), `generated_at`, and `exported_at`.
  - Enforces `CHECK (window_end >= window_start)`, `CHECK (source IN ('REAL', 'SIMULATED'))`, and `UNIQUE (tenant_id, source, metric_key, window_start, window_end)`, plus composite indexes on `(tenant_id, source, metric_key, generated_at DESC)` and `(source, generated_at DESC)`.
  - Provisions least-privilege role `minicrm_analytics_exporter` granted only `SELECT, INSERT, UPDATE` on `analytics_snapshots` and column-level `SELECT (id)` on `tenants` (no access to PII/business tables or write privileges on CRM tables).
- Implementing `bigdata/export/` (`__init__.py`, `.env.example`, `requirements.txt`, `requirements-dev.txt`, `contract.py`, `readers.py`, `db.py`, `exporter.py`):
  - **Standardized Snapshot Contract (`contract.py`):** typed `AnalyticsSnapshot` record validation (`UUID` tenant_id, `REAL`/`SIMULATED` source, `metric_key`, UTC `window_start <= window_end`, JSON-serializable `metric_value`, `generated_at`) and environment config loading.
  - **MinIO/Local Readers (`readers.py`):** pure-Python `pyarrow` / `deltalake` (with active `_delta_log` resolution fallback) readers extracting Gold windowed KPIs (`gold.kpi_tumbling_10m`, `gold.kpi_sliding_10m_5m`, `gold.kpi_session_5m`), GraphFrames summaries & anomalies (`graphframes.summary`, `graphframes.anomalies`), and GraphX summaries & anomalies (`graphx.summary`, `graphx.anomalies`).
  - **PostgreSQL Upsert & Isolation (`db.py`):** least-privilege `psycopg` connection handling, real-workspace `tenants.id` lookup rejecting `SIMULATED` rows matching real CRM workspaces, incremental `MAX(generated_at)` watermark lookup, freshness-guarded idempotent upsert (`WHERE EXCLUDED.generated_at > analytics_snapshots.generated_at`), and exponential backoff retry helper.
  - **Exporter CLI/Service (`exporter.py`):** `--once` or configurable `--interval-seconds` polling loop, incremental watermark skip, structured telemetry summary, and clean `SIGINT`/`SIGTERM` shutdown.
- Adding `bigdata/export/tests/test_exporter.py` verifying snapshot contract validation, Gold/GraphFrames/GraphX readers, idempotency, freshness monotonicity, `REAL`/`SIMULATED` & real-workspace isolation, least-privilege DB role enforcement, retry/recovery, and live MinIO -> PostgreSQL export.
- Updating [development.md](../../foundation/development.md), [board.md](../board.md), and CRM-21 records.
- Excluded: analytics HTTP endpoints, Go API modules/plugs, Next.js dashboards, and additional CRM business features.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/migrations/000007_analytics_snapshots.{up,down}.sql` | Versioned PostgreSQL schema, constraints, indexes, and least-privilege `minicrm_analytics_exporter` grants. |
| `bigdata/export/{contract.py,readers.py,db.py,exporter.py}` | Standardized snapshot contract, Delta/Parquet readers, freshness-guarded PostgreSQL upsert with synthetic-workspace isolation, and configurable retry/recovery exporter loop. |
| `bigdata/export/tests/test_exporter.py` | Unit and live PostgreSQL + MinIO integration tests covering accuracy, idempotency, freshness, isolation, least privilege, and recovery. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-21/{plan,progress}.md`. |

## Change Inventory

```text
.
├── M  .gitignore
├── backend/
│   └── migrations/
│       ├── A  000007_analytics_snapshots.down.sql, 000007_analytics_snapshots.up.sql
│       └── U  000001..000006, migrations.go
├── bigdata/
│   └── export/
│       ├── A  .env.example, __init__.py, contract.py, db.py, exporter.py, readers.py, requirements-dev.txt, requirements.txt
│       └── tests/
│           └── A  __init__.py, test_exporter.py
└── docs/
    ├── foundation/
    │   ├── M  development.md
    │   └── U  architecture.md, production.md
    └── implementations/
        ├── M  board.md
        └── A  CRM-21/
            └── A  plan.md, progress.md
```

## Execution and Acceptance

1. Branch `CRM-21/analytics-exporter` from `main` (`3d36b8d`), register `CRM-21` (`To Do` -> `In Progress`) on `board.md`, and push tracking docs.
2. Add `000007_analytics_snapshots.{up,down}.sql` and verify `cmd/migrate` + `TestDatabaseMigrationsConstraintsAndTransactions` against PostgreSQL.
3. Implement `bigdata/export/` (`contract.py`, `readers.py`, `db.py`, `exporter.py`) and set up `bigdata/export/.venv`.
4. Add `bigdata/export/tests/test_exporter.py`, run `pytest`, and verify live MinIO (Gold + GraphFrames + GraphX) export into PostgreSQL `analytics_snapshots` using `minicrm_analytics_exporter`.
5. Update `docs/foundation/development.md`, close `CRM-21/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check`, push cleanly, open PR for Owner review, and stop.
