# Development

## Current Checkout

- **Application Foundation (CRM-1):** Go HTTP API (`backend/`, `GET /api/v1/health`), static Next.js frontend (`frontend/`, `output: 'export'`), root [`.editorconfig`](../../.editorconfig), and [CI workflow](../../.github/workflows/ci.yml) following the [architecture specification](architecture.md).
- **Local Infrastructure (CRM-2):** Containerized services in [`compose.yaml`](../../compose.yaml) (PostgreSQL, Apache Kafka in KRaft mode, Apache Spark Master/Worker, MinIO with bucket initialization, and JupyterLab) on `minicrm-net` with persistent volumes and health checks.
- **Database Foundation (CRM-3):** PostgreSQL integration via `pgx/v5` (`pgxpool`), transaction helpers, database-backed `/api/v1/health` check, and versioned SQL migrations (`backend/migrations/`, `cmd/migrate`) defining `users`, `tenants`, and `memberships`.
- **Shared Design System (CRM-4):** Centralized HeroUI and Tailwind CSS v4 tokens ([`globals.css`](../../frontend/src/app/globals.css)), `light`/`dark`/`system` theme provider, responsive `AppShell`, and reusable UI state/pattern primitives (`frontend/src/core/ui/`).
- **Authentication & Account Management (CRM-5):** Versioned auth migration (`000002_auth_schema`), Argon2id password hashing, `HttpOnly` session cookies, CSRF and rate-limiting protections, Go `auth` module/plug (`/api/v1/auth/*`, `/api/v1/account/*`), and client-only Next.js `/login`, `/register`, and protected `/account` routes.
- **Multi-Tenant Workspaces (CRM-6):** Go `workspaces` module/plug (`/api/v1/workspaces/*`) reusing `tenants` and `memberships` with transactional `ADMIN` assignment, server-validated active tenant context (`TENANT_COOKIE_NAME` / `X-Tenant-ID`), tenant isolation, and Next.js `/workspaces` and `/workspaces/settings` interfaces.
- **Membership & RBAC (CRM-7):** Centralized RBAC permission model (`backend/internal/core/rbac.go`) for `ADMIN`, `MANAGER`, and `MEMBER`, Go `memberships` module/plug (`/api/v1/workspaces/current/members*`) with `SELECT ... FOR UPDATE` last-admin protection, permission enforcement across workspace and membership endpoints, and Next.js `/workspaces/members` UI.
- **Audit Logging & Transactional Outbox (CRM-8):** Versioned migration (`000003_audit_outbox`) creating append-only `activity_events` and `event_outbox`, centralized event contract in `backend/internal/core/audit.go`, atomic in-transaction audit + outbox writes for auth, workspace, and membership mutations, standalone recording of failed and denied operations without sensitive data, tenant-isolated `/api/v1/workspaces/current/audit` filtering/pagination (`ADMIN` and `MANAGER`), and Next.js `/workspaces/audit` interface.
- **Company Management (CRM-9):** Versioned migration (`000004_companies`) adding tenant-scoped `companies`, Go `companies` module/plug (`/api/v1/workspaces/current/companies*`) with search/filter/sort/pagination, RBAC enforcement (`ADMIN`/`MANAGER` full CRUD, `MEMBER` read-only), atomic `activity_events` + `event_outbox` persistence, and Next.js `/companies` interface.
- **Contact Management (CRM-10):** Versioned migration (`000005_contacts`) adding tenant-scoped `contacts` with composite same-tenant `companies` foreign key (`ON DELETE SET NULL (company_id)`), Go `contacts` module/plug (`/api/v1/workspaces/current/contacts*`) with search/company-filter/sort/pagination, RBAC enforcement (`ADMIN`/`MANAGER` full CRUD, `MEMBER` read-only), atomic `activity_events` + `event_outbox` persistence, and Next.js `/contacts` interface.
- **Deal & Sales Pipeline Management (CRM-11):** Versioned migration (`000006_deals`) adding tenant-scoped `deals` and `deal_status_history` with composite same-tenant `memberships`, `companies`, and `contacts` foreign keys (`ON DELETE SET NULL (<col>)`), Go `deals` module/plug (`/api/v1/workspaces/current/deals*`) with pipeline stages (`NEW`, `CONTACTED`, `NEGOTIATION`, `WON`, `LOST`), closing validation (`WON` requires `amountCents > 0`, closed deals locked), exact integer-cent KPI summaries, RBAC enforcement (`ADMIN`/`MANAGER` full CRUD & stage transitions, `MEMBER` read-only), atomic `activity_events` + `event_outbox` persistence, and Next.js `/deals` list + Kanban pipeline interface.
- **Kafka Event Publishing (CRM-12):** Pure-Go `franz-go` Kafka integration (`backend/cmd/outbox`, `internal/modules/outbox`, `internal/plugs/outbox`), automatic 3-partition `saas_events` topic initialization using `tenant_id` as partition key and `source=REAL` header, `FOR UPDATE SKIP LOCKED` lease-based concurrent claiming and crash recovery over `event_outbox`, capped exponential backoff retries preserving `event_id`, structured `slog` logging, and operational `/health/live` + `/health/ready` monitoring (`:8085`).
- **Generic SaaS Event Producer & Synthetic Dataset Generation (CRM-13):** Standalone Python producer under `bigdata/producer/` (`kafka-python-ng`), deterministic generation of 200 synthetic tenants (with sector and subscription plan metadata) and 50,000+ historical JSONL events (`PRODUCER_SEED=42`), configurable late (5%) and duplicate (2%) anomaly injection, continuous streaming to `saas_events` at 20 events/sec (`tenant_id` partition key, `source=SIMULATED` header), and clean `SIGINT`/`SIGTERM` shutdown.
- **Spark RDD & Distributed Batch Processing (CRM-14):** Distributed PySpark RDD batch pipeline under `bigdata/batch/` (`parser.py`, `rdd_job.py`, `tests/test_batch.py`) sharing `./bigdata:/opt/minicrm/bigdata` across Spark Master/Worker and JupyterLab in `compose.yaml`. Performs strict 11-field `ActivityEvent` validation, invalid-record filtering via accumulators, `event_id` deduplication via `reduceByKey`, `SUCCESS` per-tenant aggregation (`operation_count`, `total_duration_ms`, `avg_duration_ms`), RDD `leftOuterJoin` tenant metadata enrichment, Top-5 selection via `takeOrdered`, DAG/partition diagnostics (`toDebugString`, `glom`), and an executed reproducible notebook at [`crm14_spark_rdd_batch.ipynb`](../../infra/notebooks/crm14_spark_rdd_batch.ipynb).
- **Spark DataFrames & SQL Analytics (CRM-15):** Declarative PySpark DataFrames & Spark SQL batch analytics under `bigdata/batch/` (`schemas.py`, `sql_analytics.py`, `tests/test_sql_analytics.py`) with explicit `StructType` schemas, `PERMISSIVE` corrupt-record isolation, `dropDuplicates(["event_id"])`, broadcast tenant enrichment join, metrics by tenant/sector/plan in both DataFrame API and Spark SQL, `FAST`/`MEDIUM`/`SLOW` latency classification (benchmarking Python `@udf` vs. native Catalyst/Tungsten expressions with `explain(True)`), partitioned Parquet exports (`events` by `sector`, `tenant_metrics` by `plan`), and executed reproducible notebook [`crm15_spark_sql_analytics.ipynb`](../../infra/notebooks/crm15_spark_sql_analytics.ipynb). Structured Streaming, Bronze/Silver/Gold data lake pipelines, Delta Lake, graph analytics, and dashboards are reserved for subsequent implementations.
- **Kafka & Spark Structured Streaming (CRM-16):** Real-time event ingestion pipeline under `bigdata/streaming/` (`schema.py`, `pipeline.py`, `tests/test_streaming.py`) consuming `saas_events` from Kafka (`kafka:9092`) with `includeHeaders=true` (`source=REAL`/`SIMULATED`/`UNKNOWN`), parsing payloads against the explicit 11-field CRM-8 `ActivityEvent` `StructType` while preserving corrupt `raw_value` rows (`is_valid_payload=False`), applying a 10-minute `withWatermark("event_timestamp", "10 minutes")`, writing append-mode partitioned Raw Bronze JSON (`event_source`, `ingest_date`) to MinIO (`s3a://minicrm-datalake/bronze/saas_events`) with dedicated S3A checkpoints alongside an independent console sink, collecting micro-batch telemetry and Kafka offsets, and demonstrated in executed notebook [`crm16_kafka_structured_streaming.ipynb`](../../infra/notebooks/crm16_kafka_structured_streaming.ipynb).
- **Bronze & Silver Data Lake Processing (CRM-17):** Incremental Bronze-to-Silver Spark Structured Streaming pipeline under `bigdata/streaming/` (`bronze_to_silver.py`, `schema.py`, `tests/test_bronze_to_silver.py`) consuming CRM-16 Raw Bronze JSON (`s3a://minicrm-datalake/bronze/saas_events`), normalizing UUIDs/casing/timestamps, routing invalid, corrupt, or unverified-provenance rows to partitioned Quarantine Parquet (`s3a://minicrm-datalake/quarantine/saas_events`) with explicit `rejection_reason` diagnostics, deduplicating valid events via `.withWatermark("event_timestamp", "10 minutes").dropDuplicates(["source", "event_id"])` so `REAL` and `SIMULATED` data stay strictly isolated, writing Silver Parquet partitioned by `("source", "tenant_id", "event_date")` (`s3a://minicrm-datalake/silver/saas_events`) with independent Silver and Quarantine checkpoints, reporting duplicate/watermark/rejection/throughput metrics, and demonstrated in executed notebook [`crm17_bronze_silver_datalake.ipynb`](../../infra/notebooks/crm17_bronze_silver_datalake.ipynb).
- **Gold Aggregations, Delta Lake & Streaming Recovery (CRM-18):** Gold analytical Delta Lake layer under `bigdata/streaming/` (`gold_aggregations.py`, `recovery_experiment.py`, `schema.py`, `tests/test_gold_delta.py`) incrementally streaming CRM-17 Silver Parquet (`s3a://minicrm-datalake/silver/saas_events`) into three independent partitioned Delta tables on MinIO (`kpi_tumbling_10m` 10-minute tumbling windows, `kpi_sliding_10m_5m` 10-minute/5-minute sliding windows via ACID `MERGE`, and `kpi_session_5m` 5-minute session windows) with dedicated checkpoints, `REAL`/`SIMULATED` and `tenant_id` isolation, schema enforcement, `DESCRIBE HISTORY` versioning, a live 2-minute producer-active outage & checkpoint recovery verification harness (`recovery_experiment.py`), and executed notebook [`crm18_gold_delta_recovery.ipynb`](../../infra/notebooks/crm18_gold_delta_recovery.ipynb).
- **GraphFrames & Graph Analytics (CRM-19):** PySpark GraphFrames analytics pipeline under `bigdata/graphs/graphframes/` (`schema.py`, `graph_analytics.py`, `tests/test_graphframes.py`) with dual-runtime Spark 3.5.5 (`io.graphframes:graphframes-spark3_2.12:0.12.3`) and Spark 4.x (`io.graphframes:graphframes-spark4_2.13:0.12.3`) compatibility. Consumes CRM-17 Silver Parquet (`s3a://minicrm-datalake/silver/saas_events`), builds tenant-qualified and provenance-isolated `USER`, `ROLE`, and `RESOURCE` vertices with `HAS_ROLE`, `CAN_ACCESS`, and `ACCESSED` (`SUCCESS`, non-login events) edges, rejects invalid relationships to `rejected_relationships/`, computes GraphFrames motif queries (`g.find`), `inDegrees`, `outDegrees`, and `degrees`, detects anomaly `REVIEW_SIGNAL`s (multiple role assignments, cross-tenant relationships, unauthorized resource access where permission data is available, and resources accessed by `> 10` distinct users), exports deterministic GraphX-reusable Parquet snapshots (`graphx_id`, `src_graphx_id`, `dst_graphx_id` `LongType`) under `s3a://minicrm-datalake/graphs/graphframes/snapshots/`, and is demonstrated in executed notebook [`crm19_graphframes_analytics.ipynb`](../../infra/notebooks/crm19_graphframes_analytics.ipynb).
- **GraphX & Distributed Graph Analytics (CRM-20):** Scala `2.12.18` / Spark `3.5.5` GraphX analytics project under `bigdata/graphs/graphx/` (`build.sbt`, `GraphXModels.scala`, `VertexIdMapper.scala`, `GraphXAnalytics.scala`, `examples/demo_queries.scala`, `GraphXAnalyticsSpec.scala`). Reuses CRM-19's deterministic Parquet snapshot (`s3a://minicrm-datalake/graphs/graphframes/snapshots/<snapshot_id>/`), verifies or deterministically assigns bijective `VertexId` (`Long`) mappings (`vertex_id_map/`), preserves `USER`/`ROLE`/`RESOURCE` vertices, `HAS_ROLE`/`CAN_ACCESS`/`ACCESSED` edges, and strict tenant/`REAL`-vs-`SIMULATED` isolation under configurable edge partitioning (`EdgePartition2D` default, `RandomVertexCut`, `CanonicalRandomVertexCut`, `EdgePartition1D`), runs GraphX `inDegrees`/`outDegrees`/`degrees`, `connectedComponents()`, `pageRank(tol)`, and anomaly detection (`REVIEW_SIGNAL`), verifies degree & anomaly parity against GraphFrames, records per-stage execution timings and partition counts, and exports deterministic Parquet outputs under `s3a://minicrm-datalake/graphs/graphx/snapshots/`.
- **Analytics Exporter & PostgreSQL Snapshot Integration (CRM-21):** Versioned migration `000007_analytics_snapshots` adding PostgreSQL `analytics_snapshots` (`tenant_id`, `source`, `metric_key`, `window_start`, `window_end`, `metric_value` `JSONB`, `generated_at`, `exported_at`) and least-privilege role `minicrm_analytics_exporter` (`SELECT, INSERT, UPDATE` on `analytics_snapshots` + `SELECT (id)` on `tenants`), paired with standalone Python exporter under `bigdata/export/` (`contract.py`, `readers.py`, `db.py`, `exporter.py`, `tests/test_exporter.py`). Reads CRM-18 Gold Delta tables, CRM-19 GraphFrames Parquet, and CRM-20 GraphX Parquet from MinIO, rejects `SIMULATED` rows matching real CRM workspace IDs, enforces incremental watermarks and freshness-monotonic upserts (`WHERE EXCLUDED.generated_at > analytics_snapshots.generated_at`), and provides exponential-backoff retry recovery.
- **Analytics API & Interactive Dashboards (CRM-22):** Read-only Go analytics CQRS module (`backend/internal/modules/analytics/`) and HTTP plug (`backend/internal/plugs/analytics/`) backed strictly by PostgreSQL `analytics_snapshots`, with `PermAnalyticsRead` (`analytics:read`) RBAC enforcement (`ADMIN`/`MANAGER`), separate workspace (`REAL`, `/api/v1/workspaces/current/analytics/{activity,graph}`) and synthetic academic demo (`SIMULATED`, `/api/v1/analytics/demo/{tenants,activity,graph}`) endpoints, `bigdata/export/` `graph.topology` snapshot export (`read_graph_topology_snapshots`), and Next.js `/analytics` dashboards (`frontend/src/modules/analytics/`, `frontend/src/plugs/analytics/`) powered by HeroUI, `recharts`, and an interactive tenant-scoped SVG vertex/edge explorer with window, date, source, resource type, action, status, freshness, stale-data, and auto-refresh controls.
- **End-to-End Integration, Academic Validation & Project Finalization (CRM-23):** Added second Spark Worker (`spark-worker-2`, UI `:8083`) in [`compose.yaml`](../../compose.yaml), integrated CRM-18 Gold Delta pipeline into the validated baseline, executed full unit/integration/E2E test suites alongside live SaaS->Outbox->Kafka->Bronze/Silver/Gold Delta->GraphFrames/GraphX->PostgreSQL->Dashboard validation, archived reproducible benchmarks and screenshots under [`docs/implementations/CRM-23/evidence/`](../implementations/CRM-23/evidence/), finalized [`README.md`](../../README.md) and the 10-minute demo script ([`demo_guide.md`](../implementations/CRM-23/demo_guide.md)), and generated the 5-page (`<= 10`-page) validation report [`minicrm_academic_report.pdf`](../academic/minicrm_academic_report.pdf).

