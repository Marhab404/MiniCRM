# CRM-10 — Contact Management

## Scope and Dependencies

Implement multi-tenant contact management for MiniCRM on `CRM-10/contact-management` (branched from `CRM-9/company-management`), preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture, authoritative Go backend, strictly client-only Next.js static export (`output: 'export'`), RBAC permissions, same-tenant company relationships, and atomic audit/outbox logging. Execution requires Project Owner approval, Go `1.25+`, Node.js `22+`, pnpm `12+`, and PostgreSQL 17.

CRM-10 is strictly scoped to:
- Versioned SQL migration (`000005_contacts.{up,down}.sql`) adding `UNIQUE (tenant_id, id)` (`uq_companies_tenant_id`) on `companies` and creating `contacts` (`id`, `tenant_id` referencing `tenants(id)`, optional `company_id`, `first_name`, `last_name`, `email`, `phone`, `job_title`, `created_at`, `updated_at`) with composite FK `FOREIGN KEY (tenant_id, company_id) REFERENCES companies (tenant_id, id) ON DELETE SET NULL (company_id)` and tenant/name/company indexes.
- RBAC permissions (`contacts:read`, `contacts:create`, `contacts:update`, `contacts:delete`) in `backend/internal/core/rbac.go`: `ADMIN` and `MANAGER` hold all four permissions, while `MEMBER` holds read-only `contacts:read`.
- Pure Go CQRS module (`backend/internal/modules/contacts/`) and PostgreSQL/HTTP plug (`backend/internal/plugs/contacts/`) providing:
  - `GET /api/v1/workspaces/current/contacts` (search `q`, `companyId` filter, `sortBy`, `sortDir`, `page`, `pageSize`)
  - `POST /api/v1/workspaces/current/contacts`
  - `GET /api/v1/workspaces/current/contacts/{contactId}`
  - `PATCH /api/v1/workspaces/current/contacts/{contactId}`
  - `DELETE /api/v1/workspaces/current/contacts/{contactId}`
- Tenant isolation, same-tenant `companyId` verification (`422` `INVALID_COMPANY` on cross-tenant/unknown company ID), atomic `core.WithTx` writes paired with `core.RecordAuditInTx` (`contact.create`, `contact.update`, `contact.delete`), and standalone failure/denial audit recording without leaking PII.
- Pure HeroUI v3 UI components in `frontend/src/modules/contacts/` and `frontend/src/plugs/contacts/` composed with `companyOptions` on `/contacts` (`frontend/src/app/contacts/page.tsx`) with zero cross-plug imports, linked via `"Contacts"` in `providers.tsx`.
- Unit, integration, and Playwright E2E + `axe-core` tests, plus updated [development.md](../../foundation/development.md).
- Excluded: deals, leads, tasks, tags, timelines, CSV imports/exports, Kafka publishing workers, Spark processing, and analytics dashboards.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/migrations/000005_contacts.{up,down}.sql` | Tenant-scoped `contacts` table with composite same-tenant `companies` FK and search/sort indexes. |
| `backend/internal/core/rbac.go` | `PermContactsRead/Create/Update/Delete` permissions across `ADMIN`, `MANAGER`, and `MEMBER`. |
| `backend/internal/modules/contacts/` | Pure Go CQRS contact commands, queries, field validation, sort/pagination normalization, ports, and errors. |
| `backend/internal/plugs/contacts/` | Tenant-isolated PostgreSQL repository with same-tenant company verification, atomic audit/outbox writes, HTTP handlers, and route mounting. |
| `backend/internal/app/router.go` | Zero-cross-plug wiring of `contacts.Register`. |
| `frontend/src/modules/contacts/`, `plugs/contacts/`, `app/contacts/` | HeroUI forms, filters, list, detail view, API commands/queries, `/contacts` page, and sidebar navigation. |
| Tests & Records | Go unit/integration tests, Vitest tests, Playwright E2E + `axe-core`, [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-10/` records. |

## Change Inventory

```text
.
├── backend/
│   ├── migrations/
│   │   └── A  000005_contacts.up.sql, 000005_contacts.down.sql
│   ├── internal/
│   │   ├── app/
│   │   │   └── M  router.go
│   │   ├── core/
│   │   │   ├── M  rbac.go
│   │   │   └── tests/
│   │   │       └── M  rbac_test.go
│   │   ├── modules/
│   │   │   └── contacts/
│   │   │       ├── A  commands.go, errors.go, ports.go, queries.go, types.go
│   │   │       └── tests/
│   │   │           └── A  contacts_test.go
│   │   └── plugs/
│   │       └── contacts/
│   │           ├── A  handler.go, plug.go, repository.go
│   │           └── tests/
│   │               └── A  handler_test.go
│   └── tests/
│       └── A  contacts_integration_test.go
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-10/
│           └── A  plan.md, progress.md
└── frontend/
    ├── src/
    │   ├── app/
    │   │   ├── M  providers.tsx
    │   │   └── contacts/
    │   │       └── A  page.tsx
    │   ├── modules/
    │   │   └── contacts/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── components/
    │   │       │   └── A  ContactDetailCard.tsx, ContactFilters.tsx, ContactForm.tsx, ContactList.tsx
    │   │       └── tests/
    │   │           └── A  contacts.test.tsx, schema.test.ts
    │   └── plugs/
    │       └── contacts/
    │           ├── A  commands.ts, index.tsx, queries.ts
    │           └── tests/
    │               └── A  contacts_plug.test.tsx
    └── tests/
        └── A  contacts.spec.ts
```

## Execution and Acceptance

1. Create `CRM-10/contact-management`, establish `CRM-10/plan.md` and `CRM-10/progress.md`, and register `CRM-10` on `board.md` as `In Progress`.
2. Add `000005_contacts.{up,down}.sql`, extend `core/rbac.go`, implement `modules/contacts/` and `plugs/contacts/`, wire into `app/router.go`, and add Go unit & integration tests.
3. Verify backend against PostgreSQL 17 (`migrate up/down/up/status`, `gofmt`, `go vet ./...`, `go mod verify`, `go test -race -cover ./...`, `go build ./cmd/api ./cmd/migrate`).
4. Implement frontend `modules/contacts/`, `plugs/contacts/`, `/contacts`, and navigation item in `providers.tsx`.
5. Verify frontend (`pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build`) and full-stack Playwright E2E + `axe-core` against PostgreSQL + Go backend + static frontend, then tear down Docker (`down -v`).
6. Update `docs/foundation/development.md`, record closure in `CRM-10/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
