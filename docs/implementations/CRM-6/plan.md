# CRM-6 — Multi-Tenant Workspace Management

## Scope and Dependencies

Implement the multi-tenant workspace management foundation for MiniCRM on `CRM-6/multi-tenant-workspace-management`, preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture, authoritative Go backend, and client-only Next.js frontend. Execution requires Project Owner approval, Go `1.25+`, Node.js `22+`, pnpm `12+`, and PostgreSQL 17.

CRM-6 is strictly scoped to:
- Workspace creation, listing, selection, switching, and settings management reusing `tenants` and `memberships` (no extra DB migrations required).
- Transactional creator `ADMIN` role assignment inside `core.WithTx`.
- Server-authoritative active tenant context (`minicrm_tenant` `HttpOnly` cookie / `X-Tenant-ID` header) validated against `memberships` on every tenant-scoped request via `RequireTenant` middleware, enforcing tenant isolation and `ADMIN`-only settings updates.
- HeroUI workspace UI (`/workspaces`, `/workspaces/settings`, header switcher) built with the CRM-4 design system.
- Unit, integration, and Playwright E2E + `axe-core` tests, plus updated [development.md](../../foundation/development.md).
- Excluded: member invitations, membership administration, advanced RBAC, CRM business features, and Big Data processing.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/internal/core/config.go`, `security.go` | `TENANT_COOKIE_NAME` config and `TenantContext` (`WithTenantContext`, `TenantFromContext`). |
| `backend/internal/modules/workspaces/` | Pure Go CQRS workspace commands/queries, validation, narrow ports, and errors. |
| `backend/internal/plugs/workspaces/` | `pgxpool` repository, HTTP handlers, `RequireTenant` membership-validation middleware, and route mounting. |
| `backend/internal/app/router.go`, `plugs/auth/` | Zero-cross-plug middleware wiring (`requireAuth`) and clearing tenant cookie on logout. |
| `frontend/src/core/ui/shell.tsx` | Optional `headerActions` slot in `AppShell`. |
| `frontend/src/modules/workspaces/`, `plugs/workspaces/`, `app/` | Pure HeroUI workspace components, `WorkspaceProvider`, `/workspaces`, `/workspaces/settings`, and header switcher. |
| Tests & Records | Go unit/integration tests, Vitest tests, Playwright E2E + `axe-core`, [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-6/` records. |

## Change Inventory

```text
.
├── backend/
│   ├── M  .env.example
│   └── internal/
│       ├── app/
│       │   └── M  router.go
│       ├── core/
│       │   ├── M  config.go, security.go
│       │   └── tests/
│       │       └── M  config_test.go, security_test.go
│       ├── modules/
│       │   └── workspaces/
│       │       ├── A  commands.go, errors.go, ports.go, queries.go, types.go
│       │       └── tests/
│       │           └── A  workspaces_test.go
│       └── plugs/
│           ├── auth/
│           │   └── M  handler.go, plug.go
│           └── workspaces/
│               ├── A  handler.go, plug.go, repository.go
│               └── tests/
│                   └── A  handler_test.go
│   └── tests/
│       └── A  workspaces_integration_test.go
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-6/
│           └── A  plan.md, progress.md
└── frontend/
    ├── src/
    │   ├── app/
    │   │   ├── M  providers.tsx
    │   │   └── workspaces/
    │   │       ├── A  page.tsx
    │   │       └── settings/
    │   │           └── A  page.tsx
    │   ├── core/
    │   │   └── ui/
    │   │       └── M  shell.tsx
    │   ├── modules/
    │   │   └── workspaces/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── components/
    │   │       │   └── A  CreateWorkspaceForm.tsx, WorkspaceList.tsx, WorkspaceSettingsForm.tsx, WorkspaceSwitcher.tsx
    │   │       └── tests/
    │   │           └── A  schema.test.ts, workspaces.test.tsx
    │   └── plugs/
    │       └── workspaces/
    │           ├── A  commands.ts, index.tsx, queries.ts
    │           └── tests/
    │               └── A  workspaces_plug.test.tsx
    └── tests/
        └── A  workspaces.spec.ts
```

## Execution and Acceptance

1. Create `CRM-6/multi-tenant-workspace-management` from `main`, establish `CRM-6/plan.md` and `CRM-6/progress.md`, and register `CRM-6` on `board.md` as `In Progress`.
2. Implement `core` tenant context/config, `modules/workspaces/`, `plugs/workspaces/`, and wire `requireAuth` in `app/router.go`.
3. Verify backend with `gofmt`, `go vet ./...`, `go mod verify`, `go test -race -cover ./...`, and `go build` against PostgreSQL 17.
4. Update `AppShell` (`headerActions`), implement frontend `modules/workspaces/`, `plugs/workspaces/`, `/workspaces`, `/workspaces/settings`, and `providers.tsx`.
5. Verify frontend (`pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build`) and full-stack Playwright E2E + `axe-core` against PostgreSQL + Go backend + static frontend, then tear down Docker (`down -v`).
6. Update `docs/foundation/development.md`, record closure in `CRM-6/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