## Local Setup and Running

Prerequisites: Go `1.25+`, Node.js `22+`, pnpm `12+`, Python `3.9+`, and Docker with Docker Compose.

1. **Environment files:** Copy [`.env.example`](../../.env.example) to `.env` (for Docker Compose), [`backend/.env.example`](../../backend/.env.example) to `backend/.env` (if customizing locally), and [`frontend/.env.example`](../../frontend/.env.example) to `frontend/.env.local`.
2. **Infrastructure & Migrations:**

   ```sh
   docker compose up -d
   cd backend
   DATABASE_URL=postgres://minicrm:minicrm@localhost:5432/minicrm?sslmode=disable go run ./cmd/migrate up
   ```

   Starts PostgreSQL (`:5432`), Kafka (`:9094`), Spark Master (`:7077`, UI `:8081`), two Spark Workers (UI `:8082`, `:8083`), MinIO (`:9000`, Console `:9001`), and JupyterLab (`:8888`, notebooks in `infra/notebooks/`). Use `go run ./cmd/migrate status` or `down` to inspect or revert migrations. Stop services with `docker compose down` (add `-v` to reset volumes).

3. **Backend:**

   ```sh
   cd backend
   DATABASE_URL=postgres://minicrm:minicrm@localhost:5432/minicrm?sslmode=disable go run ./cmd/api
   ```

   Defaults to `:8080` and allows `http://localhost:3000` via `ALLOWED_ORIGINS`.

