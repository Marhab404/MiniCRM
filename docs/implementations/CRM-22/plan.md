# CRM-22 — Analytics API & Interactive Dashboards

## Scope and Dependencies

Implement the read-only analytics REST API (Go) and interactive analytics dashboards (Next.js + HeroUI + Recharts) on branch `CRM-22/analytics-api-dashboards` (branched from `main` `b47232e`), reusing PostgreSQL `analytics_snapshots` (CRM-21 `000007_analytics_snapshots`) and existing Big Data snapshot outputs without altering Spark pipelines or introducing CRM business features.

CRM-22 is strictly scoped to:
- **Snapshot Topology Enrichment (`bigdata/export/readers.py`):** optionally emits compact tenant-scoped `graph.topology` snapshots (nodes with degrees/community/PageRank + edges with relationships/actions) alongside existing `graphframes.*` / `graphx.*` keys without modifying Spark pipelines or database schema.
- **Go Backend (`Core + Plug-and-Play Modules + Lightweight CQRS`, Queries-only):**
  - `backend/internal/core/rbac.go` (+ `rbac_test.go`): adds `PermAnalyticsRead` (`analytics:read`) granted to `ADMIN` and `MANAGER` (`MEMBER` denied with `403 Forbidden`).
  - `backend/internal/modules/analytics/`: pure domain types, filter validation, `ReadPort`, `Queries`, and isolated unit tests (`tests/analytics_test.go`).
  - `backend/internal/plugs/analytics/`: `repository.go` (parameterized SQL over `analytics_snapshots`), `handler.go` (RFC 9457 Problem Details + read-only `GET` handlers), `plug.go`, and HTTP handler tests (`tests/handler_test.go`), mounted in `backend/internal/app/router.go`.
  - Endpoints:
    - `GET /api/v1/workspaces/current/analytics/activity` (`source = 'REAL'`, strictly scoped to `tenantCtx.TenantID`)
    - `GET /api/v1/workspaces/current/analytics/graph` (`source = 'REAL'`, strictly scoped to `tenantCtx.TenantID`)
    - `GET /api/v1/analytics/demo/tenants` (lists `SIMULATED` demo tenants not in `tenants`)
    - `GET /api/v1/analytics/demo/activity` (`source = 'SIMULATED'`, strictly separated from real `tenants`)
    - `GET /api/v1/analytics/demo/graph` (`source = 'SIMULATED'`, strictly separated from real `tenants`)
  - `backend/tests/analytics_integration_test.go`: live PostgreSQL verification of RBAC, tenant isolation, `REAL`/`SIMULATED` separation, filtering, and freshness calculation.
- **Next.js Frontend (`Core + Plug-and-Play Modules + Lightweight CQRS`, Client-Only SPA):**
  - `frontend/package.json` / `pnpm-lock.yaml`: adds `recharts@^3.11.3`.
  - `frontend/src/modules/analytics/`: Zod schemas (`schema.ts`), TypeScript DTOs (`types.ts`), pure UI components (`ActivityOverview`, `WindowTimeSeriesChart`, `InteractiveGraphExplorer`, `GraphMetricsCharts`, `AnomalySignalsTable`, `AnalyticsFilters`, `FreshnessBanner`), and Vitest tests.
  - `frontend/src/plugs/analytics/`: `queries.ts` (`httpGet` + `AbortSignal` + Zod validation), wired `AnalyticsDashboard` (`index.tsx` with auto-refresh and loading/empty/error/restricted/stale states), and plug tests.
  - `frontend/src/app/analytics/page.tsx` & `frontend/src/app/providers.tsx` (`Analytics` nav link), plus `frontend/tests/analytics.spec.ts` (Playwright E2E + axe-core).
- Updating [development.md](../../foundation/development.md), [board.md](../board.md), and CRM-22 records.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `bigdata/export/readers.py`, `test_exporter.py` | Emit compact tenant-scoped `graph.topology` snapshots for interactive UI rendering. |
| `backend/internal/{core/rbac.go,modules/analytics/*,plugs/analytics/*,app/router.go}` | Read-only CQRS analytics queries, RBAC enforcement, tenant/`REAL`-vs-`SIMULATED` isolation, and RFC 9457 endpoints. |
| `frontend/src/{modules/analytics/*,plugs/analytics/*,app/analytics/page.tsx,app/providers.tsx}` | Responsive HeroUI + Recharts activity and interactive graph dashboards with freshness and auto-refresh. |
| Tests & Docs | Go unit/handler/DB tests, Vitest + Playwright/axe-core E2E tests, and updated [development.md](../../foundation/development.md) & `CRM-22/{plan,progress}.md`. |

## Change Inventory

```text
.
├── backend/
│   ├── internal/
│   │   ├── app/
│   │   │   └── M  router.go
│   │   ├── core/
│   │   │   ├── M  rbac.go
│   │   │   └── tests/
│   │   │       └── M  rbac_test.go
│   │   ├── modules/
│   │   │   └── A  analytics/
│   │   │       ├── A  errors.go, ports.go, queries.go, types.go
│   │   │       └── A  tests/
│   │   │           └── A  analytics_test.go
│   │   └── plugs/
│   │       └── A  analytics/
│   │           ├── A  handler.go, plug.go, repository.go
│   │           └── A  tests/
│   │               └── A  handler_test.go
│   └── tests/
│       └── A  analytics_integration_test.go
├── bigdata/
│   └── export/
│       ├── M  readers.py
│       └── tests/
│           └── M  test_exporter.py
├── docs/
│   ├── foundation/
│   │   ├── M  development.md
│   │   └── U  architecture.md, production.md
│   └── implementations/
│       ├── M  board.md
│       └── A  CRM-22/
│           └── A  plan.md, progress.md
└── frontend/
    ├── M  package.json, pnpm-lock.yaml
    ├── src/
    │   ├── app/
    │   │   ├── M  providers.tsx
    │   │   └── A  analytics/
    │   │       └── A  page.tsx
    │   ├── modules/
    │   │   └── A  analytics/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── A  components/
    │   │       │   └── A  ActivityOverview.tsx, AnalyticsFilters.tsx, AnomalySignalsTable.tsx, FreshnessBanner.tsx, GraphMetricsCharts.tsx, InteractiveGraphExplorer.tsx, WindowTimeSeriesChart.tsx
    │   │       └── A  tests/
    │   │           └── A  analytics.test.tsx, schema.test.ts
    │   └── plugs/
    │       └── A  analytics/
    │           ├── A  index.tsx, queries.ts
    │           └── A  tests/
    │               └── A  analytics_plug.test.tsx
    └── tests/
        └── A  analytics.spec.ts
```

## Execution and Acceptance

1. Branch `CRM-22/analytics-api-dashboards` from `main` (`b47232e`), register `CRM-22` (`To Do` -> `In Progress`) on `board.md`, and push tracking docs.
2. Add `graph.topology` extraction in `bigdata/export/readers.py` + `test_exporter.py` and verify `pytest`.
3. Implement Go `PermAnalyticsRead`, `modules/analytics`, `plugs/analytics`, router registration, and unit/handler/PostgreSQL integration tests; verify `gofmt`, `go vet`, `go test -race`, and `go build`.
4. Install `recharts`, implement Next.js `modules/analytics`, `plugs/analytics`, `/analytics` route, Vitest tests, and Playwright E2E + axe-core checks; verify `pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test:coverage`, `pnpm build`, and `pnpm test:e2e`.
5. Update `docs/foundation/development.md`, close `CRM-22/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check`, push cleanly, open PR for Owner review, and stop.
