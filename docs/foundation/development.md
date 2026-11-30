# Development

## Current Checkout

CRM-1 establishes the minimal application foundation following the [architecture specification](architecture.md):

- **Backend (`backend/`):** Go HTTP API (`net/http`, `log/slog`, `GET /api/v1/health`) with `app/`, `core/`, `plugs/`, and `modules/` layers.
- **Frontend (`frontend/`):** Static, client-only Next.js application (`output: 'export'`) with TypeScript, Zod, Tailwind CSS, HeroUI, Biome, Vitest, and Playwright.
- **Tooling & CI:** Root [`.editorconfig`](../../.editorconfig) and [CI workflow](../../.github/workflows/ci.yml). Database integrations, authentication, and CRM business features are reserved for subsequent implementations.

## Local Setup and Running

Prerequisites: Go `1.25+`, Node.js `22+`, and pnpm `12+`.

1. **Environment files:** Copy [`backend/.env.example`](../../backend/.env.example) to `backend/.env` (if customizing locally) and [`frontend/.env.example`](../../frontend/.env.example) to `frontend/.env.local`.
2. **Backend:**

   ```sh
   cd backend
   go run ./cmd/api
   ```

   Defaults to `:8080` and allows `http://localhost:3000` via `ALLOWED_ORIGINS`.

3. **Frontend:**

   ```sh
   cd frontend
   pnpm install
   pnpm dev
   ```

   Opens at `http://localhost:3000` and verifies connectivity against `/api/v1/health`.

## Verification Commands

| Scope | Commands |
| --- | --- |
| Backend (`backend/`) | `test -z "$(gofmt -l .)"`, `go vet ./...`, `go mod verify`, `go test -race -cover ./...`, `go build ./cmd/api` |
| Frontend (`frontend/`) | `pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build` |
| Full-stack E2E (`frontend/`) | With the Go backend running on `:8080` and `frontend/out/` built: `pnpm test:e2e` |
| Git hygiene (repo root) | `git status --short`, `git diff --check`, `git diff --check origin/main...HEAD` |

## Environment and Configuration

Frontend public settings (`NEXT_PUBLIC_*`) are read at build time; private configuration and future service credentials belong exclusively in the Go backend. See [Global Configuration](architecture.md#global-configuration) and [Managed Services and Environment Isolation](architecture.md#managed-services-and-environment-isolation) for shared formatting and future resource isolation rules.

## Engineering Standards

| Topic | Frontend | Backend |
| --- | --- | --- |
| Coding standards and quality checks | [Frontend code quality](architecture.md#frontend-code-quality) | [Backend code quality](architecture.md#backend-code-quality) |
| Test tools and placement | [Frontend testing](architecture.md#frontend-testing) | [Backend testing](architecture.md#backend-testing) |
| Build and delivery workflow | [Frontend CI/CD](architecture.md#frontend-cicd) | [Backend CI/CD](architecture.md#backend-cicd) |