4. **Outbox Publisher (Kafka):**

   ```sh
   cd backend
   set -a && . ./.env.example && set +a
   go run ./cmd/outbox
   ```

   Connects to PostgreSQL and Kafka (`localhost:9094` by default), initializes `saas_events` (3 partitions), publishes `event_outbox` rows, and serves `/health/live` and `/health/ready` on `:8085`.

5. **Frontend:**

   ```sh
   cd frontend
   pnpm install
   pnpm dev
   ```

   Opens at `http://localhost:3000` and verifies connectivity against `/api/v1/health`.

6. **Synthetic Event Producer (`bigdata/producer/`):**

   ```sh
   python3 -m venv bigdata/producer/.venv
   bigdata/producer/.venv/bin/pip install -r bigdata/producer/requirements-dev.txt
   bigdata/producer/.venv/bin/python bigdata/producer/main.py batch
   KAFKA_BROKERS=localhost:9094 bigdata/producer/.venv/bin/python bigdata/producer/main.py stream
   ```

   Generates 200 synthetic tenants and 50,000+ historical JSONL events under `bigdata/datasets/` (gitignored), then streams `source=SIMULATED` events to `saas_events` at 20 events/sec.

7. **Spark RDD Batch Processing (`bigdata/batch/`):**

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 \
     /opt/minicrm/bigdata/batch/rdd_job.py --partitions 4 --top-n 5
   ```

   Runs pure PySpark RDD ingestion, validation, deduplication, and Top-5 tenant aggregation across `spark-master`/`spark-worker`; inspect or re-execute [`crm14_spark_rdd_batch.ipynb`](../../infra/notebooks/crm14_spark_rdd_batch.ipynb) in JupyterLab (`http://localhost:8888`).

