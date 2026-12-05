# CRM-12 — Progress

## Approval

The Project Owner approved the CRM-12 Kafka event publishing plan ("Yes, implement this plan") on 2026-12-05, authorizing branch execution on `CRM-12/kafka-outbox`, verification against live PostgreSQL + Apache Kafka, and pull request preparation.

## Execution History

| Task | Result |
| --- | --- |
| Create branch and register `In Progress` | Created `CRM-12/kafka-outbox` from `main` (`ff7f16f`) and registered `CRM-12` on [board.md](../board.md) as `In Progress`. |
| Kafka dependency, topic alignment & config | Added `github.com/twmb/franz-go` (`pkg/kgo`, `pkg/kadm`), aligned `core.OutboxTopicActivityEvents` to `"saas_events"`, added `OutboxConfig` + `LoadOutboxConfig()` in [config.go](../../../backend/internal/core/config.go), updated [config_test.go](../../../backend/internal/core/tests/config_test.go) and [backend/.env.example](../../../backend/.env.example). |
| Outbox module, PostgreSQL+Kafka plug & worker | Implemented stdlib-only `internal/modules/outbox/` (types, ports, capped exponential backoff, lease-based partition-key-ordered worker, health telemetry), `internal/plugs/outbox/` (`FOR UPDATE SKIP LOCKED` lease repository, `franz-go` ISR-acked publisher with 3-partition `saas_events` initializer and `source=REAL` header, `/health/live` & `/health/ready`), `cmd/outbox/main.go`, and unit + live PostgreSQL/Kafka integration tests. |
| Port conflict fix & foundation docs | Adjusted default `OUTBOX_HEALTH_ADDR` from `:8081` to `:8085` to avoid colliding with Spark Master Web UI (`:8081`), and updated [development.md](../../foundation/development.md). |

## Verification

| Check | Evidence |
| --- | --- |
| Go formatting, vet & builds | `gofmt -l .` (clean), `go vet ./...` (pass), `go mod verify` (all modules verified), `go build ./cmd/api ./cmd/migrate ./cmd/outbox` and standalone `go build -o outbox ./cmd/outbox` (pass). |
| Go unit & live Postgres+Kafka tests | `go test -race -cover ./...` with `DATABASE_URL` and `KAFKA_BROKERS=localhost:9094` passed across all packages (`app/tests`, `core/tests`, `modules/{...,outbox}/tests`, `plugs/{...,outbox}/tests`, and `backend/tests`), verifying 3-partition `saas_events` creation, `tenant_id` partition key, `source=REAL` + `event_id` headers, unmodified `ActivityEvent` payload without sensitive leaks, transient error retries preserving `event_id`, `FAILED` terminal state, `FOR UPDATE SKIP LOCKED` concurrency, lease expiration recovery, and clean shutdown. |
| Standalone worker health & `SIGTERM` | Started `./outbox` against live PostgreSQL + Kafka; verified `GET :8085/health/live` (`200 OK`) and `GET :8085/health/ready` (`200 OK`, `postgres: "up"`, `kafka: "up"`), and clean `SIGTERM` graceful shutdown. |
| Git hygiene | `git diff --check origin/main...HEAD` passed with 0 whitespace errors. |

## Closure

- **Result:** `PASS`
- **Branch:** `CRM-12/kafka-outbox`
- **Latest Verified Application Commit:** `7db5901` (`feat(outbox): add Kafka event publisher, worker, health endpoints, and tests`)
- **Status:** Closed on [board.md](../board.md) as `Done` and pushed to `origin/CRM-12/kafka-outbox`. Ready for Project Owner pull request review and acceptance.
