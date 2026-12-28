# MiniCRM

MiniCRM is an independent, multi-tenant SaaS Customer Relationship Management (CRM) platform paired with an end-to-end Lambda/Lakehouse Big Data analytics ecosystem. The application preserves strict tenant isolation across transactional CRM workflows, Kafka event streaming, Apache Spark batch/streaming/graph processing, MinIO Bronze/Silver/Gold Delta Lake storage, PostgreSQL analytics snapshots, and interactive Next.js dashboards.

## Architecture Overview

MiniCRM follows the **Core + Plug-and-Play Modules + Lightweight CQRS** architectural paradigm:

- **Go Backend (`backend/`, Go `1.26.0`):** Single authoritative HTTP API (`cmd/api`), SQL migration runner (`cmd/migrate`), and transactional Kafka outbox publisher (`cmd/outbox`). Domain rules live in isolated modules (`internal/modules/*`), while PostgreSQL/HTTP/Kafka adapters live in plugs (`internal/plugs/*`).
- **Next.js Client (`frontend/`, Next.js `16`, React `19`, HeroUI `3.2.8`):** Strictly client-side static export communicating exclusively with the Go REST API, providing Authentication, Multi-Tenant Workspaces, RBAC (`ADMIN`, `MANAGER`, `MEMBER`), Audit History, Companies, Contacts, Sales Deals (List & Kanban), and Analytics Dashboards (`/analytics`).
- **Big Data & Lakehouse Pipeline (`bigdata/`):**
  - **Synthetic Event Producer (`bigdata/producer/`):** Deterministic 200-tenant / 50,000-event batch generator and live Kafka publisher (`source=SIMULATED`).
  - **Spark Batch (`bigdata/batch/`):** PySpark RDD deduplication/join pipeline (`rdd_job.py`) and Spark SQL / DataFrames analytics (`sql_analytics.py`, `explain(True)`, UDF vs. Catalyst benchmarks, Parquet export).
  - **Structured Streaming & Delta Lake (`bigdata/streaming/`):** Kafka -> Bronze JSON (`pipeline.py`), Bronze -> Silver + Quarantine Parquet (`bronze_to_silver.py`), Silver -> Gold Delta Lake (`kpi_tumbling_10m`, `kpi_sliding_10m_5m`, `kpi_session_5m` in `gold_aggregations.py`), and checkpoint recovery harness (`recovery_experiment.py`).
  - **Graph Analytics (`bigdata/graphs/`):** PySpark GraphFrames (`graphframes/graph_analytics.py`) motif/degree/anomaly detection and Scala `2.12.18` / Spark GraphX (`graphx/`) PageRank, Connected Components, partitioning (`EdgePartition2D`), and degree parity validation.
  - **Analytics Exporter (`bigdata/export/`):** Incremental, freshness-guarded PostgreSQL upsert exporter bridging MinIO Gold/GraphFrames/GraphX outputs into `analytics_snapshots` via least-privilege role `minicrm_analytics_exporter`.

## Prerequisites & Verified Versions

| Component | Version / Image | Notes |
| --- | --- | --- |
| Docker & Docker Compose | Engine `24+` / Compose `v2+` | Runs PostgreSQL, Kafka, Spark Master + 2 Workers, MinIO, JupyterLab |
| PostgreSQL | `postgres:17-alpine` | Primary OLTP + `analytics_snapshots` serving store |
| Apache Kafka | `apache/kafka:3.9.0` (KRaft) | 3-partition `saas_events` topic |
| Apache Spark | `apache/spark:3.5.5` (Scala `2.12`, Python `3.8`) | 1 Master (`:7077`, UI `:8081`) + 2 Workers (UI `:8082`, `:8083`) |
| Delta Lake | `io.delta:delta-spark_2.12:3.3.3` (`delta-spark==3.3.2`) | Gold ACID tables + `DESCRIBE HISTORY` |
| GraphFrames | `io.graphframes:graphframes-spark3_2.12:0.12.3` | Motif finding, degrees, anomaly signals |
| Scala / SBT (GraphX) | Scala `2.12.18`, SBT `1.9.9` | `sbt test package` via `eclipse-temurin-jammy-11` image |
| MinIO | `pgsty/minio:latest` | S3-compatible Bronze/Silver/Quarantine/Gold/Graph lake (`:9000` / `:9001`) |
| Go | `1.26.0` (`pgx/v5 v5.13.0`, `franz-go v1.22.4`) | API, migrations, transactional outbox publisher |
| Node.js & pnpm | Node `22`, pnpm `12` | Next.js static export (`next build`), Biome, Vitest, Playwright |
| Python | `3.9+` (host venvs) | Producer (`kafka-python-ng`) and Exporter (`psycopg[binary]`, `pyarrow`, `deltalake`) |

## Clean Environment Configuration & Startup

