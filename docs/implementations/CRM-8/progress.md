# CRM-8 — Progress

## Approval

The Project Owner approved the CRM-8 audit logging and transactional outbox plan ("Yes, implement this plan") on 2026-12-04, authorizing branch execution on `CRM-8/audit-outbox`, verification, and pull request preparation.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Created `CRM-8/audit-outbox` from `main` (`a9b2d80`) and registered `CRM-8` on [board.md](../board.md) as `In Progress`. |
| Migration, core audit contract & RBAC | Added `000003_audit_outbox.{up,down}.sql` (`activity_events` + `event_outbox`), `core/audit.go` (standardized event contract, `AuditRecorder`, timing helpers, sanitization), and `core/rbac.go` (`PermAuditRead`, `RequirePermissionWithAudit`). |
| Audit module, plug & instrumentation | Implemented `modules/audit/`, `plugs/audit/` (`RecordInTx`, `RecordStandalone`, tenant-isolated `GET /api/v1/workspaces/current/audit`), instrumented `auth`, `workspaces`, and `memberships` for atomic mutation + outbox persistence and standalone failure/denial capture, and wired request timing + `AuditRecorder` in `app/`. |
| Frontend audit UI & route | Implemented `modules/audit/` (`AuditFilters`, `AuditTable`, Zod schemas, Vitest tests), `plugs/audit/` (`AuditPanel`, query helper, Vitest tests), `/workspaces/audit`, and the `Audit log` navigation item in `providers.tsx`. |
| Update foundation documentation | Updated [development.md](../../foundation/development.md) to reflect CRM-8. |

## Verification

| Check | Evidence |
| --- | --- |
| Go migrations, quality & build | `go run ./cmd/migrate up/down/up` verified `000003_audit_outbox` cleanly; `gofmt -l .` (clean), `go vet ./...` (pass), `go mod verify` (all modules verified), `go build ./cmd/api ./cmd/migrate` (pass). |
| Go unit & integration tests | `go test -race -cover ./...` with live PostgreSQL 17 (`DATABASE_URL` set): all packages with tests passed (`app/tests`, `core/tests`, `modules/audit/tests`, `modules/auth/tests`, `modules/health/tests`, `modules/memberships/tests`, `modules/workspaces/tests`, `plugs/audit/tests`, `plugs/auth/tests`, `plugs/health/tests`, `plugs/memberships/tests`, `plugs/workspaces/tests`, and `backend/tests`), verifying atomic mutation + audit + outbox persistence, rollback atomicity, standalone failure/denial recording, zero sensitive data leakage, and tenant isolation/filtering/pagination. |
| Frontend quality & security | `pnpm lint` (`biome check .`, 94 files checked, 0 errors), `pnpm typecheck` (`tsc --noEmit`, 0 errors), `pnpm audit --audit-level=high` (0 known vulnerabilities). |
| Frontend unit & build | `pnpm test` (22 test files, 49 tests passed in Vitest), `NEXT_PUBLIC_API_BASE_URL=http://127.0.0.1:8080 pnpm build` (static export for `/`, `/account`, `/login`, `/register`, `/workspaces`, `/workspaces/audit`, `/workspaces/members`, `/workspaces/settings`). |
| Full-stack E2E & accessibility | `CI=true pnpm test:e2e` against live PostgreSQL + Go backend (`AUTH_RATE_LIMIT=100` for test throughput) and static frontend (`out/`): all 6 Playwright tests passed (health light/dark, mobile drawer, full auth lifecycle, workspace creation/switching/settings, membership/RBAC lifecycle, and audit log filtering/display), with 0 `axe-core` violations. |
| Cleanup & Git hygiene | Temporary PostgreSQL container torn down (`down -v`); `git diff --check origin/main...HEAD` passed with 0 whitespace errors. |

## Closure

- **Result:** `PASS`
- **Branch:** `CRM-8/audit-outbox`
- **Latest Verified Application Commit:** `2a2010b` (`feat(audit): add Next.js audit module, plug, route, and E2E tests`)
- **Status:** Closed on [board.md](../board.md) as `Done` and pushed to `origin/CRM-8/audit-outbox`. Ready for Project Owner pull request review and acceptance.
