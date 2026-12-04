# CRM-9 — Company Management

## Scope and Dependencies

Implement multi-tenant company management for MiniCRM on `CRM-9/company-management` (branched from `main`), preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture, authoritative Go backend, strictly client-only Next.js static export (`output: 'export'`), RBAC permissions, and atomic audit/outbox logging. Execution requires Project Owner approval, Go `1.25+`, Node.js `22+`, pnpm `12+`, and PostgreSQL 17.

CRM-9 is strictly scoped to:
- Versioned SQL migration (`000004_companies.{up,down}.sql`) creating the `companies` table (`id`, `tenant_id` referencing `tenants(id)`, `name`, `industry`, `website`, `email`, `phone`, `address`, `created_at`, `updated_at`) with essential constraints and tenant/name/industry indexes.
- RBAC permissions (`companies:read`, `companies:create`, `companies:update`, `companies:delete`) in `backend/internal/core/rbac.go`: `ADMIN` and `MANAGER` hold all four permissions, while `MEMBER` holds read-only `companies:read`.
- Pure Go CQRS module (`backend/internal/modules/companies/`) and PostgreSQL/HTTP plug (`backend/internal/plugs/companies/`) providing:
  - `GET /api/v1/workspaces/current/companies` (search `q`, `industry` filter, `sortBy`, `sortDir`, `page`, `pageSize`)
  - `POST /api/v1/workspaces/current/companies`
  - `GET /api/v1/workspaces/current/companies/{companyId}`
  - `PATCH /api/v1/workspaces/current/companies/{companyId}`
  - `DELETE /api/v1/workspaces/current/companies/{companyId}`
- Tenant isolation (`WHERE id = $1 AND tenant_id = $2`), atomic `core.WithTx` persistence paired with `core.RecordAuditInTx` (`company.create`, `company.update`, `company.delete`), and standalone failure/denial audit recording (`RecordAuditStandalone` + `RequirePermissionWithAudit`) without leaking PII in audit events.
- Pure HeroUI v3 UI components in `frontend/src/modules/companies/` and `frontend/src/plugs/companies/` composed on `/companies` (`frontend/src/app/companies/page.tsx`, supporting creation, listing, detail inspection, updating, deletion with confirmation dialog, search, filtering, sorting, and pagination) and linked via `"Companies"` in `providers.tsx`.
- Unit, integration, and Playwright E2E + `axe-core` tests, plus updated [development.md](../../foundation/development.md).
- Excluded: contacts, deals, leads, custom fields, CSV imports/exports, Kafka publishing workers, Spark processing, and analytics dashboards.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/migrations/000004_companies.{up,down}.sql` | Tenant-scoped `companies` table and search/sort indexes. |
| `backend/internal/core/rbac.go` | `PermCompaniesRead/Create/Update/Delete` permissions across `ADMIN`, `MANAGER`, and `MEMBER`. |
| `backend/internal/modules/companies/` | Pure Go CQRS company commands, queries, field validation, sort/pagination normalization, ports, and errors. |
| `backend/internal/plugs/companies/` | Tenant-isolated PostgreSQL repository with atomic audit/outbox writes, HTTP handlers, and route mounting. |
| `backend/internal/app/router.go` | Zero-cross-plug wiring of `companies.Register`. |
| `frontend/src/modules/companies/`, `plugs/companies/`, `app/companies/` | HeroUI forms, filters, list, detail/edit view, API commands/queries, `/companies` page, and sidebar navigation. |
| Tests & Records | Go unit/integration tests, Vitest tests, Playwright E2E + `axe-core`, [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-9/` records. |

## Change Inventory

```text
.
├── backend/
│   ├── migrations/
│   │   └── A  000004_companies.up.sql, 000004_companies.down.sql
│   ├── internal/
│   │   ├── app/
│   │   │   └── M  router.go
│   │   ├── core/
│   │   │   ├── M  rbac.go
│   │   │   └── tests/
│   │   │       └── M  rbac_test.go
│   │   ├── modules/
│   │   │   └── companies/
│   │   │       ├── A  commands.go, errors.go, ports.go, queries.go, types.go
│   │   │       └── tests/
│   │   │           └── A  companies_test.go
│   │   └── plugs/
│   │       └── companies/
│   │           ├── A  handler.go, plug.go, repository.go
│   │           └── tests/
│   │               └── A  handler_test.go
│   └── tests/
│       └── A  companies_integration_test.go
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-9/
│           └── A  plan.md, progress.md
└── frontend/
    ├── src/
    │   ├── app/
    │   │   ├── M  providers.tsx
    │   │   └── companies/
    │   │       └── A  page.tsx
    │   ├── modules/
    │   │   └── companies/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── components/
    │   │       │   └── A  CompanyDetailCard.tsx, CompanyFilters.tsx, CompanyForm.tsx, CompanyList.tsx
    │   │       └── tests/
    │   │           └── A  companies.test.tsx, schema.test.ts
    │   └── plugs/
    │       └── companies/
    │           ├── A  commands.ts, index.tsx, queries.ts
    │           └── tests/
    │               └── A  companies_plug.test.tsx
    └── tests/
        └── A  companies.spec.ts
```

## Execution and Acceptance

1. Create `CRM-9/company-management` from `main`, establish `CRM-9/plan.md` and `CRM-9/progress.md`, and register `CRM-9` on `board.md` as `In Progress`.
2. Add `000004_companies.{up,down}.sql`, extend `core/rbac.go`, implement `modules/companies/` and `plugs/companies/`, wire into `app/router.go`, and add Go unit & integration tests.
3. Verify backend against PostgreSQL 17 (`migrate up/down/up/status`, `gofmt`, `go vet ./...`, `go mod verify`, `go test -race -cover ./...`, `go build ./cmd/api ./cmd/migrate`).
4. Implement frontend `modules/companies/`, `plugs/companies/`, `/companies`, and navigation item in `providers.tsx`.
5. Verify frontend (`pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build`) and full-stack Playwright E2E + `axe-core` against PostgreSQL + Go backend + static frontend, then tear down Docker (`down -v`).
6. Update `docs/foundation/development.md`, record closure in `CRM-9/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
