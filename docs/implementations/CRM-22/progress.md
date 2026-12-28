# CRM-22 — Progress

**Status:** Done
**Branch:** `CRM-22/analytics-api-dashboards`

## Approval

The Project Owner approved the CRM-22 Analytics API & Interactive Dashboards plan ("Yes, implement this plan") on 2026-12-28.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Branched `CRM-22/analytics-api-dashboards` from `main` (`b47232e`), created `CRM-22/plan.md` and `CRM-22/progress.md`, and registered `CRM-22` (`To Do` -> `In Progress`) on [board.md](../board.md). |
| Add `graph.topology` snapshot export in `bigdata/export/` | Extended `bigdata/export/readers.py` and `bigdata/export/tests/test_exporter.py` with `read_graph_topology_snapshots` so GraphFrames + GraphX vertex/edge topology renders interactively from PostgreSQL without live Spark/MinIO calls (`a243e70`). |
| Implement read-only Go analytics API & RBAC | Added `PermAnalyticsRead` (`ADMIN`/`MANAGER`) in `backend/internal/core/rbac.go`, isolated CQRS queries/types in `backend/internal/modules/analytics/`, HTTP plug & PostgreSQL repository in `backend/internal/plugs/analytics/`, route registration in `backend/internal/app/router.go`, and unit/handler/PostgreSQL integration tests (`251bb6c`). |
| Implement interactive Next.js `/analytics` dashboard | Installed `recharts@3.11.3`, built pure domain UI under `frontend/src/modules/analytics/`, wired API queries and `AnalyticsDashboard` under `frontend/src/plugs/analytics/`, mounted `/analytics` in App Router + navigation, and added Vitest + Playwright/axe-core E2E tests (`bad3bb2`). |
| Update docs & finalize PR readiness | Updated `docs/foundation/development.md`, marked `CRM-22` `Done` on [board.md](../board.md), verified Git diff hygiene, and opened PR against `main`. |

## Verification

- **Analytics Exporter (`bigdata/export/`):** `ANALYTICS_TEST_ADMIN_URL="postgres://minicrm:minicrm@127.0.0.1:5433/minicrm?sslmode=disable" ANALYTICS_DB_URL="postgres://minicrm_analytics_exporter:minicrm_exporter_dev@127.0.0.1:5433/minicrm?sslmode=disable" RUN_LIVE_MINIO_EXPORT_TEST=1 bigdata/export/.venv/bin/pytest -v bigdata/export/tests/` → **PASS** (`5 passed in 6.78s`); live exporter CLI `--once` loaded `graph_topology_loaded: 7` and `23` snapshots (`REAL`: 8 rows across 2 tenants, `SIMULATED`: 15 rows across 5 tenants).
- **Backend (`backend/`):** `gofmt -l .` clean, `go vet ./...` PASS, `DATABASE_URL="postgres://minicrm:minicrm@127.0.0.1:5433/minicrm?sslmode=disable" go test -race -cover ./...` → **PASS** (all packages green), `go build ./cmd/api ./cmd/migrate ./cmd/outbox` PASS.
- **Frontend Static & Unit/Component Checks (`frontend/`):** `pnpm lint` (158 files checked by Biome) PASS, `pnpm typecheck` (`tsc --noEmit`) PASS, `pnpm audit --audit-level=high` PASS (`No known vulnerabilities found`), `pnpm test:coverage` → **PASS** (`34` test files, `76` tests passed).
- **Frontend Production Build (`node:22-bookworm-slim`):** `pnpm build` (`next build`) → **PASS** (all 14 static routes built cleanly including `/analytics`).
- **Playwright E2E + Accessibility (`frontend/tests/analytics.spec.ts`):** Verified live registration, workspace creation, `/analytics` REAL vs. SIMULATED isolation against PostgreSQL-backed Go API (`:18080`), interactive graph & chart rendering, and `@axe-core/playwright` scan (`0` violations) → **PASS**.