8. **Spark DataFrames & SQL Analytics (`bigdata/batch/sql_analytics.py`):**

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 \
     /opt/minicrm/bigdata/batch/sql_analytics.py --top-n 5
   ```

   Executes DataFrame API + Spark SQL analytics over `historical_events.jsonl` + `tenants.jsonl`, exports partitioned Parquet datasets to `bigdata/datasets/parquet/`, and verifies parity with [`crm15_spark_sql_analytics.ipynb`](../../infra/notebooks/crm15_spark_sql_analytics.ipynb).

9. **Kafka & Spark Structured Streaming (`bigdata/streaming/pipeline.py`):**

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 \
     --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/streaming/pipeline.py --available-now --brokers kafka:9092 --topic saas_events
   ```

   Consumes `saas_events` with Kafka headers (`REAL`/`SIMULATED`), applies a 10-minute event-time watermark, writes partitioned Raw Bronze JSON (`s3a://minicrm-datalake/bronze/saas_events`) alongside an independent console sink, and outputs micro-batch progress and Kafka offsets (omit `--available-now` for continuous 5-second `processingTime` execution); see [`crm16_kafka_structured_streaming.ipynb`](../../infra/notebooks/crm16_kafka_structured_streaming.ipynb).

10. **Bronze-to-Silver Data Lake Processing (`bigdata/streaming/bronze_to_silver.py`):**

    ```sh
    docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
      --master spark://spark-master:7077 \
      --conf spark.jars.ivy=/tmp/.ivy2 \
      --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4 \
      /opt/minicrm/bigdata/streaming/bronze_to_silver.py --available-now
    ```

    Incrementally reads CRM-16 Raw Bronze JSON (`s3a://minicrm-datalake/bronze/saas_events`), validates and normalizes records, quarantines invalid/malformed records (`s3a://minicrm-datalake/quarantine/saas_events`), applies 10-minute watermark deduplication on `("source", "event_id")`, persists Silver Parquet partitioned by `("source", "tenant_id", "event_date")` (`s3a://minicrm-datalake/silver/saas_events`) with independent checkpoints, and outputs duplicate/rejection/throughput telemetry; see [`crm17_bronze_silver_datalake.ipynb`](../../infra/notebooks/crm17_bronze_silver_datalake.ipynb).

