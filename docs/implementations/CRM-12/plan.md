# CRM-12 — Kafka Event Publishing

## Scope and Dependencies

Implement reliable at-least-once Apache Kafka event publishing from the existing `event_outbox` table established in CRM-8 on branch `CRM-12/kafka-outbox`, preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture and keeping Kafka integration completely independent of CRM business modules and `cmd/api`. Execution requires Project Owner approval, Go `1.25+`, PostgreSQL 17, and Apache Kafka 3.9 (`apache/kafka:3.9.0` KRaft in `compose.yaml`).

CRM-12 is strictly scoped to:
- Integrating Apache Kafka via lightweight pure-Go `github.com/twmb/franz-go` (`pkg/kgo`, `pkg/kadm`).
- Establishing the `saas_events` topic with `3` partitions (`EnsureTopic`), using `tenant_id` as the Kafka partition key (`partition_key` fallback `"global"` when `tenant_id` is null for pre-tenant auth events), and aligning `core.OutboxTopicActivityEvents` to `"saas_events"`.
- Publishing pending rows from `event_outbox` preserving the unmodified CRM-8 `ActivityEvent` JSON payload contract and `event_id` across retries for downstream deduplication.
- Attaching header `source=REAL` (plus `event_id=<uuid>`) on every produced Kafka record.
- Implementing an independent outbox worker binary at `backend/cmd/outbox/` backed by:
  - Pure Go outbox module (`backend/internal/modules/outbox/`) with stdlib-only types, ports, capped exponential backoff, lease-based concurrency/recovery orchestration, health status snapshot, and graceful shutdown.
  - PostgreSQL + Kafka plug (`backend/internal/plugs/outbox/`) with `FOR UPDATE SKIP LOCKED` lease claiming (`next_attempt_at`), atomic status transitions (`PENDING` -> `PUBLISHED` or retry backoff / terminal `FAILED`), `franz-go` synchronous ISR-acked publishing, structured `slog` logging, and lightweight HTTP health endpoints (`/health/live`, `/health/ready`).
- Configuring Kafka and outbox worker settings via environment variables (`LoadOutboxConfig()`, `backend/.env.example`).
- Verifying topic creation (`3` partitions), `tenant_id` partition keying, `source=REAL` headers, retry/backoff & `FAILED` terminal transition, concurrent `SKIP LOCKED` claims, lease recovery, graceful shutdown, and end-to-end API -> PostgreSQL -> Outbox -> Kafka consumption via unit and live PostgreSQL+Kafka integration tests.
- Updating [development.md](../../foundation/development.md) and CRM-12 tracking records.
- Excluded: schema changes to `event_outbox` or `activity_events`, synthetic event generation, Kafka consumers in app code, Spark processing, data lake pipelines, and BI dashboards.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `backend/go.mod`, `go.sum` | Add pure-Go `github.com/twmb/franz-go` Kafka client dependency. |
| `backend/internal/core/{audit.go,config.go}` & `backend/.env.example` | Align `OutboxTopicActivityEvents = "saas_events"` and add `OutboxConfig` + `LoadOutboxConfig()`. |
| `backend/internal/modules/outbox/` | Stdlib-only domain types, ports, exponential backoff, concurrent-safe worker loop, and unit tests. |
| `backend/internal/plugs/outbox/` | PostgreSQL `FOR UPDATE SKIP LOCKED` outbox store, `franz-go` Kafka publisher + 3-partition `saas_events` initializer, `/health/live` & `/health/ready` handler, and unit tests. |
| `backend/cmd/outbox/main.go` | Independent outbox publisher service with signal handling and graceful shutdown. |
| `backend/tests/outbox_integration_test.go` | Live PostgreSQL 17 + Apache Kafka integration tests verifying end-to-end publishing, headers, partitioning, retries, recovery, and shutdown. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-12/{plan,progress}.md`. |

## Change Inventory

```text
.
├── backend/
│   ├── M  .env.example, go.mod, go.sum
│   ├── cmd/
│   │   └── outbox/
│   │       └── A  main.go
│   ├── internal/
│   │   ├── core/
│   │   │   ├── M  audit.go, config.go
│   │   │   └── tests/
│   │   │       └── M  config_test.go
│   │   ├── modules/
│   │   │   └── outbox/
│   │   │       ├── A  backoff.go, health.go, ports.go, types.go, worker.go
│   │   │       └── tests/
│   │   │           └── A  worker_test.go
│   │   └── plugs/
│   │       └── outbox/
│   │           ├── A  health.go, publisher.go, repository.go
│   │           └── tests/
│   │               └── A  publisher_test.go
│   └── tests/
│       └── A  outbox_integration_test.go
└── docs/
    ├── foundation/
    │   └── M  development.md
    └── implementations/
        ├── M  board.md
        └── CRM-12/
            └── A  plan.md, progress.md
```

## Execution and Acceptance

1. Create `CRM-12/kafka-outbox` from `main`, establish `CRM-12/plan.md` and `CRM-12/progress.md`, and mark `CRM-12` as `In Progress` on `board.md`.
2. Add `franz-go` dependency, align `OutboxTopicActivityEvents` to `"saas_events"`, add `OutboxConfig` + `LoadOutboxConfig()` and `backend/.env.example` vars.
3. Implement `modules/outbox/`, `plugs/outbox/`, `cmd/outbox/main.go`, and unit + live PostgreSQL/Kafka integration tests.
4. Start PostgreSQL 17 and Apache Kafka from `compose.yaml`, verify `gofmt`, `go vet ./...`, `go mod verify`, `go test -race -cover ./...` with live DB+Kafka, `go build ./cmd/api ./cmd/migrate ./cmd/outbox`, and verify `/health/ready`, then tear down Docker (`down -v`).
5. Update `docs/foundation/development.md`, close `CRM-12/progress.md` (`PASS`) and `board.md` (`Done`), verify `git diff --check origin/main...HEAD`, push cleanly, and stop for Owner review.
