from __future__ import annotations

from collections import defaultdict
from datetime import datetime, timezone
import json
import logging
import os
from typing import Any, Dict, List, Optional, Tuple
from urllib.parse import urlparse

import pyarrow as pa
import pyarrow.fs as pafs
import pyarrow.parquet as pq

try:
    from deltalake import DeltaTable

    HAS_DELTALAKE = True
except ImportError:
    HAS_DELTALAKE = False

from bigdata.export.contract import (
    GOLD_METRIC_KEYS,
    SNAPSHOT_WINDOW_SENTINEL,
    AnalyticsSnapshot,
    ExporterConfig,
    ensure_utc,
    normalize_uuid,
)

logger = logging.getLogger("minicrm.export.readers")


def _parse_uri(path: str) -> Tuple[str, str]:
    if path.startswith(("s3a://", "s3://")):
        parsed = urlparse(path)
        bucket_and_key = f"{parsed.netloc}{parsed.path}".lstrip("/")
        return "s3", bucket_and_key.rstrip("/")
    if path.startswith("file://"):
        return "local", urlparse(path).path.rstrip("/")
    return "local", path.rstrip("/")


def build_filesystem(path: str, config: ExporterConfig) -> Tuple[pafs.FileSystem, str]:
    """Return a PyArrow FileSystem and normalized path for MinIO S3 or local storage."""
    kind, norm_path = _parse_uri(path)
    if kind == "s3":
        parsed_ep = urlparse(config.minio_endpoint)
        scheme = parsed_ep.scheme or "http"
        endpoint = parsed_ep.netloc or config.minio_endpoint
        fs = pafs.S3FileSystem(
            access_key=config.minio_access_key,
            secret_key=config.minio_secret_key,
            endpoint_override=endpoint,
            scheme=scheme,
            force_virtual_addressing=False,
        )
        return fs, norm_path
    return pafs.LocalFileSystem(), norm_path


def _list_files_recursive(fs: pafs.FileSystem, base_path: str, suffix: str) -> List[pafs.FileInfo]:
    info = fs.get_file_info(base_path)
    if info.type == pafs.FileType.NotFound:
        return []
    selector = pafs.FileSelector(base_path, recursive=True, allow_not_found=True)
    return [
        entry
        for entry in fs.get_file_info(selector)
        if entry.type == pafs.FileType.File and entry.path.endswith(suffix)
    ]


def _max_mtime(files: List[pafs.FileInfo]) -> datetime:
    mtimes = [ensure_utc(f.mtime) for f in files if f.mtime is not None]
    if not mtimes:
        return datetime.now(timezone.utc)
    return max(mtimes)


def _read_delta_via_log(fs: pafs.FileSystem, base_path: str) -> Optional[Tuple[pa.Table, datetime]]:
    log_dir = f"{base_path}/_delta_log"
    log_files = sorted(_list_files_recursive(fs, log_dir, ".json"), key=lambda f: f.path)
    if not log_files:
        return None

    active_files: Dict[str, int] = {}
    latest_ts: Optional[datetime] = None

    for lf in log_files:
        with fs.open_input_file(lf.path) as fh:
            for line in fh.readall().decode("utf-8").splitlines():
                if not line.strip():
                    continue
                entry = json.loads(line)
                if "add" in entry:
                    rel = entry["add"]["path"]
                    active_files[rel] = int(entry["add"].get("modificationTime", 0))
                elif "remove" in entry:
                    active_files.pop(entry["remove"]["path"], None)
                elif "commitInfo" in entry and entry["commitInfo"].get("timestamp"):
                    ts = datetime.fromtimestamp(entry["commitInfo"]["timestamp"] / 1000.0, tz=timezone.utc)
                    latest_ts = ts if latest_ts is None or ts > latest_ts else latest_ts

    if not active_files:
        return None

    tables = [pq.read_table(f"{base_path}/{rel}", filesystem=fs) for rel in sorted(active_files)]
    combined = pa.concat_tables(tables, promote_options="default") if len(tables) > 1 else tables[0]
    fallback_ts = latest_ts or _max_mtime(log_files)
    return combined, fallback_ts