11. **Gold Aggregations & Delta Lake (`bigdata/streaming/gold_aggregations.py` & `recovery_experiment.py`):**

    ```sh
    docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
      --master spark://spark-master:7077 \
      --conf spark.jars.ivy=/tmp/.ivy2 \
      --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4,io.delta:delta-spark_2.12:3.3.3 \
      /opt/minicrm/bigdata/streaming/gold_aggregations.py --available-now
    ```

    Streams CRM-17 Silver Parquet (`s3a://minicrm-datalake/silver/saas_events`) into partitioned Delta Lake KPI tables (`gold/kpi_tumbling_10m`, `gold/kpi_sliding_10m_5m`, `gold/kpi_session_5m`) with independent checkpoints (`checkpoints/gold/*`). Run `recovery_experiment.py --outage-seconds 120` alongside continuous synthetic producer streaming (`bigdata/producer/main.py stream`) to verify Kafka offset recovery, duplicate prevention, and Delta Lake consistency across a 2-minute outage; see [`crm18_gold_delta_recovery.ipynb`](../../infra/notebooks/crm18_gold_delta_recovery.ipynb).

12. **GraphFrames & Graph Analytics (`bigdata/graphs/graphframes/graph_analytics.py`):**

    ```sh
    docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
      --master spark://spark-master:7077 \
      --conf spark.jars.ivy=/tmp/.ivy2 \
      --packages io.graphframes:graphframes-spark3_2.12:0.12.3,org.apache.hadoop:hadoop-aws:3.3.4 \
      /opt/minicrm/bigdata/graphs/graphframes/graph_analytics.py --snapshot-id latest
    ```

    Reads validated CRM-17 Silver Parquet (`s3a://minicrm-datalake/silver/saas_events`), builds tenant-qualified `USER`/`ROLE`/`RESOURCE` vertices and `HAS_ROLE`/`CAN_ACCESS`/`ACCESSED` edges, rejects invalid relationships, executes motif queries, degree analyses, and anomaly review-signal detection, and exports deterministic GraphX-reusable Parquet snapshots to `s3a://minicrm-datalake/graphs/graphframes/snapshots/`; see [`crm19_graphframes_analytics.ipynb`](../../infra/notebooks/crm19_graphframes_analytics.ipynb).

