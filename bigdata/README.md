# MiniCRM — Big Data & Graph Analytics Architecture

Concise academic and technical guide to the MiniCRM Lakehouse & Distributed Graph Analytics stack across all six project parts.

---

## 1. Architecture & End-to-End Workflow

```text
  MiniCRM SaaS (Go + PostgreSQL Outbox) ──(REAL)──┐
                                                    ├──> Kafka (saas_events, 3 parts)
  part0_producer.py (200 tenants, seed=42) ─(SIMULATED)┘          │
                                                                  ▼
  ┌───────────────────────────────────────────────────────────────────────────────────────┐
  │ Apache Spark 3.5.5 Standalone Cluster (1 Master + 2 Workers, 2 cores / 2 GiB RAM)     │
  │                                                                                       │
  │  Batch Track (Parts 2–3): JSONL ─> part2_rdd_batch.py ─> part3_sql_dataframes.py      │
  │                                                                                       │
  │  Streaming & Lakehouse Track (Parts 4–6):                                             │
  │   part4_kafka_streaming.py ─> Bronze JSON + Console                                   │
  │        └─> part5_medallion_delta.py silver ─> Silver Parquet + Quarantine Parquet     │
  │                ├─> part5_medallion_delta.py gold ─> 3 Gold Delta Lake Tables          │
  │                └─> part6_graphframes.py ─> Graph Snapshot Parquet                     │
  │                                                 └─> graphx/ (Scala GraphX JAR)        │
  └───────────────────────────────────────────────────────────────────────────────────────┘
                                                                  │
                                                                  ▼
  MinIO S3A (s3a://minicrm-datalake/*) ──> exporter.py ──> PostgreSQL analytics_snapshots
                                                                  │
                                                                  ▼
                                               Go Analytics API (/api/v1/analytics/*) ──> Next.js (/analytics)
```

---

## 2. File Structure

```text
bigdata/
├── common.py                   # Canonical schemas (ActivityEvent, Bronze, Silver, Tenant, Permissions) & SparkSession factory
├── part0_producer.py           # Seeded 200-tenant / 50k-event generator + Kafka publisher (SIMULATED headers)
├── part2_rdd_batch.py          # Part 2: Pure SparkCore RDD batch parsing, dedup, join, cache, DAG diagnostics
├── part3_sql_dataframes.py     # Part 3: Spark SQL + DataFrames, broadcast join, Catalyst explain, native vs UDF
├── part4_kafka_streaming.py    # Part 4: Kafka Structured Streaming -> Console + Raw Bronze JSON
├── part5_medallion_delta.py    # Part 5: Bronze -> Silver/Quarantine -> 3 Gold Delta tables + outage recovery
├── part6_graphframes.py        # Part 6A: GraphFrames USER/ROLE/RESOURCE model, motifs, degrees, anomaly signals
├── exporter.py                 # Independent MinIO -> PostgreSQL analytics_snapshots incremental upserts
├── graphx/                     # Part 6B: Flattened Scala 2.12 / Spark 3.5.5 SBT GraphX project
│   ├── build.sbt
│   └── src/{main,test}/scala/GraphXAnalytics*.scala
├── tests/                      # Unified unit & Spark integration tests (test_producer..test_exporter)
├── requirements.txt / requirements-dev.txt
└── .env.example
```

---

## 3. Canonical Data Schemas

### 3.1 `ActivityEvent` (11-Field Contract)

| Field | Type | Constraints / Purpose |
| --- | --- | --- |
| `event_id` | UUID string | Primary event identifier; dedup key paired with `source` |
| `tenant_id` | UUID string / null | Workspace isolation boundary |
| `user_id` | UUID string / null | Acting user |
| `role_id` | String | `ADMIN`, `MANAGER`, `MEMBER`, or `UNKNOWN` |
| `resource_id` | UUID string / null | Target CRM entity UUID |
| `resource_type` | String | `auth`, `workspace`, `membership`, `company`, `contact`, `deal`, `audit` |
| `action` | String | Action identifier (e.g., `deal.create`, `auth.login`) |
| `status` | String | `SUCCESS`, `FAILURE`, or `DENIED` |
| `error_code` | String / null | Failure classification when `status != SUCCESS` |
| `duration_ms` | Long (>= 0) | Server execution latency |
| `event_time` | ISO-8601 UTC | Event-time timestamp used for watermarks and windows |

### 3.2 Lakehouse & Serving Layer Schemas