def read_table_with_timestamp(
    path: str,
    config: ExporterConfig,
    *,
    is_delta: bool = False,
) -> Optional[Tuple[pa.Table, datetime]]:
    """Load a Delta Lake or Parquet dataset from MinIO S3 or local disk alongside freshness timestamp."""
    fs, norm_path = build_filesystem(path, config)
    info = fs.get_file_info(norm_path)
    if info.type == pafs.FileType.NotFound:
        return None

    if is_delta:
        delta_log_info = fs.get_file_info(f"{norm_path}/_delta_log")
        if delta_log_info.type != pafs.FileType.NotFound:
            if HAS_DELTALAKE:
                try:
                    kind, _ = _parse_uri(path)
                    if kind == "s3":
                        s3_uri = f"s3://{norm_path}"
                        parsed_ep = urlparse(config.minio_endpoint)
                        allow_http = "true" if (parsed_ep.scheme or "http") == "http" else "false"
                        dt = DeltaTable(
                            s3_uri,
                            storage_options={
                                "AWS_ACCESS_KEY_ID": config.minio_access_key,
                                "AWS_SECRET_ACCESS_KEY": config.minio_secret_key,
                                "AWS_ENDPOINT_URL": config.minio_endpoint,
                                "AWS_ALLOW_HTTP": allow_http,
                                "AWS_REGION": "us-east-1",
                                "AWS_S3_ALLOW_UNSAFE_RENAME": "true",
                            },
                        )
                    else:
                        dt = DeltaTable(norm_path)
                    table = dt.to_pyarrow_table()
                    history = dt.history(limit=1)
                    ts_ms = history[0].get("timestamp") if history else None
                    gen_ts = (
                        datetime.fromtimestamp(ts_ms / 1000.0, tz=timezone.utc)
                        if ts_ms is not None
                        else datetime.now(timezone.utc)
                    )
                    return table, gen_ts
                except Exception as exc:  # noqa: BLE001
                    logger.debug("deltalake fallback to _delta_log reader for %s: %s", path, exc)
            return _read_delta_via_log(fs, norm_path)

    parquet_files = _list_files_recursive(fs, norm_path, ".parquet")
    if not parquet_files:
        return None
    table = pq.read_table(norm_path, filesystem=fs)
    return table, _max_mtime(parquet_files)


def _safe_tenant(raw: Any) -> Optional[str]:
    try:
        return normalize_uuid(raw)
    except ValueError:
        return None


def _read_parquet_rows(path: str, config: ExporterConfig) -> Tuple[List[Dict[str, Any]], Optional[datetime]]:
    res = read_table_with_timestamp(path, config, is_delta=False)
    if res is None:
        return [], None
    table, mtime = res
    return table.to_pylist(), mtime


def read_gold_snapshots(config: ExporterConfig) -> Tuple[List[AnalyticsSnapshot], int]:
    """Read CRM-18 Gold Delta windowed KPIs and map to standardized AnalyticsSnapshot objects."""
    snapshots: List[AnalyticsSnapshot] = []
    skipped = 0
    base = config.gold_base_path.rstrip("/")

    for window_dir, metric_key in GOLD_METRIC_KEYS.items():
        table_path = f"{base}/kpi_{window_dir}"
        res = read_table_with_timestamp(table_path, config, is_delta=True)
        if res is None:
            logger.info("Gold table not present, skipping: %s", table_path)
            continue

        table, delta_ts = res
        for row in table.to_pylist():
            tid = _safe_tenant(row.get("tenant_id"))
            source = str(row.get("source") or "").strip().upper()
            if tid is None or source not in ("REAL", "SIMULATED"):
                skipped += 1
                continue

            generated_at = ensure_utc(row["updated_at"]) if row.get("updated_at") is not None else delta_ts
            ev_date = row.get("event_date")
            metric_value = {
                "window_type": row.get("window_type") or window_dir,
                "event_date": ev_date.isoformat() if hasattr(ev_date, "isoformat") else str(ev_date or ""),
                "event_count": int(row.get("event_count") or 0),
                "success_count": int(row.get("success_count") or 0),
                "failure_count": int(row.get("failure_count") or 0),
                "denied_count": int(row.get("denied_count") or 0),
                "success_rate_pct": float(row.get("success_rate_pct") or 0.0),
                "error_rate_pct": float(row.get("error_rate_pct") or 0.0),
                "avg_duration_ms": float(row.get("avg_duration_ms") or 0.0),
                "throughput_events_per_sec": float(row.get("throughput_events_per_sec") or 0.0),
                "active_users": int(row.get("active_users") or 0),
            }
            snapshots.append(
                AnalyticsSnapshot(
                    tenant_id=tid,
                    source=source,
                    metric_key=metric_key,
                    window_start=ensure_utc(row["window_start"]),
                    window_end=ensure_utc(row["window_end"]),
                    metric_value=metric_value,
                    generated_at=generated_at,
                )
            )
    return snapshots, skipped