13. **GraphX & Distributed Graph Analytics (`bigdata/graphs/graphx/`):**

    ```sh
    docker run --rm -v "$(pwd)/bigdata/graphs/graphx:/work" -v minicrm_sbt_cache:/root/.cache -w /work \
      sbtscala/scala-sbt:eclipse-temurin-jammy-11.0.22_7_1.9.9_2.12.18 sbt test package

    docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
      --master spark://spark-master:7077 \
      --class com.minicrm.graphx.GraphXAnalytics \
      --conf spark.jars.ivy=/tmp/.ivy2 \
      --packages org.apache.hadoop:hadoop-aws:3.3.4 \
      /opt/minicrm/bigdata/graphs/graphx/target/scala-2.12/minicrm-graphx_2.12-0.1.0.jar \
      --snapshot-id crm19_v1 --partition-strategy EdgePartition2D --demo
    ```

    Compiles and tests the Scala 2.12 / Spark 3.5.5 GraphX project, consumes CRM-19's deterministic Parquet snapshot, runs `inDegrees`/`outDegrees`/`degrees`, `connectedComponents`, `pageRank`, anomaly detection, and GraphFrames parity checks, and exports Parquet results under `s3a://minicrm-datalake/graphs/graphx/snapshots/`. For an interactive academic walkthrough in `spark-shell`, pass `-i /opt/minicrm/bigdata/graphs/graphx/examples/demo_queries.scala`.

