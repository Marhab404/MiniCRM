# CRM-24 — Big Data Academic Refactoring & Documentation Plan

## Objective

Simplify and reorganize `bigdata/` into a flat, clear, minimal structure aligned with the six academic project parts, write a comprehensive `bigdata/README.md` academic handbook, and create an Overleaf-compatible LaTeX report (`docs/rapport/rapport.tex` + `docs/rapport/assets/*`, strictly `<= 10` pages) preserving all algorithms, integrations, and verified experimental results.

## Execution Steps

1. **Setup:** Branch `CRM-24/bigdata-academic-refactoring`, register `CRM-24` (`In Progress`) on [board.md](../board.md), and create `CRM-24/{plan,progress}.md`.
2. **Flat `bigdata/` Refactor:** Consolidate duplicated code into `bigdata/common.py` and six cleanly named part modules (`part0_producer.py`, `part2_rdd_batch.py`, `part3_sql_dataframes.py`, `part4_kafka_streaming.py`, `part5_medallion_delta.py`, `part6_graphframes.py`), flatten `bigdata/graphx/` (`GraphXAnalytics.scala` + `GraphXAnalyticsSpec.scala`), flatten `bigdata/exporter.py`, and remove redundant nested directories (`producer/`, `batch/`, `streaming/`, `graphs/`, `export/`).
3. **Tests & Integration Verification:** Migrate tests cleanly into `bigdata/tests/`, update `infra/notebooks/*.ipynb` imports, update `bigdata/README.md`, `README.md`, and `docs/foundation/development.md`, and verify all Big Data, GraphX, Exporter, Go backend, and Next.js frontend tests pass.
4. **Overleaf Academic Report (`docs/rapport/`):** Copy verified assets into `docs/rapport/assets/` with descriptive names and author `docs/rapport/rapport.tex` (clean, self-contained, Overleaf-compilable, `<= 10` pages verified with TeX Live in Docker, no build artifacts committed).
5. **Closure:** Update `CRM-24/progress.md` (`PASS`) and `board.md` (`Done`), run `git diff --check`, push commits, and open PR for Owner review.
