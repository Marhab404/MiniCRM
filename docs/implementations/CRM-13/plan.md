# CRM-13 — Generic SaaS Event Producer & Synthetic Dataset Generation

## Scope and Dependencies

Implement a standalone, configurable Python synthetic SaaS event producer and historical dataset generator under `bigdata/producer/` on branch `CRM-13/synthetic-producer`, keeping it independent of the Next.js frontend and Go backend while strictly conforming to the standardized CRM-8 `ActivityEvent` contract and targeting the existing `saas_events` Kafka topic. Execution requires Project Owner approval, Python `3.9+`, `kafka-python-ng`, `pytest` (for tests), and Apache Kafka (`localhost:9094`).

CRM-13 is strictly scoped to:
- Generic Python producer package (`bigdata/producer/`) using pure-Python `kafka-python-ng` for Apache Kafka 3.9 compatibility without native C compiler requirements.
- Reference tenant catalog generator producing `200` synthetic tenants (`tenants.jsonl`) with `tenant_id`, `tenant_code`, `sector`, `plan`, `monthly_price_usd`, and `max_seats`.
- Historical batch JSON Lines dataset generator producing `>= 50,000` events (`historical_events.jsonl`) plus `manifest.json` under `bigdata/datasets/` (gitignored artifacts with `.gitkeep` tracked), with configurable seed (`PRODUCER_SEED=42`) ensuring byte-for-byte reproducibility.
- Strict preservation of the standardized 11-field `ActivityEvent` JSON contract (`event_id`, `tenant_id`, `user_id`, `role_id`, `resource_id`, `resource_type`, `action`, `status`, `error_code`, `duration_ms`, `event_time` UTC ISO-8601) with realistic SaaS role, resource, action, status (`SUCCESS`/`FAILURE`/`DENIED`), error code, and latency distributions.
- Configurable late events (`5%`, `PRODUCER_LATE_RATE=0.05` shifting event_time into the past) and duplicate events (`2%`, `PRODUCER_DUPLICATE_RATE=0.02` re-emitting identical `event_id` payloads) for streaming validation.
- Continuous Kafka stream publishing (`stream` CLI mode) to `saas_events` at configurable `20` events/sec (`PRODUCER_RATE_EPS=20`), using `tenant_id` as Kafka partition key and attaching `source=SIMULATED` header to isolate synthetic traffic from `source=REAL` Go outbox events, with `SIGINT`/`SIGTERM` graceful shutdown.
- Verification via `pytest` unit tests and live Apache Kafka (`minicrm-kafka`) integration tests, plus updated [development.md](../../foundation/development.md).
- Excluded: PostgreSQL persistence of synthetic data, Spark RDD/DataFrame/Streaming jobs, MinIO/Delta/Parquet data lake writes, graph analytics, and BI dashboards.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `.gitignore`, `bigdata/datasets/.gitkeep` | Ignore local Python virtualenv/caches and generated `*.jsonl`/`*.json` artifacts while preserving directory structure. |
| `bigdata/producer/{requirements*.txt,.env.example}` | Isolated dependency specs (`kafka-python-ng`, `pytest`) and runtime env configuration. |
| `bigdata/producer/{config,models,generator,batch,kafka_stream,main}.py` | Standalone configurable SaaS tenant/event generator, batch JSONL exporter, rate-paced Kafka producer (`source=SIMULATED`, key=`tenant_id`), and CLI. |
| `bigdata/producer/tests/` | Unit and Kafka tests covering schema compliance, 200-tenant generation, 50,000-event batch generation, seed reproducibility, late/duplicate rates, headers, partitioning, and shutdown. |
| Docs & Tracking | Updated [development.md](../../foundation/development.md), [board.md](../board.md), and `CRM-13/{plan,progress}.md`. |

## Change Inventory

```text
.
├── .gitignore
├── bigdata/
│   ├── datasets/
│   │   └── A  .gitkeep
│   └── producer/
│       ├── A  .env.example, __init__.py, batch.py, config.py, generator.py, kafka_stream.py, main.py, models.py, requirements-dev.txt, requirements.txt
│       └── tests/
│           └── A  test_generator.py, test_stream.py
└── docs/
    ├── foundation/
    │   └── M  development.md
    └── implementations/
        ├── M  board.md
        └── CRM-13/
            └── A  plan.md, progress.md
```

## Execution and Acceptance

1. Create `CRM-13/synthetic-producer` from `main`, register `CRM-13` as `In Progress` on `board.md`, and push initial `CRM-13/` tracking docs.
2. Update `.gitignore`, create `bigdata/datasets/.gitkeep`, and configure `bigdata/producer/` requirements and `.env.example`.
3. Implement `config.py`, `models.py`, `generator.py`, `batch.py`, `kafka_stream.py`, `main.py`, and unit/integration tests.
4. Create isolated `bigdata/producer/.venv`, run `pytest`, execute `batch` (200 tenants + 50,000 JSONL events), and run `stream` against live `minicrm-kafka` verifying `saas_events` records (`key == tenant_id`, header `source=SIMULATED`, exact `ActivityEvent` contract, late timestamps, duplicate `event_id` preservation).
5. Update `docs/foundation/development.md`, record `PASS` closure in `CRM-13/progress.md` and `board.md`, verify `git diff --check origin/main...HEAD`, push cleanly, and stop for Owner review.