14. **Analytics Exporter (`bigdata/export/`):**

    ```sh
    python3 -m venv bigdata/export/.venv
    bigdata/export/.venv/bin/pip install -r bigdata/export/requirements-dev.txt
    set -a && . ./bigdata/export/.env.example && set +a
    bigdata/export/.venv/bin/python -m bigdata.export.exporter --once
    ```

    Connects to PostgreSQL using least-privilege `minicrm_analytics_exporter` credentials (`ANALYTICS_DB_URL`), reads CRM-18 Gold Delta tables (`s3a://minicrm-datalake/gold/*`) plus CRM-19/CRM-20 graph analytics Parquet (including compact `graph.topology` snapshots) from MinIO (`s3a://minicrm-datalake/graphs/*`), enforces `REAL`/`SIMULATED` and real-workspace isolation, and performs incremental freshness-guarded upserts into `analytics_snapshots` (omit `--once` for continuous polling every `EXPORT_INTERVAL_SECONDS`; rotate `minicrm_analytics_exporter` password outside local dev).

15. **Analytics Dashboards (`/analytics`):** Open `/analytics` after signing in as a workspace `ADMIN` or `MANAGER` to inspect workspace (`REAL`) PostgreSQL snapshots or switch to `Academic Demo (SIMULATED)` for isolated synthetic tenant datasets, windowed time-series charts, interactive vertex/edge exploration, PageRank/degree rankings, and anomaly review signals.

## Verification Commands