def _aggregate_anomalies(
    rows: List[Dict[str, Any]],
    *,
    metric_key: str,
    snapshot_id: str,
    generated_at: datetime,
) -> Tuple[List[AnalyticsSnapshot], int]:
    grouped: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    skipped = 0
    for row in rows:
        tid = _safe_tenant(row.get("tenant_id"))
        source = str(row.get("source") or "").strip().upper()
        if tid is None or source not in ("REAL", "SIMULATED"):
            skipped += 1
            continue
        grouped[(source, tid)].append(row)

    out: List[AnalyticsSnapshot] = []
    for (source, tid), items in sorted(grouped.items()):
        by_type: Dict[str, int] = defaultdict(int)
        signals = []
        for item in items:
            stype = str(item.get("signal_type") or "UNKNOWN")
            by_type[stype] += 1
            if len(signals) < 25:
                signals.append(
                    {
                        "signal_id": item.get("signal_id"),
                        "signal_type": stype,
                        "severity": item.get("severity"),
                        "vertex_id": item.get("vertex_id"),
                        "entity_id": item.get("entity_id"),
                        "metric_value": int(item.get("metric_value") or 0),
                        "details": item.get("details"),
                    }
                )
        out.append(
            AnalyticsSnapshot(
                tenant_id=tid,
                source=source,
                metric_key=metric_key,
                window_start=SNAPSHOT_WINDOW_SENTINEL,
                window_end=SNAPSHOT_WINDOW_SENTINEL,
                metric_value={
                    "snapshot_id": snapshot_id,
                    "classification": "REVIEW_SIGNAL",
                    "total_signals": len(items),
                    "by_signal_type": dict(sorted(by_type.items())),
                    "signals": signals,
                },
                generated_at=generated_at,
            )
        )
    return out, skipped


def read_graphframes_snapshots(config: ExporterConfig) -> Tuple[List[AnalyticsSnapshot], int]:
    """Read CRM-19 GraphFrames degrees, motifs, and anomaly Parquet outputs."""
    snap_id = config.graph_snapshot_id
    base = f"{config.graphframes_base_path.rstrip('/')}/snapshots/{snap_id}/analytics"
    deg_rows, deg_ts = _read_parquet_rows(f"{base}/degrees", config)
    motif_rows, motif_ts = _read_parquet_rows(f"{base}/motifs", config)
    anom_rows, anom_ts = _read_parquet_rows(f"{base}/anomalies", config)

    if not deg_rows and not motif_rows and not anom_rows:
        logger.info("GraphFrames snapshot not present, skipping: %s", base)
        return [], 0

    timestamps = [ts for ts in (deg_ts, motif_ts, anom_ts) if ts is not None]
    gen_ts = max(timestamps) if timestamps else datetime.now(timezone.utc)

    snapshots: List[AnalyticsSnapshot] = []
    skipped = 0

    deg_by_scope: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    for r in deg_rows:
        tid = _safe_tenant(r.get("tenant_id"))
        source = str(r.get("source") or "").strip().upper()
        if tid is None or source not in ("REAL", "SIMULATED"):
            skipped += 1
            continue
        deg_by_scope[(source, tid)].append(r)

    motif_by_scope: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    for r in motif_rows:
        tid = _safe_tenant(r.get("tenant_id"))
        source = str(r.get("source") or "").strip().upper()
        if tid is not None and source in ("REAL", "SIMULATED"):
            motif_by_scope[(source, tid)].append(r)

    for (source, tid), rows in sorted(deg_by_scope.items()):
        vtypes: Dict[str, int] = defaultdict(int)
        degrees = []
        distinct_users_accessed = 0
        for r in rows:
            vtypes[str(r.get("vertex_type") or "UNKNOWN")] += 1
            degrees.append(int(r.get("degree") or 0))
            distinct_users_accessed += int(r.get("accessed_distinct_users") or 0)

        m_rows = motif_by_scope.get((source, tid), [])
        auth_motifs = sum(1 for m in m_rows if bool(m.get("is_authorized_for_role")))
        snapshots.append(
            AnalyticsSnapshot(
                tenant_id=tid,
                source=source,
                metric_key="graphframes.summary",
                window_start=SNAPSHOT_WINDOW_SENTINEL,
                window_end=SNAPSHOT_WINDOW_SENTINEL,
                metric_value={
                    "snapshot_id": snap_id,
                    "total_vertices": len(rows),
                    "vertex_counts": dict(sorted(vtypes.items())),
                    "avg_degree": round(sum(degrees) / len(degrees), 2) if degrees else 0.0,
                    "max_degree": max(degrees) if degrees else 0,
                    "total_accessed_distinct_users": distinct_users_accessed,
                    "total_motifs": len(m_rows),
                    "authorized_motifs": auth_motifs,
                    "unauthorized_motifs": len(m_rows) - auth_motifs,
                },
                generated_at=gen_ts,
            )
        )

    anom_snaps, anom_skipped = _aggregate_anomalies(
        anom_rows,
        metric_key="graphframes.anomalies",
        snapshot_id=snap_id,
        generated_at=anom_ts or gen_ts,
    )
    return snapshots + anom_snaps, skipped + anom_skipped


