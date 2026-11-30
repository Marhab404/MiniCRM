# CRM-1 — Application Foundation Setup

## Scope and Dependencies

Establish the initial application foundation for MiniCRM on `CRM-1/application-foundation-setup`, following the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture defined in [architecture.md](../../foundation/architecture.md). Execution requires Project Owner approval, Node.js, pnpm, and Go toolchains.

CRM-1 is strictly scoped to the minimal foundation:
- Static, client-only Next.js frontend (`output: 'export'`) with TypeScript, Zod, Tailwind CSS, HeroUI, and a centralized design system.
- Authoritative Go backend using standard library `net/http`, `log/slog`, `context`, and `errors`.
- `app/`, `core/`, `plugs/`, and `modules/` layers in both frontend and backend.
- Development tooling, environment variable examples, unit/integration/E2E testing, and GitHub Actions CI.
- End-to-end frontend-to-backend verification via a read-only `health` module/plug (`GET /api/v1/health`).
- Excluded: database integrations, authentication, CRM business features, and Big Data infrastructure.

## Deliverables

| Area | Deliverable |
| --- | --- |
| Root & CI | `.editorconfig`, updated `.gitignore`, and `.github/workflows/ci.yml` for frontend and backend checks. |
| Go Backend (`backend/`) | `go.mod`, `.env.example`, `cmd/api/main.go`, `internal/core/` (`config`, `observability`, `httpx`, `security`), `internal/modules/health/`, `internal/plugs/health/`, `internal/app/` (`middleware`, `router`), and layer/API tests. |
| Next.js Frontend (`frontend/`) | `package.json`, `next.config.ts` (`output: 'export'`), `tsconfig.json`, `biome.json`, `vitest.config.ts`, `playwright.config.ts`, `.env.example`, `src/core/` (`config`, `errors`, `http`), `src/modules/health/`, `src/plugs/health/`, `src/app/` (HeroUI + Tailwind + centralized design tokens), and unit/component/E2E tests. |
| Records | `docs/implementations/board.md`, `CRM-1/plan.md`, and `CRM-1/progress.md`. |

## Change Inventory

```text
.
├── A  .editorconfig
├── M  .gitignore
├── U  AGENTS.md, GUIDE.md, README.md
├── .github/
│   └── workflows/
│       └── A  ci.yml
├── backend/
│   ├── A  .env.example, go.mod
│   ├── cmd/
│   │   └── api/
│   │       └── A  main.go
│   ├── internal/
│   │   ├── app/
│   │   │   ├── A  middleware.go, router.go
│   │   │   └── tests/
│   │   │       └── A  router_test.go
│   │   ├── core/
│   │   │   ├── A  config.go, httpx.go, observability.go, security.go
│   │   │   └── tests/
│   │   │       └── A  config_test.go, httpx_test.go, security_test.go
│   │   ├── modules/
│   │   │   └── health/
│   │   │       ├── A  queries.go, types.go
│   │   │       └── tests/
│   │   │           └── A  queries_test.go
│   │   └── plugs/
│   │       └── health/
│   │           ├── A  handler.go, plug.go
│   │           └── tests/
│   │               └── A  handler_test.go
│   └── tests/
│       └── A  api_test.go
├── docs/
│   ├── foundation/
│   │   └── U  architecture.md, development.md, production.md
│   └── implementations/
│       ├── M  board.md
│       ├── U  rules.md
│       ├── CRM-0/
│       │   └── U  plan.md, progress.md
│       └── CRM-1/
│           └── A  plan.md, progress.md
└── frontend/
    ├── A  .env.example, biome.json, next.config.ts, package.json, playwright.config.ts, pnpm-lock.yaml, tsconfig.json, vitest.config.ts
    ├── src/
    │   ├── app/
    │   │   ├── A  globals.css, layout.tsx, page.tsx, providers.tsx
    │   │   └── tests/
    │   │       └── A  page.test.tsx
    │   ├── core/
    │   │   ├── A  config.ts, errors.ts, http.ts
    │   │   └── tests/
    │   │       └── A  config.test.ts, http.test.ts
    │   ├── modules/
    │   │   └── health/
    │   │       ├── A  index.ts, schema.ts, types.ts
    │   │       ├── components/
    │   │       │   └── A  HealthStatus.tsx
    │   │       └── tests/
    │   │           └── A  HealthStatus.test.tsx, schema.test.ts
    │   └── plugs/
    │       └── health/
    │           ├── A  index.ts, queries.ts
    │           └── tests/
    │               └── A  queries.test.ts
    └── tests/
        └── A  health.spec.ts
```

## Execution and Acceptance

1. Create `CRM-1/application-foundation-setup` from `main`, establish `CRM-1/plan.md` and `CRM-1/progress.md`, and register `CRM-1` on `board.md` as `In Progress`.
2. Add root `.editorconfig` and update `.gitignore`.
3. Implement the Go backend foundation and verify with `gofmt`, `go vet ./...`, `go mod verify`, `go test -race -cover ./...`, and `go build ./cmd/api`.
4. Implement the Next.js frontend foundation (static export, HeroUI, Tailwind CSS, design tokens, `core/`, `modules/health/`, `plugs/health/`, `app/`) and verify with Biome, `tsc --noEmit`, Vitest, and `next build`.
5. Add `.github/workflows/ci.yml` and run Playwright (+ axe-core) end-to-end verification against the live Go backend and built static frontend.
6. Record verification evidence and closure in `CRM-1/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Project Owner review.
