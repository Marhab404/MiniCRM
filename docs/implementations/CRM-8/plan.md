# CRM-8 — Audit Logging & Transactional Outbox

## Scope and Dependencies

Implement append-only audit logging (`activity_events`) and transactional outbox (`event_outbox`) for MiniCRM on `CRM-8/audit-outbox` (branched from `main`), preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture, authoritative Go backend, and strictly client-only Next.js frontend. Execution requires Project Owner approval, Go `1.25+`, Node.js `22+`, pnpm `12+`, and PostgreSQL 17.

CRM-8 is strictly scoped to:
- Versioned SQL migration (`000003_audit_outbox.{up,down}.sql`) creating `activity_events` and `event_outbox` with indexes for tenant-isolated querying and pending outbox dispatch.
- Centralized standardized event contract in `backend/internal/core/audit.go`: `event_id`, `tenant_id`, `user_id`, `role_id`, `resource_id`, `resource_type`, `action`, `status`, `error_code`, `duration_ms`, `event_time`, plus `AuditRecorder` and timing context helpers.
- RBAC permission `PermAuditRead` (`"audit:read"`) granted to `ADMIN` and `MANAGER` roles (`MEMBER` returns `403 Forbidden`), with `RequirePermissionWithAudit` in `backend/internal/core/rbac.go`.
- Pure Go CQRS audit module (`backend/internal/modules/audit/`) and PostgreSQL/HTTP plug (`backend/internal/plugs/audit/`) serving `GET /api/v1/workspaces/current/audit` with tenant isolation, filtering (`status`, `resourceType`, `action`), and pagination (`page`, `pageSize`).
- Atomic in-transaction (`core.WithTx`) persistence of business mutations + `activity_events` + `event_outbox` across `auth`, `workspaces`, and `memberships`, plus separate standalone recording of failed and denied operations without persisting failed business mutations or sensitive data.
- Pure HeroUI audit history interface (`/workspaces/audit`, `Members` sibling nav item `"Audit log"`) with filtering and pagination.
- Unit, integration, and Playwright E2E + `axe-core` tests, plus updated [development.md](../../foundation/development.md).
- Excluded: Kafka publishing runtime, Spark jobs, analytics dashboards, alerting, audit exports, and additional CRM business features.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/migrations/000003_audit_outbox.{up,down}.sql` | Append-only `activity_events` and `event_outbox` tables with query and pending-outbox indexes. |
| `backend/internal/core/audit.go`, `rbac.go` | Standardized event contract, `AuditRecorder`, timing context helpers, `PermAuditRead`, and audit-emitting RBAC guard. |
| `backend/internal/modules/audit/` | Pure Go CQRS audit query handler, filter/pagination validation, narrow read port, and errors. |
| `backend/internal/plugs/audit/` | PostgreSQL `AuditRecorder` (`RecordInTx` + `RecordStandalone`) and tenant-isolated `GET /api/v1/workspaces/current/audit` handler. |
| `backend/internal/plugs/{auth,workspaces,memberships}/`, `app/` | Atomic audit + outbox writes in mutations, standalone failure/denial audit recording, request start middleware, and zero-cross-plug wiring. |
| `frontend/src/modules/audit/`, `plugs/audit/`, `app/` | Pure HeroUI `AuditFilters`, `AuditTable`, `AuditPanel`, `/workspaces/audit`, and navigation link. |
| Tests & Records | Go unit/integration tests, Vitest tests, Playwright E2E + `axe-core`, [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-8/` records. |

## Change Inventory

```text
.
├── backend/
│   ├── migrations/
│   │   └── A  000003_audit_outbox.up.sql, 000003_audit_outbox.down.sql
│   └── internal/
│       ├── app/
│       │   └── M  middleware.go, router.go
│       ├── core/
│       │   ├── A  audit.go
│       │   ├── M  rbac.go
│       │   └── tests/
│       │       ├── A  audit_test.go
│       │       └── M  rbac_test.go
│       ├── modules/
│       │   └── audit/
│       │       ├── A  errors.go, ports.go, queries.go, types.go
│       │       └── tests/
│       │           └── A  audit_test.go
│       └── plugs/
│           ├── audit/
│           │   ├── A  handler.go, plug.go, repository.go
│           │   └── tests/
│           │       └── A  handler_test.go
│           ├── auth/
│           │   └── M  handler.go, plug.go, repository.go, tests/handler_test.go
│           ├── memberships/
│           │   └── M  handler.go, plug.go, repository.go, tests/handler_test.go
│           └── workspaces/
│               └── M  handler.go, plug.go, repository.go, tests/handler_test.go
│   └── tests/
│       └── A  audit_integration_test.go
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-8/
│           └── A  plan.md, progress.md
└── frontend/
    ├── src/
    │   ├── app/
    │   │   ├── M  providers.tsx
    │   │   └── workspaces/
    │   │       └── audit/
    │   │           └── A  page.tsx
    │   ├── modules/
    │   │   └── audit/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── components/
    │   │       │   └── A  AuditFilters.tsx, AuditTable.tsx
    │   │       └── tests/
    │   │           └── A  audit.test.tsx, schema.test.ts
    │   └── plugs/
    │       └── audit/
    │           ├── A  index.tsx, queries.ts
    │           └── tests/
    │               └── A  audit_plug.test.tsx
    └── tests/
        └── A  audit.spec.ts
```

## Execution and Acceptance

1. Create `CRM-8/audit-outbox` from `main`, establish `CRM-8/plan.md` and `CRM-8/progress.md`, and register `CRM-8` on `board.md` as `In Progress`.
2. Add migration `000003_audit_outbox.{up,down}.sql`, `core/audit.go`, and `core/rbac.go` updates + unit tests.
3. Implement `modules/audit/`, `plugs/audit/`, instrument `auth`, `workspaces`, and `memberships` (atomic `RecordInTx` on mutations, `RecordStandalone` on failure/denial), and wire in `app/`.
4. Verify backend with `gofmt`, `go vet ./...`, `go mod verify`, `go run ./cmd/migrate up/down/up`, `go test -race -cover ./...`, and `go build ./cmd/api ./cmd/migrate` against PostgreSQL 17.
5. Implement frontend `modules/audit/`, `plugs/audit/`, `/workspaces/audit`, and navigation item in `providers.tsx`.
6. Verify frontend (`pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build`) and full-stack Playwright E2E + `axe-core` against PostgreSQL + Go backend + static frontend, then tear down Docker (`down -v`).
7. Update `docs/foundation/development.md`, record closure in `CRM-8/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
