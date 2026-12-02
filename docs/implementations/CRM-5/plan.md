# CRM-5 — Authentication & Account Management

## Scope and Dependencies

Implement the authentication and account management foundation for MiniCRM on `CRM-5/authentication-account-management`, preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture, authoritative Go backend, and strictly client-only Next.js frontend. Execution requires Project Owner approval, Go `1.25+`, Node.js `22+`, pnpm `12+`, and PostgreSQL 17.

CRM-5 is strictly scoped to:
- Database migration (`000002_auth_schema`) extending `users` (`password_hash`, `updated_at`) and adding `sessions`.
- Argon2id password hashing, opaque SHA-256-hashed `HttpOnly` session cookies, CSRF protection, session fixation prevention, and brute-force rate limiting.
- Backend `modules/auth/` and `plugs/auth/` (`register`, `login`, `logout`, `me`, `profile`, `password`), plus `RequireAuth` middleware.
- Frontend `core/http.ts` credential + CSRF support, `modules/auth/`, `plugs/auth/`, and HeroUI pages `/login`, `/register`, and protected `/account`.
- Unit, integration, and Playwright E2E + `axe-core` tests, plus updated [development.md](../../foundation/development.md).
- Excluded: tenant management, membership management, RBAC, CRM business features, and Big Data processing.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/migrations/000002_auth_schema.{up,down}.sql` | Extends `users` and adds `sessions` table + indexes. |
| `backend/internal/core/config.go`, `security.go` | Auth/session/rate-limit config, Argon2id hashing, token helpers, `Principal` context, and `RateLimiter`. |
| `backend/internal/app/middleware.go`, `router.go` | CORS credentials, CSRF origin/header guard, and `auth` plug mounting. |
| `backend/internal/modules/auth/`, `plugs/auth/` | CQRS auth commands/queries, `pgxpool` repository, HTTP handlers, and `RequireAuth` middleware. |
| `frontend/src/core/http.ts` | Shared `request()` helper with `credentials: "include"`, `X-CSRF-Protection`, and write methods. |
| `frontend/src/modules/auth/`, `plugs/auth/`, `app/` | Pure HeroUI auth forms/settings, `AuthProvider`, `ProtectedRoute`, `/login`, `/register`, `/account`, and `AppShell` navigation. |
| Tests & Records | Go unit/integration tests, Vitest tests, Playwright E2E + `axe-core`, [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-5/` records. |

## Change Inventory

```text
.
├── backend/
│   ├── M  .env.example, go.mod, go.sum
│   ├── migrations/
│   │   └── A  000002_auth_schema.down.sql, 000002_auth_schema.up.sql
│   ├── internal/
│   │   ├── app/
│   │   │   ├── M  middleware.go, router.go
│   │   │   └── tests/
│   │   │       └── M  router_test.go
│   │   ├── core/
│   │   │   ├── M  config.go, security.go
│   │   │   └── tests/
│   │   │       └── M  config_test.go, security_test.go
│   │   ├── modules/
│   │   │   └── auth/
│   │   │       ├── A  commands.go, errors.go, ports.go, queries.go, types.go
│   │   │       └── tests/
│   │   │           └── A  auth_test.go
│   │   └── plugs/
│   │       └── auth/
│   │           ├── A  handler.go, plug.go, repository.go
│   │           └── tests/
│   │               └── A  handler_test.go
│   └── tests/
│       └── A  auth_integration_test.go
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-5/
│           └── A  plan.md, progress.md
└── frontend/
    ├── src/
    │   ├── app/
    │   │   ├── M  providers.tsx
    │   │   ├── account/
    │   │   │   └── A  page.tsx
    │   │   ├── login/
    │   │   │   └── A  page.tsx
    │   │   └── register/
    │   │       └── A  page.tsx
    │   ├── core/
    │   │   ├── M  http.ts
    │   │   ├── ui/
    │   │   │   └── M  shell.tsx
    │   │   └── tests/
    │   │       └── M  http.test.ts
    │   ├── modules/
    │   │   └── auth/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── components/
    │   │       │   └── A  AccountSettings.tsx, LoginForm.tsx, RegisterForm.tsx
    │   │       └── tests/
    │   │           └── A  auth.test.tsx, schema.test.ts
    │   └── plugs/
    │       └── auth/
    │           ├── A  commands.ts, index.tsx, queries.ts
    │           └── tests/
    │               └── A  auth_plug.test.tsx
    └── tests/
        ├── A  auth.spec.ts
        └── M  health.spec.ts
```

## Execution and Acceptance

1. Create `CRM-5/authentication-account-management` from `main`, establish `CRM-5/plan.md` and `CRM-5/progress.md`, and register `CRM-5` on `board.md` as `In Progress`.
2. Implement `000002_auth_schema` SQL migration, Argon2id/session/rate-limit primitives in `core/`, and CSRF/CORS middleware in `app/`.
3. Implement `modules/auth/` and `plugs/auth/` in Go and verify with `gofmt`, `go vet`, `go mod verify`, `go test -race -cover ./...`, and `go build` against PostgreSQL 17.
4. Implement frontend `core/http.ts` updates, `modules/auth/`, `plugs/auth/`, `/login`, `/register`, `/account`, and `AppShell` navigation, and verify with `pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, and `pnpm build`.
5. Verify full-stack authentication E2E flows and `axe-core` accessibility with Playwright against PostgreSQL + Go backend + static frontend, then tear down Docker cleanly (`down -v`).
6. Update `docs/foundation/development.md`, record closure in `CRM-5/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