- **Bronze JSON (`bronze/saas_events`)**: `ActivityEvent` fields + `is_valid_payload`, `event_source` (`REAL`/`SIMULATED` from Kafka header), `kafka_topic`, `kafka_partition`, `kafka_offset`, `kafka_timestamp`, `ingest_date`, partitioned by `("event_source", "ingest_date")`.
- **Silver & Quarantine Parquet**: Validated Silver events with parsed `event_timestamp` and `event_date`, deduplicated on `("source", "event_id")` under 10m watermark, partitioned by `("source", "tenant_id", "event_date")`. Invalid/malformed records go to `quarantine/saas_events` with `rejection_reason`.
- **Gold Delta Tables (`gold/kpi_{tumbling_10m,sliding_10m_5m,session_5m}`)**: Windowed KPIs (`event_count`, `success_count`, `failure_count`, `denied_count`, `success_rate_pct`, `error_rate_pct`, `avg_duration_ms`, `throughput_events_per_sec`, `active_users`), ACID `MERGE INTO`, partitioned by `("source", "tenant_id")`.
- **Property Graph Model (`USER`, `ROLE`, `RESOURCE`)**:
  - Vertex ID format: `{source}:{tenant_id}:{TYPE}:{entity_id}` (+ deterministic `graphx_id = xxhash64(id)`).
  - Edges: `HAS_ROLE` (`USER->ROLE`), `CAN_ACCESS` (`ROLE->RESOURCE`), `ACCESSED` (`USER->RESOURCE`, successful non-login events only).
- **PostgreSQL (`analytics_snapshots`)**: `(tenant_id, source, metric_key, window_start, window_end, metric_value JSONB, generated_at)` guarded by idempotent `ON CONFLICT ... WHERE EXCLUDED.generated_at > analytics_snapshots.generated_at`.

---

## 4. Academic Breakdown by Part

| Part | Objective & Concepts | Key Implementation & Experiment |
| --- | --- | --- |
| **Part 1: Cluster Architecture** | Separate Master/Worker resource scheduling via Docker Compose (`spark-master:7077`, 2 workers) + MinIO S3A & Kafka 3.9 KRaft. | Verified 2 ALIVE Workers in Master UI (`:8081`) and `minicrm-datalake` bucket initialization. |
| **Part 2: SparkCore & RDD** | Lazy transformations vs actions, narrow vs wide shuffles (`reduceByKey` vs `groupByKey`), accumulators, `MEMORY_AND_DISK` persistence, lineage (`toDebugString`). | `part2_rdd_batch.py`: parses 50,000 events (200 tenants), removes duplicates via `reduceByKey`, joins tenant metadata (`leftOuterJoin`), extracts Top-5 (`takeOrdered`). Compare uncached DAG scan (`~3.9s`) vs cached analytics + Spark vs disk-based MapReduce. |
| **Part 3: Spark SQL & DataFrames** | Schema inference avoidance, `PERMISSIVE` corrupt capture, Catalyst Optimizer, Tungsten codegen, Broadcast Hash Join, SQL vs DataFrame parity, Native expressions vs Python `@udf`. | `part3_sql_dataframes.py`: captures `explain(True)`, benchmarks Catalyst native vs `@udf` (avoiding serialization overhead), writes sector/plan Parquet, proves exact parity with Part 2 RDD counts. |
| **Part 4: Structured Streaming** | Continuous incremental micro-batches, Kafka `includeHeaders=true` provenance (`REAL`/`SIMULATED`), event-time watermarks for late data (`5%`). | `part4_kafka_streaming.py`: reads `saas_events` from Kafka, writes simultaneous Console sink + MinIO Raw Bronze JSON with checkpoints. |
| **Part 5: Medallion & Delta Lake** | Bronze -> Silver/Quarantine data quality isolation, Tumbling (10m) / Sliding (10m/5m) / Session (5m) windows, Delta Lake ACID `MERGE` & `DESCRIBE HISTORY`, checkpoint fault tolerance. | `part5_medallion_delta.py` (`silver`, `gold`, `recover`): proves zero duplicate leaks, `sliding == 2 * tumbling`, and exact Kafka offset catchup across forced outage and checkpoint restart. |
| **Part 6: GraphFrames & GraphX** | Property graph modeling, motif finding (`(u)-[hr]->(r); (u)-[acc]->(res)`), in/out/total degree centrality, PageRank, Connected Components, EdgePartition2D vs EdgePartition1D vs RandomVertexCut. | `part6_graphframes.py` exports deterministic snapshots; `graphx/` runs Scala GraphX algorithms and asserts `degree_parity_mismatches = 0` & zero cross-tenant community leaks while emitting `REVIEW_SIGNAL` anomalies. |

