# CRM-11 — Deal & Sales Pipeline Management

## Scope and Dependencies

Implement multi-tenant deal and sales pipeline management for MiniCRM on `CRM-11/deal-pipeline` (branched from `main`), preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture, authoritative Go backend, strictly client-only Next.js static export (`output: 'export'`), HeroUI v3 design system, RBAC permissions, same-tenant relationships, and atomic audit/outbox logging. Execution requires Project Owner approval, Go `1.25+`, Node.js `22+`, pnpm `12+`, and PostgreSQL 17.

CRM-11 is strictly scoped to:
- Versioned SQL migration (`000006_deals.{up,down}.sql`) adding `UNIQUE (tenant_id, id)` (`uq_contacts_tenant_id`) on `contacts`, creating `deals` (`id`, `tenant_id` referencing `tenants(id)`, `title`, `stage`, `amount_cents` BIGINT non-negative integer cents, `expected_close_date`, `closed_at`, `assigned_to_user_id`, `company_id`, `contact_id`, `created_at`, `updated_at`) with composite same-tenant foreign keys (`memberships (tenant_id, user_id)`, `companies (tenant_id, id)`, `contacts (tenant_id, id)`) using `ON DELETE SET NULL (<col>)`, `uq_deals_tenant_id UNIQUE (tenant_id, id)`, and creating `deal_status_history` (`id`, `tenant_id`, `deal_id`, `from_stage`, `to_stage`, `changed_by_user_id`, `changed_at`) referencing `deals (tenant_id, id)` with `ON DELETE CASCADE`.
- Pipeline stages: `NEW`, `CONTACTED`, `NEGOTIATION`, `WON`, and `LOST`.
- Closing & stage transition validation:
  - Transitioning a deal into `WON` (or creating directly as `WON`) requires `amountCents > 0` (`422` otherwise) and records `closed_at`.
  - Transitioning into `LOST` records `closed_at`.
  - Once a deal is `WON` or `LOST`, further stage changes (`PATCH .../stage` or stage modification on `PATCH .../deals/{id}`) return `409 Conflict` (`DEAL_CLOSED`). Moving to the same stage returns `409 Conflict` (`INVALID_STAGE_TRANSITION`).
  - Moving an open deal between `NEW`, `CONTACTED`, `NEGOTIATION`, `WON`, or `LOST` records an immutable row in `deal_status_history` atomically within the same database transaction.
- Pipeline KPIs computed authoritatively by the backend over the active workspace's deals: `totalDeals`, `openDeals`, `wonDeals`, `lostDeals`, `totalValueCents`, `openValueCents`, `wonValueCents`, and closed-deal `conversionRate` (`wonDeals / (wonDeals + lostDeals) * 100`, or `0` when `wonDeals + lostDeals == 0`).
- RBAC permissions (`deals:read`, `deals:create`, `deals:update`, `deals:delete`) in `backend/internal/core/rbac.go`: `ADMIN` and `MANAGER` hold all four permissions, while `MEMBER` holds read-only `deals:read`.
- Pure Go CQRS module (`backend/internal/modules/deals/`) and PostgreSQL/HTTP plug (`backend/internal/plugs/deals/`) providing:
  - `GET /api/v1/workspaces/current/deals` (search `q`, `stage`, `companyId`, `contactId`, `assignedToUserId`, `sortBy`, `sortDir`, `page`, `pageSize`)
  - `GET /api/v1/workspaces/current/deals/summary`
  - `POST /api/v1/workspaces/current/deals`
  - `GET /api/v1/workspaces/current/deals/{dealId}` (includes chronological `history`)
  - `PATCH /api/v1/workspaces/current/deals/{dealId}`
  - `PATCH /api/v1/workspaces/current/deals/{dealId}/stage`
  - `DELETE /api/v1/workspaces/current/deals/{dealId}`