| Scope | Commands |
| --- | --- |
| Infrastructure (repo root) | `docker compose --env-file .env.example config -q`, `docker compose --env-file .env.example up -d`, `docker compose --env-file .env.example ps` |
| Backend (`backend/`) | `test -z "$(gofmt -l .)"`, `go vet ./...`, `go mod verify`, `DATABASE_URL=... KAFKA_BROKERS=... go test -race -cover ./...`, `go build ./cmd/api ./cmd/migrate ./cmd/outbox` |
| Frontend (`frontend/`) | `pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build` |
| Big Data Producer (`bigdata/producer/`) | `KAFKA_BROKERS=localhost:9094 bigdata/producer/.venv/bin/pytest -c bigdata/producer/pytest.ini bigdata/producer/tests` |
| Big Data Spark Batch (`bigdata/batch/`) | `docker exec minicrm-spark-master /bin/bash -c "PYTHONPATH=/opt/minicrm:/opt/spark/python:/opt/spark/python/lib/py4j-0.10.9.7-src.zip python3 -m unittest -v bigdata.batch.tests.test_batch bigdata.batch.tests.test_sql_analytics"` |
| Big Data Spark Streaming (`bigdata/streaming/`) | `bigdata/producer/.venv/bin/pytest -v bigdata/streaming/tests/` (schema checks) and `docker exec -e RUN_LIVE_STREAM_TEST=1 -e KAFKA_BOOTSTRAP_SERVERS=kafka:9092 -e SPARK_STREAMING_PACKAGES=org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4,io.delta:delta-spark_2.12:3.3.3 minicrm-spark-master /bin/bash -c "PYTHONPATH=/opt/minicrm:/opt/spark/python:/opt/spark/python/lib/py4j-0.10.9.7-src.zip python3 -m unittest -v bigdata.streaming.tests.test_streaming bigdata.streaming.tests.test_bronze_to_silver bigdata.streaming.tests.test_gold_delta"` |
| Big Data GraphFrames (`bigdata/graphs/graphframes/`) | `python3 -m unittest -v bigdata/graphs/graphframes/tests/test_graphframes.py` (schema checks) and `docker exec minicrm-spark-master /bin/bash -c "PYTHONPATH=/opt/minicrm:/opt/spark/python:/opt/spark/python/lib/py4j-0.10.9.7-src.zip python3 -m unittest -v bigdata.graphs.graphframes.tests.test_graphframes"` |
| Big Data GraphX (`bigdata/graphs/graphx/`) | `docker run --rm -v "$(pwd)/bigdata/graphs/graphx:/work" -v minicrm_sbt_cache:/root/.cache -w /work sbtscala/scala-sbt:eclipse-temurin-jammy-11.0.22_7_1.9.9_2.12.18 sbt test package` |
| Big Data Analytics Exporter (`bigdata/export/`) | `bigdata/export/.venv/bin/pytest -v bigdata/export/tests/` (unit) and with `ANALYTICS_TEST_ADMIN_URL`, `ANALYTICS_DB_URL`, `RUN_LIVE_MINIO_EXPORT_TEST=1` set for live PostgreSQL + MinIO integration |
| Full-stack E2E (`frontend/`) | With PostgreSQL + Go backend running on `:8080` and `frontend/out/` built: `pnpm test:e2e` |
| Git hygiene (repo root) | `git status --short`, `git diff --check`, `git diff --check origin/main...HEAD` |

## Environment and Configuration

Frontend public settings (`NEXT_PUBLIC_*`) are read at build time; private configuration and service credentials (`DATABASE_URL`, pool limits) belong exclusively in the Go backend and root `.env` (ignored by Git). See [Global Configuration](architecture.md#global-configuration) and [Managed Services and Environment Isolation](architecture.md#managed-services-and-environment-isolation) for shared formatting and environment isolation rules.

## Engineering Standards

| Topic | Frontend | Backend |
| --- | --- | --- |
| Coding standards and quality checks | [Frontend code quality](architecture.md#frontend-code-quality) | [Backend code quality](architecture.md#backend-code-quality) |
| Test tools and placement | [Frontend testing](architecture.md#frontend-testing) | [Backend testing](architecture.md#backend-testing) |
| Build and delivery workflow | [Frontend CI/CD](architecture.md#frontend-cicd) | [Backend CI/CD](architecture.md#backend-cicd) |