---

## 5. Reproducible Execution Commands

```sh
# 0. Setup Python venv once (host)
python3 -m venv bigdata/.venv
bigdata/.venv/bin/pip install -r bigdata/requirements-dev.txt

# 1. Part 0: Generate 50k historical dataset + stream live SIMULATED events
bigdata/.venv/bin/python bigdata/part0_producer.py batch --seed 42 --tenants 200 --events 50000
bigdata/.venv/bin/python bigdata/part0_producer.py stream --brokers localhost:9094 --rate 25 --max-events 500

# 2. Part 2 & 3: Spark RDD + SQL Batch Analytics (cluster)
docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 /opt/minicrm/bigdata/part2_rdd_batch.py --partitions 4
docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 /opt/minicrm/bigdata/part3_sql_dataframes.py

# 3. Part 4 & 5: Streaming Bronze -> Silver/Quarantine -> Gold Delta Lake
docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 \
  --conf spark.jars.ivy=/tmp/.ivy2 --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4 \
  /opt/minicrm/bigdata/part4_kafka_streaming.py --available-now

docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 \
  --conf spark.jars.ivy=/tmp/.ivy2 --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4 \
  /opt/minicrm/bigdata/part5_medallion_delta.py silver --available-now

docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 \
  --conf spark.jars.ivy=/tmp/.ivy2 --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4,io.delta:delta-spark_2.12:3.3.3 \
  /opt/minicrm/bigdata/part5_medallion_delta.py gold --available-now

# 4. Part 6: GraphFrames + Scala GraphX
docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 \
  --conf spark.jars.ivy=/tmp/.ivy2 --packages io.graphframes:graphframes-spark3_2.12:0.12.3,org.apache.hadoop:hadoop-aws:3.3.4 \
  /opt/minicrm/bigdata/part6_graphframes.py --snapshot-id crm19_v1

docker run --rm -v "$(pwd)/bigdata/graphx:/work" -w /work sbtscala/scala-sbt:eclipse-temurin-jammy-11.0.22_7_1.9.9_2.12.18 sbt test package
docker exec minicrm-spark-master /opt/spark/bin/spark-submit --master spark://spark-master:7077 \
  --class com.minicrm.graphx.GraphXAnalytics --conf spark.jars.ivy=/tmp/.ivy2 --packages org.apache.hadoop:hadoop-aws:3.3.4 \
  /opt/minicrm/bigdata/graphx/target/scala-2.12/minicrm-graphx_2.12-0.1.0.jar --snapshot-id crm19_v1 --partition-strategy EdgePartition2D --demo

# 5. Export snapshots to PostgreSQL
set -a && . ./bigdata/.env.example && set +a
bigdata/.venv/bin/python bigdata/exporter.py --once
```

---

## 6. Interactive Notebooks

Reproducible Jupyter notebooks in [`infra/notebooks/`](../infra/notebooks/) (`http://localhost:8888/?token=minicrm`):
- [`crm14_spark_rdd_batch.ipynb`](../infra/notebooks/crm14_spark_rdd_batch.ipynb) — Part 2 RDD pipeline & DAG inspection
- [`crm15_spark_sql_analytics.ipynb`](../infra/notebooks/crm15_spark_sql_analytics.ipynb) — Part 3 Catalyst `explain(True)` & UDF benchmark
- [`crm16_kafka_structured_streaming.ipynb`](../infra/notebooks/crm16_kafka_structured_streaming.ipynb) — Part 4 Kafka headers & Console/Bronze streaming
- [`crm17_bronze_silver_datalake.ipynb`](../infra/notebooks/crm17_bronze_silver_datalake.ipynb) — Part 5 Bronze -> Silver/Quarantine data quality
- [`crm18_gold_delta_recovery.ipynb`](../infra/notebooks/crm18_gold_delta_recovery.ipynb) — Part 5 Gold Delta tables & checkpoint recovery
- [`crm19_graphframes_analytics.ipynb`](../infra/notebooks/crm19_graphframes_analytics.ipynb) — Part 6 GraphFrames construction, motifs & anomalies