- Tenant isolation, same-tenant assignee/company/contact verification (`422` on cross-tenant/unknown references), atomic `core.WithTx` writes paired with `core.RecordAuditInTx` (`deal.create`, `deal.update`, `deal.stage_change`, `deal.delete`), and standalone failure/denial audit recording without leaking PII.
- Pure HeroUI v3 UI components in `frontend/src/modules/deals/` (`DealKPICards`, `DealForm`, `DealFilters`, `DealList`, `DealKanbanBoard`, `DealDetailCard`) and `frontend/src/plugs/deals/` composed with `companyOptions`, `contactOptions`, and `memberOptions` on `/deals` (`frontend/src/app/deals/page.tsx`) with zero cross-plug imports, linked via `"Deals"` in `providers.tsx`.
- Unit, integration, and Playwright E2E + `axe-core` tests, plus updated [development.md](../../foundation/development.md).
- Excluded: leads, tasks, products, quotations, multi-currency conversion, third-party drag-and-drop dependencies, Kafka publishing workers, Spark processing, and BI analytics dashboards.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/migrations/000006_deals.{up,down}.sql` | Tenant-scoped `deals` and `deal_status_history` tables with composite same-tenant FKs and indexes. |
| `backend/internal/core/rbac.go` | `PermDealsRead/Create/Update/Delete` permissions across `ADMIN`, `MANAGER`, and `MEMBER`. |
| `backend/internal/modules/deals/` | Pure Go CQRS deal commands, queries, stage/closing validation, KPI calculator, sort/pagination normalization, ports, and errors. |
| `backend/internal/plugs/deals/` | Tenant-isolated PostgreSQL repository with same-tenant assignee/company/contact checks, status history, KPI queries, atomic audit/outbox writes, HTTP handlers, and route mounting. |
| `backend/internal/app/router.go` | Zero-cross-plug wiring of `deals.Register`. |
| `frontend/src/modules/deals/`, `plugs/deals/`, `app/deals/` | HeroUI KPI cards, forms, filters, list view, Kanban stage board with accessible stage moves, detail drawer/card with status history, `/deals` page, and sidebar navigation. |
| Tests & Records | Go unit/integration tests, Vitest tests, Playwright E2E + `axe-core`, [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-11/` records. |

## Change Inventory

```text
.
├── backend/
│   ├── migrations/
│   │   └── A  000006_deals.up.sql, 000006_deals.down.sql
│   ├── internal/
│   │   ├── app/
│   │   │   └── M  router.go
│   │   ├── core/
│   │   │   ├── M  rbac.go
│   │   │   └── tests/
│   │   │       └── M  rbac_test.go
│   │   ├── modules/
│   │   │   └── deals/
│   │   │       ├── A  commands.go, errors.go, ports.go, queries.go, types.go
│   │   │       └── tests/
│   │   │           └── A  deals_test.go
│   │   └── plugs/
│   │       └── deals/
│   │           ├── A  handler.go, plug.go, repository.go
│   │           └── tests/
│   │               └── A  handler_test.go
│   └── tests/
│       └── A  deals_integration_test.go
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-11/
│           └── A  plan.md, progress.md
└── frontend/
    ├── src/
    │   ├── app/
    │   │   ├── M  providers.tsx
    │   │   └── deals/
    │   │       └── A  page.tsx
    │   ├── modules/
    │   │   └── deals/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── components/
    │   │       │   └── A  DealDetailCard.tsx, DealFilters.tsx, DealForm.tsx, DealKPICards.tsx, DealKanbanBoard.tsx, DealList.tsx
    │   │       └── tests/
    │   │           └── A  deals.test.tsx, schema.test.ts
    │   └── plugs/
    │       └── deals/
    │           ├── A  commands.ts, index.tsx, queries.ts
    │           └── tests/
    │               └── A  deals_plug.test.tsx
    └── tests/
        └── A  deals.spec.ts
```

## Execution and Acceptance

1. Create `CRM-11/deal-pipeline` from `main`, establish `CRM-11/plan.md` and `CRM-11/progress.md`, and register `CRM-11` on `board.md` as `In Progress`.
2. Add `000006_deals.{up,down}.sql`, extend `core/rbac.go`, implement `modules/deals/` and `plugs/deals/`, wire into `app/router.go`, and add Go unit & integration tests.
3. Verify backend against PostgreSQL 17 (`migrate up/down/up/status`, `gofmt`, `go vet ./...`, `go mod verify`, `go test -race -cover ./...`, `go build ./cmd/api ./cmd/migrate`).
4. Implement frontend `modules/deals/`, `plugs/deals/`, `/deals`, and navigation item in `providers.tsx`.
5. Verify frontend (`pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build`) and full-stack Playwright E2E + `axe-core` against PostgreSQL + Go backend + static frontend, then tear down Docker (`down -v`).
6. Update `docs/foundation/development.md`, record closure in `CRM-11/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