1. **Configure environment files:**

   ```sh
   cp .env.example .env
   cp backend/.env.example backend/.env
   cp frontend/.env.example frontend/.env.local
   ```

   > If host ports `5432`, `3000`, or `8080` are already occupied locally, override `POSTGRES_PORT` in `.env`, `PORT`/`DATABASE_URL` in `backend/.env`, and `NEXT_PUBLIC_API_BASE_URL` in `frontend/.env.local` consistently.

2. **Start Docker infrastructure & verify 2 active Spark Workers:**

   ```sh
   docker compose --env-file .env up -d
   docker compose ps
   ```

   Spark Master UI (`http://localhost:8081`) will display **Alive Workers: 2** (`:8082` and `:8083`), MinIO Console is at `http://localhost:9001` (`minicrm` / `minicrm123`), and JupyterLab is at `http://localhost:8888` (`token=minicrm`).

3. **Run database migrations & start the Go API + Outbox publisher:**

   ```sh
   cd backend
   DATABASE_URL=postgres://minicrm:minicrm@localhost:5432/minicrm?sslmode=disable go run ./cmd/migrate up
   DATABASE_URL=postgres://minicrm:minicrm@localhost:5432/minicrm?sslmode=disable go run ./cmd/api
   ```

   In a second terminal:

   ```sh
   cd backend
   set -a && . ./.env.example && set +a
   go run ./cmd/outbox
   ```

4. **Install and start the Next.js frontend:**

   ```sh
   cd frontend
   pnpm install --frozen-lockfile
   pnpm dev
   ```

   Open `http://localhost:3000`, register a user, create a workspace, manage companies/contacts/deals, and visit `/analytics` (`ADMIN` or `MANAGER` role).

## Big Data Execution Workflows

1. **Generate synthetic dataset & stream to Kafka:**

   ```sh
   python3 -m venv bigdata/producer/.venv
   bigdata/producer/.venv/bin/pip install -r bigdata/producer/requirements-dev.txt
   PYTHONPATH=bigdata bigdata/producer/.venv/bin/python -m producer.main batch --seed 42 --tenants 200 --events 50000 --output-dir bigdata/datasets
   PYTHONPATH=bigdata bigdata/producer/.venv/bin/python -m producer.main stream --brokers localhost:9094 --topic saas_events --rate 25 --max-events 500
   ```

2. **Run Spark RDD & Spark SQL/DataFrames batch jobs:**

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 /opt/minicrm/bigdata/batch/rdd_job.py --partitions 4
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 /opt/minicrm/bigdata/batch/sql_analytics.py
   ```

3. **Run Structured Streaming (Kafka -> Bronze -> Silver -> Gold Delta Lake):**

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/streaming/pipeline.py --available-now

   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/streaming/bronze_to_silver.py --available-now

   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4,io.delta:delta-spark_2.12:3.3.3 \
     /opt/minicrm/bigdata/streaming/gold_aggregations.py --available-now
   ```

4. **Run GraphFrames & Scala GraphX analytics:**

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages io.graphframes:graphframes-spark3_2.12:0.12.3,org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/graphs/graphframes/graph_analytics.py --snapshot-id crm19_v1

   docker run --rm -v "$(pwd)/bigdata/graphs/graphx:/work" -v minicrm_sbt_cache:/root/.cache -w /work \
     sbtscala/scala-sbt:eclipse-temurin-jammy-11.0.22_7_1.9.9_2.12.18 sbt test package

   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --class com.minicrm.graphx.GraphXAnalytics --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/graphs/graphx/target/scala-2.12/minicrm-graphx_2.12-0.1.0.jar \
     --snapshot-id crm19_v1 --partition-strategy EdgePartition2D --demo
   ```

5. **Export snapshots to PostgreSQL & view `/analytics`:**

   ```sh
   python3 -m venv bigdata/export/.venv
   bigdata/export/.venv/bin/pip install -r bigdata/export/requirements-dev.txt
   set -a && . ./bigdata/export/.env.example && set +a
   bigdata/export/.venv/bin/python -m bigdata.export.exporter --once
   ```

## Verification & Academic Deliverables

- **Test & Verification Matrix:** See [Development Guide](docs/foundation/development.md#verification-commands) for the full backend, frontend, Playwright E2E + accessibility (`axe-core`), Spark batch/streaming/Delta/GraphFrames, GraphX, and exporter test commands.
- **10-Minute Academic Demo Script:** [CRM-23 Demo Guide](docs/implementations/CRM-23/demo_guide.md).
- **Academic Validation Report (<= 10 pages):** [minicrm_academic_report.pdf](docs/academic/minicrm_academic_report.pdf) with collected evidence under [`docs/implementations/CRM-23/evidence/`](docs/implementations/CRM-23/evidence/).
- **Technical Documentation:** Start with [Documentation Guide](GUIDE.md), [Architecture Specification](docs/foundation/architecture.md), and the [Implementation Board](docs/implementations/board.md).
