# CRM-21 — Progress

**Status:** PASS
**Branch:** `CRM-21/analytics-exporter`
**Migration Commit:** `b8ffa31` / **Exporter & Tests Commit:** `62f3cc2`

## Approval

The Project Owner approved the CRM-21 Analytics Exporter & PostgreSQL Snapshot Integration plan ("Yes, implement this plan") on 2026-12-28.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Branched `CRM-21/analytics-exporter` from `main` (`3d36b8d`), created `CRM-21/plan.md` and `CRM-21/progress.md`, and registered `CRM-21` (`To Do` -> `In Progress`) on [board.md](../board.md) (`d7f64ef`). |
| Add `000007_analytics_snapshots` migration | Added `backend/migrations/000007_analytics_snapshots.{up,down}.sql` creating `analytics_snapshots`, constraints, indexes, and least-privilege role `minicrm_analytics_exporter`, and updated `.gitignore` (`b8ffa31`). |
| Implement standalone Python analytics exporter | Added `bigdata/export/` (`__init__.py`, `.env.example`, `requirements.txt`, `requirements-dev.txt`, `contract.py`, `readers.py`, `db.py`, `exporter.py`) with standardized snapshot contract, Gold Delta + GraphFrames/GraphX Parquet readers, real-workspace collision guard, incremental watermarks, freshness-monotonic PostgreSQL upserts, and exponential backoff retries (`62f3cc2`). |
| Add exporter tests & run live export | Added `bigdata/export/tests/test_exporter.py` and verified all unit and live PostgreSQL + MinIO integration tests plus CLI `--once` runs (`62f3cc2`). |
| Update docs and finalize closure | Updated [development.md](../../foundation/development.md), marked `CRM-21` `Done` on [board.md](../board.md), verified `git diff --check`, pushed closure, and opened PR for Owner review. |

## Verification

- **Backend migration & DB integration suite (`go test -race` + `cmd/migrate`):**
  `DATABASE_URL="postgres://minicrm:minicrm@127.0.0.1:5433/minicrm?sslmode=disable" go test -v -race ./tests -run TestDatabaseMigrationsConstraintsAndTransactions` -> `PASS (0.13s)`; `go run ./cmd/migrate status` -> `applied migrations: [000001_initial_schema 000002_auth_schema 000003_audit_outbox 000004_companies 000005_contacts 000006_deals 000007_analytics_snapshots]`; `go vet ./...` -> exit `0`.
- **Exporter unit tests (`pytest`):**
  `bigdata/export/.venv/bin/pytest -v bigdata/export/tests/` -> `3 passed, 2 skipped in 8.22s`.
- **Live PostgreSQL + MinIO integration suite (`pytest`):**
  `ANALYTICS_TEST_ADMIN_URL=... ANALYTICS_DB_URL=... RUN_LIVE_MINIO_EXPORT_TEST=1 bigdata/export/.venv/bin/pytest -v bigdata/export/tests/` -> `5 passed in 6.63s` (verified Gold/GraphFrames/GraphX readers, idempotency, freshness monotonicity, `REAL`/`SIMULATED` & real-workspace collision rejection, least-privilege `minicrm_analytics_exporter` enforcement, retry recovery, and live MinIO -> PostgreSQL export).
- **Live CLI `--once` export & PostgreSQL inspection (`minicrm_analytics_exporter`):**
  Executed `python -m bigdata.export.exporter --once` twice against MinIO (`crm19_v1`) and PostgreSQL (`analytics_snapshots`), verifying `16` persisted snapshots (`REAL`: `graphframes.anomalies: 1`, `graphframes.summary: 2`, `graphx.anomalies: 1`, `graphx.summary: 2`; `SIMULATED`: `graphframes.summary: 5`, `graphx.summary: 5`) and `skipped_by_watermark: 16` on incremental replay.
- **Git hygiene:** `git diff --check origin/main...HEAD` -> clean.
