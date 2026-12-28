# CRM-24 — Progress

**Status:** Done
**Branch:** `CRM-24/bigdata-academic-refactoring`

## Approval

The Project Owner approved the CRM-24 Big Data Academic Refactoring & Documentation plan ("Yes, implement this plan") on 2026-12-28.

## Execution History

| Task | Result |
| --- | --- |
| Flat Big Data consolidation (`bigdata/`) | Replaced nested `producer/`, `batch/`, `streaming/`, `graphs/`, `export/` folders with clear academic modules: `common.py`, `part0_producer.py`, `part2_rdd_batch.py`, `part3_sql_dataframes.py`, `part4_kafka_streaming.py`, `part5_medallion_delta.py`, `part6_graphframes.py`, `exporter.py`, unified `.env.example`, and unified `requirements*.txt`. |
| Flattened Scala GraphX project (`bigdata/graphx/`) | Consolidated GraphX source and tests into `bigdata/graphx/{build.sbt,src/main/scala/GraphXAnalytics.scala,src/test/scala/GraphXAnalyticsSpec.scala}` keeping full `GraphX` parity, `EdgePartition2D`, PageRank, Connected Components, and anomaly outputs. |
| Unified tests, notebooks & documentation | Added `bigdata/tests/` (`test_producer.py`, `test_part2_rdd.py`, `test_part3_sql.py`, `test_part4_streaming.py`, `test_part5_delta.py`, `test_part6_graphframes.py`, `test_exporter.py`); updated `infra/notebooks/crm14..crm19.ipynb`, `bigdata/README.md`, `README.md`, `docs/foundation/development.md`, and `.gitignore`. |
| Cleanup legacy academic artifacts | Removed `docs/academic/`, `docs/implementations/CRM-23/evidence/`, and `docs/implementations/CRM-23/demo_guide.md` on this branch and cleaned references in foundation docs. |
| Overleaf academic report (`docs/rapport/`) | Created self-contained `docs/rapport/rapport.tex` (`<= 10` pages) and relative image assets in `docs/rapport/assets/` using verified measurements and screenshots. |

## Verification

| Check | Outcome |
| --- | --- |
| `PYTHONPATH=. bigdata/.venv/bin/pytest -q bigdata/tests/test_producer.py bigdata/tests/test_exporter.py` | **PASS** (4 passed) |
| Spark cluster tests (`test_part2_rdd`, `test_part3_sql`, `test_part4_streaming`) | **PASS** (3 passed) |
| Spark Delta Lake test (`test_part5_delta`) | **PASS** (1 passed) |
| Spark GraphFrames test (`test_part6_graphframes`) | **PASS** (1 passed) |
| Scala GraphX SBT (`sbt test package`) | **PASS** (2/2 ScalaTest specs passed; JAR built) |
| Live GraphFrames -> GraphX -> `exporter.py --once --full-refresh` | **PASS** (`449` vertices, `944` edges, `0` degree parity mismatches, `423` snapshots processed, `0` synthetic collisions) |
| Backend Go (`go vet ./... && go test -race ./internal/plugs/analytics/... ./internal/core/...`) | **PASS** (`ok`) |
| Frontend (`pnpm lint && pnpm typecheck`) | **PASS** (`biome check .`, `tsc --noEmit`) |
