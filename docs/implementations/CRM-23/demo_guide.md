# MiniCRM — 10-Minute Academic Demonstration Guide

This script demonstrates the end-to-end MiniCRM Lakehouse & Analytics architecture cleanly in 10 minutes using pre-started Docker infrastructure (`docker compose up -d`), the Go backend/outbox, and the Next.js frontend.

## Pre-Flight Checklist (Before T=0:00)

```sh
docker compose ps
curl -sf http://localhost:8081/json/ | python3 -c "import sys,json; d=json.load(sys.stdin); print('Workers ALIVE:', d['aliveworkers'])"
```

Keep 4 browser tabs open:
1. Spark Master UI: `http://localhost:8081` (2 active Workers)
2. MinIO Console: `http://localhost:9001` (`minicrm` / `minicrm123`, bucket `minicrm-datalake`)
3. MiniCRM App (`http://localhost:3000`, logged in as Workspace `ADMIN`)
4. JupyterLab (`http://localhost:8888/?token=minicrm`, notebooks in `work/crm14..crm19`)

---

## Live Demonstration Timeline

### Segment 1 (0:00 – 2:30): Cluster Architecture, Live SaaS Mutations & Outbox -> Kafka

1. Show **Spark Master UI (`:8081`)** confirming **Alive Workers: 2** (`worker` on `:8082` and `worker-2` on `:8083`, total 2 cores / 2 GiB).
2. In **MiniCRM (`:3000`)**, navigate to **Deals** and transition a deal to `WON` (and optionally show a `MEMBER` session blocked with `Restricted access` / `403` on `/analytics`).
3. Verify the transactional Go Outbox publisher (`cmd/outbox`) flushed the `source=REAL` `ActivityEvent` to Kafka `saas_events`:

   ```sh
   docker exec minicrm-postgres psql -U minicrm -d minicrm -c \
     "SELECT count(*) AS total_outbox, count(*) FILTER (WHERE published_at IS NULL) AS pending FROM event_outbox;"
   ```

4. Start a short synthetic `SIMULATED` burst (5s at 40 ev/s) so both `REAL` and `SIMULATED` streams sit on `saas_events`:

   ```sh
   PYTHONPATH=bigdata bigdata/producer/.venv/bin/python -m producer.main stream --brokers localhost:9094 --topic saas_events --rate 40 --duration 5
   ```

### Segment 2 (2:30 – 5:30): Structured Streaming, Medallion Delta Lake & Checkpoint Recovery

1. Run Kafka -> Bronze (`console` + MinIO JSON) and Bronze -> Silver/Quarantine (`--available-now`):

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/streaming/pipeline.py --available-now

   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/streaming/bronze_to_silver.py --available-now
   ```

   Point out the console micro-batch table, 10-minute watermark deduplication, and `REAL` vs `SIMULATED` partition isolation.
2. Run Gold Delta Lake aggregation & inspect `DESCRIBE HISTORY`:

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.spark:spark-sql-kafka-0-10_2.12:3.5.5,org.apache.hadoop:hadoop-aws:3.3.4,io.delta:delta-spark_2.12:3.3.3 \
     /opt/minicrm/bigdata/streaming/gold_aggregations.py --available-now
   ```

   Highlight `MERGE` operations in `kpi_tumbling_10m` and `kpi_sliding_10m_5m`, plus `MinIO Console (:9001)` showing `bronze/`, `silver/`, `quarantine/`, `gold/`, and `checkpoints/`. (Optionally reference `recovery_experiment.py` verifying zero duplicates across outage/restart).

### Segment 3 (5:30 – 8:00): GraphFrames Motifs & GraphX Distributed Algorithms

1. Execute GraphFrames (`graph_analytics.py`) and Scala GraphX (`GraphXAnalytics --partition-strategy EdgePartition2D --demo`):

   ```sh
   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages io.graphframes:graphframes-spark3_2.12:0.12.3,org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/graphs/graphframes/graph_analytics.py --snapshot-id crm19_v1

   docker exec minicrm-spark-master /opt/spark/bin/spark-submit \
     --master spark://spark-master:7077 --class com.minicrm.graphx.GraphXAnalytics --conf spark.jars.ivy=/tmp/.ivy2 \
     --packages org.apache.hadoop:hadoop-aws:3.3.4 \
     /opt/minicrm/bigdata/graphs/graphx/target/scala-2.12/minicrm-graphx_2.12-0.1.0.jar \
     --snapshot-id crm19_v1 --partition-strategy EdgePartition2D --demo
   ```

   Highlight:
   - GraphFrames motifs (`(u)-[e1]->(role); (role)-[e2]->(res)`), rejected cross-tenant relationships, and `REVIEW_SIGNAL` anomaly flags.
   - GraphX `PageRank`, `connectedComponents()`, `0` cross-tenant component leaks, and `degree_parity_mismatches = 0` against GraphFrames.

### Segment 4 (8:00 – 10:00): Exporter -> PostgreSQL -> Go Analytics API -> Next.js Dashboards

1. Run incremental PostgreSQL snapshot export:

   ```sh
   set -a && . ./bigdata/export/.env.example && set +a
   bigdata/export/.venv/bin/python -m bigdata.export.exporter --once
   ```

2. Open **`http://localhost:3000/analytics`** as Workspace `ADMIN`:
   - Inspect **REAL Workspace Snapshots**: freshness badge, KPI cards, tumbling/sliding/session time-series charts, interactive User->Role->Resource SVG graph, Vertex Inspector (`PageRank`, degrees, component ID), and Anomaly Review Signals.
   - Click **Academic Demo (SIMULATED)** and select a synthetic demo tenant from the dropdown to show strict provenance separation without touching Spark or MinIO from the browser.
