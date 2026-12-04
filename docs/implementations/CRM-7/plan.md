# CRM-7 — Membership Management & Role-Based Access Control (RBAC)

## Scope and Dependencies

Implement membership management and role-based access control for MiniCRM on `CRM-7/membership-rbac` (branched from `CRM-6/multi-tenant-workspace-management`), preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture, authoritative Go backend, and strictly client-only Next.js frontend. Execution requires Project Owner approval, Go `1.25+`, Node.js `22+`, pnpm `12+`, and PostgreSQL 17.

CRM-7 is strictly scoped to:
- Centralized RBAC model in `backend/internal/core/rbac.go` defining `ADMIN`, `MANAGER`, and `MEMBER` roles and scoped permissions (`workspace:read`, `workspace:update`, `members:read`, `members:add`, `members:update_role`, `members:remove`).
- Workspace member listing (`GET /api/v1/workspaces/current/members`), adding existing users by email (`POST /api/v1/workspaces/current/members`), role modification (`PATCH /api/v1/workspaces/current/members/{userId}`), and member removal (`DELETE /api/v1/workspaces/current/members/{userId}`), reusing `users`, `tenants`, and `memberships` (no extra DB migrations required).
- Enforcing role permissions and tenant isolation on the Go backend, preventing privilege escalation, unauthorized modifications (`403 Forbidden`), and removal or demotion of the last workspace `ADMIN` (`409 Conflict` via row locks inside `core.WithTx`).
- Pure HeroUI membership UI (`/workspaces/members`, navigation item) built with the CRM-4 design system.
- Unit, integration, and Playwright E2E + `axe-core` tests, plus updated [development.md](../../foundation/development.md).
- Excluded: email invitations, custom roles, CRM business features, audit logging, and Big Data processing.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/internal/core/rbac.go` | Centralized `Role`, `Permission`, `HasPermission`, and `RequirePermission` middleware. |
| `backend/internal/modules/memberships/` | Pure Go CQRS membership commands/queries, validation, narrow ports, and errors. |
| `backend/internal/plugs/memberships/` | `pgxpool` repository (with `SELECT ... FOR UPDATE` last-admin protection), HTTP handlers, and route mounting. |
| `backend/internal/plugs/workspaces/plug.go`, `app/router.go` | Return `RequireTenant`, enforce `core.RequirePermission` on workspace routes, and wire `memberships.Register` with zero cross-plug imports. |
| `frontend/src/modules/memberships/`, `plugs/memberships/`, `app/` | Pure HeroUI membership components, API panels, `/workspaces/members`, and `Members` navigation link. |
| Tests & Records | Go unit/integration tests, Vitest tests, Playwright E2E + `axe-core`, [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-7/` records. |

## Change Inventory

```text
.
├── backend/
│   ├── internal/
│   │   ├── app/
│   │   │   └── M  router.go
│   │   ├── core/
│   │   │   ├── A  rbac.go
│   │   │   └── tests/
│   │   │       └── A  rbac_test.go
│   │   ├── modules/
│   │   │   └── memberships/
│   │   │       ├── A  commands.go, errors.go, ports.go, queries.go, types.go
│   │   │       └── tests/
│   │   │           └── A  memberships_test.go
│   │   └── plugs/
│   │       ├── memberships/
│   │       │   ├── A  handler.go, plug.go, repository.go
│   │       │   └── tests/
│   │       │       └── A  handler_test.go
│   │       └── workspaces/
│   │           └── M  plug.go
│   └── tests/
│       └── A  memberships_integration_test.go
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-7/
│           └── A  plan.md, progress.md
└── frontend/
    ├── src/
    │   ├── app/
    │   │   ├── M  providers.tsx
    │   │   └── workspaces/
    │   │       └── members/
    │   │           └── A  page.tsx
    │   ├── modules/
    │   │   └── memberships/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── components/
    │   │       │   └── A  AddMemberForm.tsx, MemberList.tsx
    │   │       └── tests/
    │   │           └── A  memberships.test.tsx, schema.test.ts
    │   └── plugs/
    │       └── memberships/
    │           ├── A  commands.ts, index.tsx, queries.ts
    │           └── tests/
    │               └── A  memberships_plug.test.tsx
    └── tests/
        └── A  memberships.spec.ts
```

## Execution and Acceptance

1. Create `CRM-7/membership-rbac`, establish `CRM-7/plan.md` and `CRM-7/progress.md`, and register `CRM-7` on `board.md` as `In Progress`.
2. Implement `core/rbac.go`, `modules/memberships/`, `plugs/memberships/`, update `plugs/workspaces/plug.go` & `app/router.go`, and add Go unit & integration tests.
3. Verify backend with `gofmt`, `go vet ./...`, `go mod verify`, `go test -race -cover ./...`, and `go build` against PostgreSQL 17.
4. Implement frontend `modules/memberships/`, `plugs/memberships/`, `/workspaces/members`, and `providers.tsx` navigation item.
5. Verify frontend (`pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build`) and full-stack Playwright E2E + `axe-core` against PostgreSQL + Go backend + static frontend, then tear down Docker (`down -v`).
6. Update `docs/foundation/development.md`, record closure in `CRM-7/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