def read_graphx_snapshots(config: ExporterConfig) -> Tuple[List[AnalyticsSnapshot], int]:
    """Read CRM-20 GraphX connected components, PageRank, comparison, and anomaly Parquet outputs."""
    snap_id = config.graph_snapshot_id
    base = f"{config.graphx_base_path.rstrip('/')}/snapshots/{snap_id}/analytics"
    deg_rows, deg_ts = _read_parquet_rows(f"{base}/degrees", config)
    cc_rows, cc_ts = _read_parquet_rows(f"{base}/connected_components", config)
    pr_rows, pr_ts = _read_parquet_rows(f"{base}/pagerank", config)
    anom_rows, anom_ts = _read_parquet_rows(f"{base}/anomalies", config)
    cmp_rows, _ = _read_parquet_rows(f"{base}/comparison", config)
    bench_rows, _ = _read_parquet_rows(f"{base}/benchmarks", config)

    if not deg_rows and not cc_rows and not pr_rows and not anom_rows:
        logger.info("GraphX snapshot not present, skipping: %s", base)
        return [], 0

    timestamps = [ts for ts in (deg_ts, cc_ts, pr_ts, anom_ts) if ts is not None]
    gen_ts = max(timestamps) if timestamps else datetime.now(timezone.utc)

    snapshots: List[AnalyticsSnapshot] = []
    skipped = 0

    deg_by_scope: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    for r in deg_rows:
        tid = _safe_tenant(r.get("tenant_id"))
        source = str(r.get("source") or "").strip().upper()
        if tid is None or source not in ("REAL", "SIMULATED"):
            skipped += 1
            continue
        deg_by_scope[(source, tid)].append(r)

    cc_by_scope: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    for r in cc_rows:
        tid = _safe_tenant(r.get("tenant_id"))
        source = str(r.get("source") or "").strip().upper()
        if tid is not None and source in ("REAL", "SIMULATED"):
            cc_by_scope[(source, tid)].append(r)

    pr_by_scope: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    for r in pr_rows:
        tid = _safe_tenant(r.get("tenant_id"))
        source = str(r.get("source") or "").strip().upper()
        if tid is not None and source in ("REAL", "SIMULATED"):
            pr_by_scope[(source, tid)].append(r)

    cmp_mismatches_by_scope: Dict[Tuple[str, str], int] = defaultdict(int)
    for r in cmp_rows:
        tid = _safe_tenant(r.get("tenant_id"))
        source = str(r.get("source") or "").strip().upper()
        if tid is not None and source in ("REAL", "SIMULATED") and not bool(r.get("degree_match")):
            cmp_mismatches_by_scope[(source, tid)] += 1

    bench_meta = bench_rows[0] if bench_rows else {}

    for (source, tid), rows in sorted(deg_by_scope.items()):
        cc_items = cc_by_scope.get((source, tid), [])
        comp_ids = {int(c["component_id"]) for c in cc_items if c.get("component_id") is not None}
        max_comp_size = max((int(c.get("component_size") or 0) for c in cc_items), default=0)

        pr_items = sorted(
            pr_by_scope.get((source, tid), []),
            key=lambda p: (-float(p.get("pagerank_score") or 0.0), str(p.get("id") or "")),
        )[:5]
        top_pr = [
            {
                "vertex_type": p.get("vertex_type"),
                "entity_id": p.get("entity_id"),
                "pagerank_score": round(float(p.get("pagerank_score") or 0.0), 6),
            }
            for p in pr_items
        ]

        snapshots.append(
            AnalyticsSnapshot(
                tenant_id=tid,
                source=source,
                metric_key="graphx.summary",
                window_start=SNAPSHOT_WINDOW_SENTINEL,
                window_end=SNAPSHOT_WINDOW_SENTINEL,
                metric_value={
                    "snapshot_id": snap_id,
                    "total_vertices": len(rows),
                    "connected_component_count": len(comp_ids),
                    "max_component_size": max_comp_size,
                    "top_pagerank_vertices": top_pr,
                    "degree_parity_mismatches": cmp_mismatches_by_scope.get((source, tid), 0),
                    "partition_strategy": bench_meta.get("partition_strategy"),
                },
                generated_at=gen_ts,
            )
        )

    anom_snaps, anom_skipped = _aggregate_anomalies(
        anom_rows,
        metric_key="graphx.anomalies",
        snapshot_id=snap_id,
        generated_at=anom_ts or gen_ts,
    )
    return snapshots + anom_snaps, skipped + anom_skipped


