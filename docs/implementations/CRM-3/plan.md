# CRM-3 — Database Foundation Setup

## Scope and Dependencies

Establish the PostgreSQL database foundation for MiniCRM on `CRM-3/database-foundation-setup` using `github.com/jackc/pgx/v5` (`pgxpool`), versioned SQL migrations, and database health checks. Execution requires Project Owner approval, Go `1.25+`, and PostgreSQL 17 (via Docker Compose or CI service container).

CRM-3 is strictly scoped to:
- PostgreSQL connection pooling, transaction management (`WithTx`), and health check (`Ping`) in `backend/internal/core/database.go`.
- Versioned SQL migrations (`backend/migrations/000001_initial_schema.{up,down}.sql`) using the supplied `schema.sql` (`users`, `tenants`, and `memberships` tables and their relationships) plus `schema_migrations` tracking.
- Migration CLI (`backend/cmd/migrate/main.go`) and API startup/shutdown pool integration (`backend/cmd/api/main.go`).
- Database health verification via `GET /api/v1/health` (`modules/health`, `plugs/health`, `app/router.go`).
- Update [development.md](../../foundation/development.md) and `.github/workflows/ci.yml`.
- Excluded: additional tables, views, triggers, stored procedures, authentication logic, CRM features, and Big Data processing.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/migrations/` | Versioned `000001_initial_schema.up.sql` / `.down.sql` and `embed.FS` package. |
| `backend/internal/core/database.go` | `pgxpool.Pool` initialization, `Ping`, `WithTx`, and versioned SQL migration runner (`MigrateUp`, `MigrateDown`, `MigrationStatus`). |
| `backend/internal/core/config.go` | `DATABASE_URL` and pool/timeout settings with startup validation. |
| `backend/cmd/migrate/main.go` | CLI entrypoint (`up`, `down`, `status`) for migrations. |
| `backend/cmd/api/main.go` | Initializes and closes `pgxpool.Pool`, passing it to `app.NewRouter`. |
| `backend/internal/modules/health/`, `plugs/health/`, `app/` | `DBPinger` port and `GET /api/v1/health` database check (`200 OK` / `503 Service Unavailable`). |
| `backend/tests/database_integration_test.go` | Verifies connectivity, migration idempotency, constraints (`UNIQUE`, `CHECK`, FK, composite PK), and `WithTx` commit/rollback. |
| `.github/workflows/ci.yml`, `docs/foundation/development.md`, `CRM-3/` records | CI PostgreSQL service, updated dev guide, and CRM-3 tracking records. |

## Change Inventory

```text
.
├── .github/
│   └── workflows/
│       └── M  ci.yml
├── backend/
│   ├── M  .env.example, go.mod
│   ├── A  go.sum
│   ├── cmd/
│   │   ├── api/
│   │   │   └── M  main.go
│   │   └── migrate/
│   │       └── A  main.go
│   ├── migrations/
│   │   └── A  000001_initial_schema.down.sql, 000001_initial_schema.up.sql, migrations.go
│   ├── internal/
│   │   ├── app/
│   │   │   ├── M  router.go
│   │   │   └── tests/
│   │   │       └── M  router_test.go
│   │   ├── core/
│   │   │   ├── A  database.go
│   │   │   ├── M  config.go
│   │   │   └── tests/
│   │   │       ├── A  database_test.go
│   │   │       └── M  config_test.go
│   │   ├── modules/
│   │   │   └── health/
│   │   │       ├── A  ports.go
│   │   │       ├── M  queries.go
│   │   │       └── tests/
│   │   │           └── M  queries_test.go
│   │   └── plugs/
│   │       └── health/
│   │           ├── M  handler.go, plug.go
│   │           └── tests/
│   │               └── M  handler_test.go
│   └── tests/
│       ├── A  database_integration_test.go
│       └── M  api_test.go
└── docs/
    ├── foundation/
    │   └── M  development.md
    └── implementations/
        ├── M  board.md
        └── CRM-3/
            └── A  plan.md, progress.md
```

## Execution and Acceptance

1. Create `CRM-3/database-foundation-setup` from `main`, establish `CRM-3/plan.md` and `CRM-3/progress.md`, and register `CRM-3` on `board.md` as `In Progress`.
2. Add `github.com/jackc/pgx/v5` to `backend/go.mod`, implement `migrations/`, `core/database.go`, `core/config.go`, and `cmd/migrate/main.go`.
3. Update `modules/health/`, `plugs/health/`, `app/router.go`, `cmd/api/main.go`, and `backend/.env.example`.
4. Update `.github/workflows/ci.yml` and verify against live PostgreSQL (`docker compose --env-file .env.example up -d postgres`): `migrate up` idempotency, `gofmt`, `go vet`, `go mod verify`, `go test -race -cover ./...`, `go build`, and `GET /api/v1/health` (`200` / `503`), then `down -v`.
5. Update `docs/foundation/development.md`, record closure in `CRM-3/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
