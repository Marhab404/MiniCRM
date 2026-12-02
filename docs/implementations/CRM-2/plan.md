# CRM-2 — Infrastructure Setup

## Scope and Dependencies

Establish the initial containerized infrastructure for MiniCRM on `CRM-2/infrastructure-setup` using Docker Compose. Execution requires Project Owner approval, Docker, and Docker Compose.

CRM-2 is strictly scoped to minimal, reproducible infrastructure:
- PostgreSQL, Apache Kafka (KRaft mode), Apache Spark (Master + Worker), MinIO (+ idempotent bucket init), and JupyterLab.
- Dedicated bridge network (`minicrm-net`), persistent named volumes, service health checks, and parameterized environment variables.
- Update [development.md](../../foundation/development.md) with local infrastructure setup and verification instructions.
- Excluded: database schemas, authentication, CRM features, and Big Data processing jobs.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `compose.yaml` | Defines PostgreSQL, Kafka, Spark Master/Worker, MinIO (+ `minio-init`), and JupyterLab with health checks, persistent volumes, and `minicrm-net`. |
| `.env.example` | Documents all configurable ports, credentials, bucket names, and tokens with safe local defaults. |
| `infra/notebooks/.gitkeep` | Tracks the local notebook workspace directory mounted into JupyterLab. |
| `.gitignore` | Ignores `.ipynb_checkpoints/`. |
| `docs/foundation/development.md` | Documents infrastructure prerequisites, startup, and verification commands. |
| `docs/implementations/board.md`, `CRM-2/plan.md`, `CRM-2/progress.md` | Official CRM-2 tracking and verification records. |

## Change Inventory

```text
.
├── A  .env.example, compose.yaml
├── M  .gitignore
├── U  .editorconfig, AGENTS.md, GUIDE.md, README.md
├── infra/
│   └── notebooks/
│       └── A  .gitkeep
└── docs/
    ├── foundation/
    │   ├── M  development.md
    │   └── U  architecture.md, production.md
    └── implementations/
        ├── M  board.md
        ├── U  rules.md
        ├── CRM-0/
        │   └── U  plan.md, progress.md
        ├── CRM-1/
        │   └── U  plan.md, progress.md
        └── CRM-2/
            └── A  plan.md, progress.md
```

## Execution and Acceptance

1. Create `CRM-2/infrastructure-setup` from `main`, establish `CRM-2/plan.md` and `CRM-2/progress.md`, and register `CRM-2` on `board.md` as `In Progress`.
2. Add `.env.example`, `compose.yaml`, `infra/notebooks/.gitkeep`, and update `.gitignore`.
3. Validate `compose.yaml` with `docker compose --env-file .env.example config -q`, start the stack, and verify all services reach healthy state and pass connectivity checks (PostgreSQL, Kafka, Spark, MinIO, JupyterLab), then tear down cleanly (`down -v`).
4. Update `docs/foundation/development.md`.
5. Record verification evidence and closure in `CRM-2/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