def read_graph_topology_snapshots(
    config: ExporterConfig,
    *,
    max_nodes: int = 80,
    max_edges: int = 200,
) -> Tuple[List[AnalyticsSnapshot], int]:
    """Build bounded tenant-scoped graph.topology snapshots from GraphFrames & GraphX outputs."""
    snap_id = config.graph_snapshot_id
    gf_snap = f"{config.graphframes_base_path.rstrip('/')}/snapshots/{snap_id}"
    gx_snap = f"{config.graphx_base_path.rstrip('/')}/snapshots/{snap_id}/analytics"

    v_rows, v_ts = _read_parquet_rows(f"{gf_snap}/vertices", config)
    e_rows, e_ts = _read_parquet_rows(f"{gf_snap}/edges", config)
    if not v_rows:
        return [], 0

    deg_rows, deg_ts = _read_parquet_rows(f"{gf_snap}/analytics/degrees", config)
    cc_rows, cc_ts = _read_parquet_rows(f"{gx_snap}/connected_components", config)
    pr_rows, pr_ts = _read_parquet_rows(f"{gx_snap}/pagerank", config)

    timestamps = [ts for ts in (v_ts, e_ts, deg_ts, cc_ts, pr_ts) if ts is not None]
    gen_ts = max(timestamps) if timestamps else datetime.now(timezone.utc)

    deg_by_id = {str(r["id"]): r for r in deg_rows if r.get("id")}
    cc_by_id = {str(r["id"]): r for r in cc_rows if r.get("id")}
    pr_by_id = {str(r["id"]): r for r in pr_rows if r.get("id")}

    v_by_scope: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    skipped = 0
    for r in v_rows:
        tid = _safe_tenant(r.get("tenant_id"))
        source = str(r.get("source") or "").strip().upper()
        if tid is None or source not in ("REAL", "SIMULATED"):
            skipped += 1
            continue
        v_by_scope[(source, tid)].append(r)

    e_by_scope: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    for r in e_rows:
        tid = _safe_tenant(r.get("tenant_id"))
        source = str(r.get("source") or "").strip().upper()
        if tid is not None and source in ("REAL", "SIMULATED"):
            e_by_scope[(source, tid)].append(r)

    snapshots: List[AnalyticsSnapshot] = []
    for (source, tid), raw_nodes in sorted(v_by_scope.items()):
        enriched_nodes = []
        resource_types = set()
        for v in raw_nodes:
            vid = str(v["id"])
            deg = deg_by_id.get(vid, {})
            cc = cc_by_id.get(vid, {})
            pr = pr_by_id.get(vid, {})
            rtype = v.get("resource_type")
            if rtype:
                resource_types.add(str(rtype))
            enriched_nodes.append(
                {
                    "id": vid,
                    "vertex_type": str(v.get("vertex_type") or "UNKNOWN"),
                    "entity_id": str(v.get("entity_id") or ""),
                    "resource_type": str(rtype) if rtype else None,
                    "label": str(v.get("label") or v.get("entity_id") or vid),
                    "in_degree": int(deg.get("in_degree") or 0),
                    "out_degree": int(deg.get("out_degree") or 0),
                    "degree": int(deg.get("degree") or 0),
                    "accessed_distinct_users": int(deg.get("accessed_distinct_users") or 0),
                    "assigned_role_count": int(deg.get("assigned_role_count") or 0),
                    "component_id": str(cc["component_id"]) if cc.get("component_id") is not None else None,
                    "pagerank_score": round(float(pr.get("pagerank_score") or 0.0), 6),
                }
            )

        enriched_nodes.sort(key=lambda n: (-n["degree"], -n["pagerank_score"], n["id"]))
        selected_nodes = enriched_nodes[:max_nodes]
        selected_ids = {n["id"] for n in selected_nodes}

        raw_edges = e_by_scope.get((source, tid), [])
        selected_edges = []
        actions = set()
        for e in raw_edges:
            src = str(e.get("src") or "")
            dst = str(e.get("dst") or "")
            edge_actions = [str(a) for a in (e.get("actions") or []) if a]
            allowed_actions = [str(a) for a in (e.get("allowed_actions") or []) if a]
            actions.update(edge_actions)
            actions.update(allowed_actions)
            if src in selected_ids and dst in selected_ids:
                selected_edges.append(
                    {
                        "src": src,
                        "dst": dst,
                        "relationship": str(e.get("relationship") or ""),
                        "is_authorized_edge": bool(e.get("is_authorized_edge")),
                        "event_count": int(e.get("event_count") or 0),
                        "actions": sorted(edge_actions or allowed_actions),
                    }
                )
        selected_edges.sort(key=lambda e: (-e["event_count"], e["relationship"], e["src"], e["dst"]))
        selected_edges = selected_edges[:max_edges]

        snapshots.append(
            AnalyticsSnapshot(
                tenant_id=tid,
                source=source,
                metric_key="graph.topology",
                window_start=SNAPSHOT_WINDOW_SENTINEL,
                window_end=SNAPSHOT_WINDOW_SENTINEL,
                metric_value={
                    "snapshot_id": snap_id,
                    "truncated": len(enriched_nodes) > len(selected_nodes) or len(raw_edges) > len(selected_edges),
                    "total_nodes": len(enriched_nodes),
                    "total_edges": len(raw_edges),
                    "resource_types": sorted(resource_types),
                    "actions": sorted(actions),
                    "nodes": selected_nodes,
                    "edges": selected_edges,
                },
                generated_at=gen_ts,
            )
        )

    return snapshots, skipped


def collect_all_snapshots(config: ExporterConfig) -> Tuple[List[AnalyticsSnapshot], Dict[str, Any]]:
    """Collect snapshots across Gold (CRM-18), GraphFrames (CRM-19), and GraphX (CRM-20)."""
    gold_snaps, gold_skipped = read_gold_snapshots(config)
    gf_snaps, gf_skipped = read_graphframes_snapshots(config)
    gx_snaps, gx_skipped = read_graphx_snapshots(config)
    topo_snaps, topo_skipped = read_graph_topology_snapshots(config)

    all_snaps = gold_snaps + gf_snaps + gx_snaps + topo_snaps
    stats = {
        "gold_loaded": len(gold_snaps),
        "graphframes_loaded": len(gf_snaps),
        "graphx_loaded": len(gx_snaps),
        "graph_topology_loaded": len(topo_snaps),
        "skipped_invalid_source_rows": gold_skipped + gf_skipped + gx_skipped + topo_skipped,
    }
    return all_snaps, stats
