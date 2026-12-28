from __future__ import annotations

import argparse
from collections import defaultdict
from dataclasses import dataclass
from datetime import datetime, timezone
import json
import logging
import os
from pathlib import Path
import random
import signal
import sys
import time
from typing import Any, Callable, Dict, Iterable, List, Mapping, Optional, Tuple, TypeVar
from urllib.parse import urlparse
import uuid

import psycopg
import pyarrow as pa
import pyarrow.fs as pafs
import pyarrow.parquet as pq

try:
    from deltalake import DeltaTable
    HAS_DELTALAKE = True
except ImportError:
    DeltaTable = None
    HAS_DELTALAKE = False

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

logger = logging.getLogger("minicrm.exporter")
T = TypeVar("T")

VALID_SOURCES: Tuple[str, ...] = ("REAL", "SIMULATED")
SNAPSHOT_WINDOW_SENTINEL = datetime(1970, 1, 1, 0, 0, 0, tzinfo=timezone.utc)
GOLD_METRIC_KEYS: Dict[str, str] = {
    "tumbling_10m": "gold.kpi_tumbling_10m",
    "sliding_10m_5m": "gold.kpi_sliding_10m_5m",
    "session_5m": "gold.kpi_session_5m",
}

UPSERT_SNAPSHOT_SQL = """
INSERT INTO analytics_snapshots (
    tenant_id, source, metric_key, window_start, window_end, metric_value, generated_at
)
VALUES (%s::uuid, %s, %s, %s, %s, %s::jsonb, %s)
ON CONFLICT (tenant_id, source, metric_key, window_start, window_end)
DO UPDATE SET
    metric_value = EXCLUDED.metric_value,
    generated_at = EXCLUDED.generated_at
WHERE EXCLUDED.generated_at > analytics_snapshots.generated_at
RETURNING id
"""


def normalize_uuid(value: Any) -> str:
    return str(uuid.UUID(str(value).strip())).lower()


def ensure_utc(value: Any) -> datetime:
    if isinstance(value, datetime):
        return value.replace(tzinfo=timezone.utc) if value.tzinfo is None else value.astimezone(timezone.utc)
    if isinstance(value, str):
        dt = datetime.fromisoformat(value.strip().replace("Z", "+00:00"))
        return dt.replace(tzinfo=timezone.utc) if dt.tzinfo is None else dt.astimezone(timezone.utc)
    raise ValueError(f"Expected datetime or ISO timestamp string, got {value!r}")


@dataclass(frozen=True)
class AnalyticsSnapshot:
    """Normalized PostgreSQL analytics_snapshots row aligned with CRM-22 repository queries."""
    tenant_id: str
    source: str
    metric_key: str
    window_start: datetime
    window_end: datetime
    metric_value: Dict[str, Any]
    generated_at: datetime

    def __post_init__(self) -> None:
        src = str(self.source or "").strip().upper()
        if src not in VALID_SOURCES:
            raise ValueError(f"Invalid snapshot source {self.source!r}; expected REAL or SIMULATED")
        if not str(self.metric_key or "").strip():
            raise ValueError("metric_key must be non-empty")
        ws, we = ensure_utc(self.window_start), ensure_utc(self.window_end)
        if we < ws:
            raise ValueError("window_end must be >= window_start")
        object.__setattr__(self, "tenant_id", normalize_uuid(self.tenant_id))
        object.__setattr__(self, "source", src)
        object.__setattr__(self, "metric_key", str(self.metric_key).strip())
        object.__setattr__(self, "window_start", ws)
        object.__setattr__(self, "window_end", we)
        object.__setattr__(self, "generated_at", ensure_utc(self.generated_at))

    def identity_key(self) -> Tuple[str, str, str, datetime, datetime]:
        return (self.tenant_id, self.source, self.metric_key, self.window_start, self.window_end)

    def metric_json(self) -> str:
        return json.dumps(self.metric_value, sort_keys=True, separators=(",", ":"), default=str)


@dataclass(frozen=True)
class ExporterConfig:
    db_url: str
    minio_endpoint: str = "http://localhost:9000"
    minio_access_key: str = "minicrm"
    minio_secret_key: str = "minicrm123"
    gold_base_path: str = "s3a://minicrm-datalake/gold"
    graphframes_base_path: str = "s3a://minicrm-datalake/graphs/graphframes"
    graphx_base_path: str = "s3a://minicrm-datalake/graphs/graphx"
    graph_snapshot_id: str = "latest"
    interval_seconds: float = 30.0
    batch_size: int = 500
    max_retries: int = 3
    retry_base_seconds: float = 1.0
    retry_max_seconds: float = 10.0

    @classmethod
    def from_env(cls, overrides: Optional[Mapping[str, Any]] = None) -> "ExporterConfig":
        ov = dict(overrides or {})
        db_url = ov.get("db_url") or os.getenv("ANALYTICS_DB_URL", "").strip()
        if not db_url:
            raise ValueError("ANALYTICS_DB_URL is required (e.g. postgres://minicrm_analytics_exporter:...@localhost:5433/minicrm)")
        return cls(
            db_url=db_url,
            minio_endpoint=(ov.get("minio_endpoint") or os.getenv("MINIO_ENDPOINT", "http://localhost:9000")).strip(),
            minio_access_key=(ov.get("minio_access_key") or os.getenv("MINIO_ACCESS_KEY", "minicrm")).strip(),
            minio_secret_key=(ov.get("minio_secret_key") or os.getenv("MINIO_SECRET_KEY", "minicrm123")).strip(),
            gold_base_path=(ov.get("gold_base_path") or os.getenv("GOLD_BASE_PATH", "s3a://minicrm-datalake/gold")).strip(),
            graphframes_base_path=(ov.get("graphframes_base_path") or os.getenv("GRAPHFRAMES_BASE_PATH", "s3a://minicrm-datalake/graphs/graphframes")).strip(),
            graphx_base_path=(ov.get("graphx_base_path") or os.getenv("GRAPHX_BASE_PATH", "s3a://minicrm-datalake/graphs/graphx")).strip(),
            graph_snapshot_id=(ov.get("graph_snapshot_id") or os.getenv("GRAPH_SNAPSHOT_ID", "latest")).strip(),
            interval_seconds=float(ov.get("interval_seconds") or os.getenv("EXPORT_INTERVAL_SECONDS", "30")),
            batch_size=int(ov.get("batch_size") or os.getenv("EXPORT_BATCH_SIZE", "500")),
            max_retries=int(ov.get("max_retries") or os.getenv("EXPORT_MAX_RETRIES", "3")),
            retry_base_seconds=float(ov.get("retry_base_seconds") or os.getenv("EXPORT_RETRY_BASE_SECONDS", "1.0")),
            retry_max_seconds=float(ov.get("retry_max_seconds") or os.getenv("EXPORT_RETRY_MAX_SECONDS", "10.0")),
        )


# ── MinIO S3A & Delta / Parquet Readers ──────────────────────────────────────

def _parse_uri(path: str) -> Tuple[str, str]:
    cleaned = path.strip()
    if cleaned.startswith(("s3a://", "s3://")):
        return "s3", cleaned.split("://", 1)[1].strip("/")
    return "local", os.path.abspath(cleaned[7:] if cleaned.startswith("file://") else cleaned)


def build_filesystem(path: str, config: ExporterConfig) -> Tuple[pafs.FileSystem, str]:
    kind, norm = _parse_uri(path)
    if kind == "local":
        return pafs.LocalFileSystem(), norm
    ep = urlparse(config.minio_endpoint)
    return (
        pafs.S3FileSystem(
            access_key=config.minio_access_key,
            secret_key=config.minio_secret_key,
            endpoint_override=ep.netloc or ep.path,
            scheme=ep.scheme or "http",
            allow_bucket_creation=False,
        ),
        norm,
    )


def _list_files(fs: pafs.FileSystem, path: str, suffix: str) -> List[pafs.FileInfo]:
    if fs.get_file_info(path).type == pafs.FileType.NotFound:
        return []
    return [f for f in fs.get_file_info(pafs.FileSelector(path, recursive=True)) if f.type == pafs.FileType.File and f.path.endswith(suffix)]


def _read_table(path: str, config: ExporterConfig, *, is_delta: bool = False) -> Optional[Tuple[pa.Table, datetime]]:
    fs, norm = build_filesystem(path, config)
    if fs.get_file_info(norm).type == pafs.FileType.NotFound:
        return None
    if is_delta and fs.get_file_info(f"{norm}/_delta_log").type != pafs.FileType.NotFound:
        if HAS_DELTALAKE:
            try:
                kind, _ = _parse_uri(path)
                if kind == "s3":
                    allow_http = "true" if (urlparse(config.minio_endpoint).scheme or "http") == "http" else "false"
                    dt = DeltaTable(
                        f"s3://{norm}",
                        storage_options={"AWS_ACCESS_KEY_ID": config.minio_access_key, "AWS_SECRET_ACCESS_KEY": config.minio_secret_key, "AWS_ENDPOINT_URL": config.minio_endpoint, "AWS_ALLOW_HTTP": allow_http, "AWS_REGION": "us-east-1", "AWS_S3_ALLOW_UNSAFE_RENAME": "true"},
                    )
                else:
                    dt = DeltaTable(norm)
                hist = dt.history(limit=1)
                ts_ms = hist[0].get("timestamp") if hist else None
                return dt.to_pyarrow_table(), (datetime.fromtimestamp(ts_ms / 1000.0, tz=timezone.utc) if ts_ms is not None else datetime.now(timezone.utc))
            except Exception as exc:  # noqa: BLE001
                logger.debug("Delta log fallback for %s: %s", path, exc)

        log_files = sorted(_list_files(fs, f"{norm}/_delta_log", ".json"), key=lambda f: f.path)
        active: set[str] = set()
        latest_ts: Optional[datetime] = None
        for lf in log_files:
            with fs.open_input_file(lf.path) as fh:
                for line in fh.readall().decode("utf-8").splitlines():
                    if not line.strip():
                        continue
                    entry = json.loads(line)
                    if "add" in entry and entry["add"].get("path"):
                        active.add(entry["add"]["path"])
                    elif "remove" in entry and entry["remove"].get("path"):
                        active.discard(entry["remove"]["path"])
                    elif "commitInfo" in entry and entry["commitInfo"].get("timestamp"):
                        ts = datetime.fromtimestamp(entry["commitInfo"]["timestamp"] / 1000.0, tz=timezone.utc)
                        latest_ts = ts if latest_ts is None or ts > latest_ts else latest_ts
        if not active:
            return None
        tables = [pq.read_table(f"{norm}/{rel}", filesystem=fs) for rel in sorted(active)]
        mtimes = [f.mtime for f in log_files if f.mtime is not None]
        return (pa.concat_tables(tables, promote_options="default") if len(tables) > 1 else tables[0]), (latest_ts or (ensure_utc(max(mtimes)) if mtimes else datetime.now(timezone.utc)))

    pqs = _list_files(fs, norm, ".parquet")
    if not pqs:
        return None
    mtimes = [f.mtime for f in pqs if f.mtime is not None]
    return pq.read_table(norm, filesystem=fs), (ensure_utc(max(mtimes)) if mtimes else datetime.now(timezone.utc))


def _safe_tenant(raw: Any) -> Optional[str]:
    try:
        return normalize_uuid(raw)
    except ValueError:
        return None


def _read_pq(path: str, cfg: ExporterConfig) -> Tuple[List[Dict[str, Any]], Optional[datetime]]:
    res = _read_table(path, cfg, is_delta=False)
    return (res[0].to_pylist(), res[1]) if res is not None else ([], None)


def read_gold_snapshots(config: ExporterConfig) -> Tuple[List[AnalyticsSnapshot], int]:
    snaps: List[AnalyticsSnapshot] = []
    skipped = 0
    for wdir, mkey in GOLD_METRIC_KEYS.items():
        res = _read_table(f"{config.gold_base_path.rstrip('/')}/kpi_{wdir}", config, is_delta=True)
        if res is None:
            continue
        table, delta_ts = res
        for r in table.to_pylist():
            tid, src = _safe_tenant(r.get("tenant_id")), str(r.get("source") or "").strip().upper()
            if tid is None or src not in VALID_SOURCES:
                skipped += 1
                continue
            ev_date = r.get("event_date")
            snaps.append(
                AnalyticsSnapshot(
                    tenant_id=tid,
                    source=src,
                    metric_key=mkey,
                    window_start=ensure_utc(r["window_start"]),
                    window_end=ensure_utc(r["window_end"]),
                    metric_value={
                        "window_type": r.get("window_type") or wdir,
                        "event_date": ev_date.isoformat() if hasattr(ev_date, "isoformat") else str(ev_date or ""),
                        "event_count": int(r.get("event_count") or 0),
                        "success_count": int(r.get("success_count") or 0),
                        "failure_count": int(r.get("failure_count") or 0),
                        "denied_count": int(r.get("denied_count") or 0),
                        "success_rate_pct": float(r.get("success_rate_pct") or 0.0),
                        "error_rate_pct": float(r.get("error_rate_pct") or 0.0),
                        "avg_duration_ms": float(r.get("avg_duration_ms") or 0.0),
                        "throughput_events_per_sec": float(r.get("throughput_events_per_sec") or 0.0),
                        "active_users": int(r.get("active_users") or 0),
                    },
                    generated_at=ensure_utc(r["updated_at"]) if r.get("updated_at") is not None else delta_ts,
                )
            )
    return snaps, skipped


def _agg_anomalies(rows: List[Dict[str, Any]], *, metric_key: str, snapshot_id: str, generated_at: datetime) -> Tuple[List[AnalyticsSnapshot], int]:
    grouped: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    skipped = 0
    for r in rows:
        tid, src = _safe_tenant(r.get("tenant_id")), str(r.get("source") or "").strip().upper()
        if tid is None or src not in VALID_SOURCES:
            skipped += 1
        else:
            grouped[(src, tid)].append(r)
    out: List[AnalyticsSnapshot] = []
    for (src, tid), items in sorted(grouped.items()):
        by_type: Dict[str, int] = defaultdict(int)
        signals = []
        for it in items:
            st = str(it.get("signal_type") or "UNKNOWN")
            by_type[st] += 1
            if len(signals) < 25:
                signals.append({"signal_id": it.get("signal_id"), "signal_type": st, "severity": it.get("severity"), "vertex_id": it.get("vertex_id"), "entity_id": it.get("entity_id"), "metric_value": int(it.get("metric_value") or 0), "details": it.get("details")})
        out.append(AnalyticsSnapshot(tid, src, metric_key, SNAPSHOT_WINDOW_SENTINEL, SNAPSHOT_WINDOW_SENTINEL, {"snapshot_id": snapshot_id, "classification": "REVIEW_SIGNAL", "total_signals": len(items), "by_signal_type": dict(sorted(by_type.items())), "signals": signals}, generated_at))
    return out, skipped


def _group_by_scope(rows: List[Dict[str, Any]]) -> Tuple[Dict[Tuple[str, str], List[Dict[str, Any]]], int]:
    grouped: Dict[Tuple[str, str], List[Dict[str, Any]]] = defaultdict(list)
    skipped = 0
    for r in rows:
        tid, src = _safe_tenant(r.get("tenant_id")), str(r.get("source") or "").strip().upper()
        if tid is None or src not in VALID_SOURCES:
            skipped += 1
        else:
            grouped[(src, tid)].append(r)
    return grouped, skipped


def read_graphframes_snapshots(config: ExporterConfig) -> Tuple[List[AnalyticsSnapshot], int]:
    sid = config.graph_snapshot_id
    base = f"{config.graphframes_base_path.rstrip('/')}/snapshots/{sid}/analytics"
    deg_rows, deg_ts = _read_pq(f"{base}/degrees", config)
    motif_rows, motif_ts = _read_pq(f"{base}/motifs", config)
    anom_rows, anom_ts = _read_pq(f"{base}/anomalies", config)
    if not deg_rows and not motif_rows and not anom_rows:
        return [], 0
    gen_ts = max([t for t in (deg_ts, motif_ts, anom_ts) if t is not None] or [datetime.now(timezone.utc)])
    deg_scope, skipped = _group_by_scope(deg_rows)
    motif_scope, _ = _group_by_scope(motif_rows)
    snaps: List[AnalyticsSnapshot] = []
    for (src, tid), rows in sorted(deg_scope.items()):
        vtypes: Dict[str, int] = defaultdict(int)
        for r in rows:
            vtypes[str(r.get("vertex_type") or "UNKNOWN")] += 1
        degs = [int(r.get("degree") or 0) for r in rows]
        m_rows = motif_scope.get((src, tid), [])
        auth_m = sum(1 for m in m_rows if bool(m.get("is_authorized_for_role")))
        snaps.append(AnalyticsSnapshot(tid, src, "graphframes.summary", SNAPSHOT_WINDOW_SENTINEL, SNAPSHOT_WINDOW_SENTINEL, {
            "snapshot_id": sid, "total_vertices": len(rows), "vertex_counts": dict(sorted(vtypes.items())),
            "avg_degree": round(sum(degs) / len(degs), 2) if degs else 0.0, "max_degree": max(degs, default=0),
            "total_accessed_distinct_users": sum(int(r.get("accessed_distinct_users") or 0) for r in rows),
            "total_motifs": len(m_rows), "authorized_motifs": auth_m, "unauthorized_motifs": len(m_rows) - auth_m,
        }, gen_ts))
    anom_snaps, a_skip = _agg_anomalies(anom_rows, metric_key="graphframes.anomalies", snapshot_id=sid, generated_at=anom_ts or gen_ts)
    return snaps + anom_snaps, skipped + a_skip


def read_graphx_snapshots(config: ExporterConfig) -> Tuple[List[AnalyticsSnapshot], int]:
    sid = config.graph_snapshot_id
    base = f"{config.graphx_base_path.rstrip('/')}/snapshots/{sid}/analytics"
    deg_rows, deg_ts = _read_pq(f"{base}/degrees", config)
    cc_rows, cc_ts = _read_pq(f"{base}/connected_components", config)
    pr_rows, pr_ts = _read_pq(f"{base}/pagerank", config)
    anom_rows, anom_ts = _read_pq(f"{base}/anomalies", config)
    cmp_rows, _ = _read_pq(f"{base}/comparison", config)
    bench_rows, _ = _read_pq(f"{base}/benchmarks", config)
    if not deg_rows and not cc_rows and not pr_rows and not anom_rows:
        return [], 0
    gen_ts = max([t for t in (deg_ts, cc_ts, pr_ts, anom_ts) if t is not None] or [datetime.now(timezone.utc)])
    deg_scope, skipped = _group_by_scope(deg_rows)
    cc_scope, _ = _group_by_scope(cc_rows)
    pr_scope, _ = _group_by_scope(pr_rows)
    mismatches: Dict[Tuple[str, str], int] = defaultdict(int)
    for r in cmp_rows:
        tid, src = _safe_tenant(r.get("tenant_id")), str(r.get("source") or "").strip().upper()
        if tid and src in VALID_SOURCES and not bool(r.get("degree_match")):
            mismatches[(src, tid)] += 1
    part_strategy = (bench_rows[0] if bench_rows else {}).get("partition_strategy")
    snaps: List[AnalyticsSnapshot] = []
    for (src, tid), rows in sorted(deg_scope.items()):
        cc_items = cc_scope.get((src, tid), [])
        comp_ids = {int(c["component_id"]) for c in cc_items if c.get("component_id") is not None}
        top_pr = [{"vertex_type": p.get("vertex_type"), "entity_id": p.get("entity_id"), "pagerank_score": round(float(p.get("pagerank_score") or 0.0), 6)} for p in sorted(pr_scope.get((src, tid), []), key=lambda x: (-float(x.get("pagerank_score") or 0.0), str(x.get("id") or "")))[:5]]
        snaps.append(AnalyticsSnapshot(tid, src, "graphx.summary", SNAPSHOT_WINDOW_SENTINEL, SNAPSHOT_WINDOW_SENTINEL, {
            "snapshot_id": sid, "total_vertices": len(rows), "connected_component_count": len(comp_ids),
            "max_component_size": max((int(c.get("component_size") or 0) for c in cc_items), default=0),
            "top_pagerank_vertices": top_pr, "degree_parity_mismatches": mismatches.get((src, tid), 0), "partition_strategy": part_strategy,
        }, gen_ts))
    anom_snaps, a_skip = _agg_anomalies(anom_rows, metric_key="graphx.anomalies", snapshot_id=sid, generated_at=anom_ts or gen_ts)
    return snaps + anom_snaps, skipped + a_skip


def read_graph_topology_snapshots(config: ExporterConfig, *, max_nodes: int = 80, max_edges: int = 200) -> Tuple[List[AnalyticsSnapshot], int]:
    sid = config.graph_snapshot_id
    gf = f"{config.graphframes_base_path.rstrip('/')}/snapshots/{sid}"
    gx = f"{config.graphx_base_path.rstrip('/')}/snapshots/{sid}/analytics"
    v_rows, v_ts = _read_pq(f"{gf}/vertices", config)
    e_rows, e_ts = _read_pq(f"{gf}/edges", config)
    if not v_rows:
        return [], 0
    deg_rows, deg_ts = _read_pq(f"{gf}/analytics/degrees", config)
    cc_rows, cc_ts = _read_pq(f"{gx}/connected_components", config)
    pr_rows, pr_ts = _read_pq(f"{gx}/pagerank", config)
    gen_ts = max([t for t in (v_ts, e_ts, deg_ts, cc_ts, pr_ts) if t is not None] or [datetime.now(timezone.utc)])

    deg_by_id = {str(r["id"]): r for r in deg_rows if r.get("id")}
    cc_by_id = {str(r["id"]): r for r in cc_rows if r.get("id")}
    pr_by_id = {str(r["id"]): r for r in pr_rows if r.get("id")}
    v_scope, skipped = _group_by_scope(v_rows)
    e_scope, _ = _group_by_scope(e_rows)

    snaps: List[AnalyticsSnapshot] = []
    for (src, tid), raw_nodes in sorted(v_scope.items()):
        rtypes = set()
        nodes = []
        for v in raw_nodes:
            vid = str(v["id"])
            deg, cc, pr = deg_by_id.get(vid, {}), cc_by_id.get(vid, {}), pr_by_id.get(vid, {})
            if v.get("resource_type"):
                rtypes.add(str(v["resource_type"]))
            nodes.append({
                "id": vid, "vertex_type": str(v.get("vertex_type") or "UNKNOWN"), "entity_id": str(v.get("entity_id") or ""),
                "resource_type": str(v["resource_type"]) if v.get("resource_type") else None, "label": str(v.get("label") or v.get("entity_id") or vid),
                "in_degree": int(deg.get("in_degree") or 0), "out_degree": int(deg.get("out_degree") or 0), "degree": int(deg.get("degree") or 0),
                "accessed_distinct_users": int(deg.get("accessed_distinct_users") or 0), "assigned_role_count": int(deg.get("assigned_role_count") or 0),
                "component_id": str(cc["component_id"]) if cc.get("component_id") is not None else None, "pagerank_score": round(float(pr.get("pagerank_score") or 0.0), 6),
            })
        nodes.sort(key=lambda n: (-n["degree"], -n["pagerank_score"], n["id"]))
        sel_nodes = nodes[:max_nodes]
        sel_ids = {n["id"] for n in sel_nodes}

        raw_edges = e_scope.get((src, tid), [])
        acts, sel_edges = set(), []
        for e in raw_edges:
            e_acts = [str(a) for a in (e.get("actions") or []) if a]
            a_acts = [str(a) for a in (e.get("allowed_actions") or []) if a]
            acts.update(e_acts)
            acts.update(a_acts)
            if str(e.get("src") or "") in sel_ids and str(e.get("dst") or "") in sel_ids:
                sel_edges.append({"src": str(e["src"]), "dst": str(e["dst"]), "relationship": str(e.get("relationship") or ""), "is_authorized_edge": bool(e.get("is_authorized_edge")), "event_count": int(e.get("event_count") or 0), "actions": sorted(e_acts or a_acts)})
        sel_edges.sort(key=lambda x: (-x["event_count"], x["relationship"], x["src"], x["dst"]))
        sel_edges = sel_edges[:max_edges]
        snaps.append(AnalyticsSnapshot(tid, src, "graph.topology", SNAPSHOT_WINDOW_SENTINEL, SNAPSHOT_WINDOW_SENTINEL, {
            "snapshot_id": sid, "truncated": len(nodes) > len(sel_nodes) or len(raw_edges) > len(sel_edges),
            "total_nodes": len(nodes), "total_edges": len(raw_edges), "resource_types": sorted(rtypes), "actions": sorted(acts),
            "nodes": sel_nodes, "edges": sel_edges,
        }, gen_ts))
    return snaps, skipped


def collect_all_snapshots(config: ExporterConfig) -> Tuple[List[AnalyticsSnapshot], Dict[str, Any]]:
    g, gs = read_gold_snapshots(config)
    gf, gfs = read_graphframes_snapshots(config)
    gx, gxs = read_graphx_snapshots(config)
    tp, tps = read_graph_topology_snapshots(config)
    return g + gf + gx + tp, {"gold_loaded": len(g), "graphframes_loaded": len(gf), "graphx_loaded": len(gx), "graph_topology_loaded": len(tp), "skipped_invalid_source_rows": gs + gfs + gxs + tps}


# ── PostgreSQL Persistence & Resilience ──────────────────────────────────────

def run_with_retry(fn: Callable[[], T], *, max_retries: int = 3, base_delay_seconds: float = 1.0, max_delay_seconds: float = 10.0, sleep_fn: Callable[[float], None] = time.sleep) -> T:
    for attempt in range(max_retries + 1):
        try:
            return fn()
        except Exception as exc:  # noqa: BLE001
            if attempt >= max_retries:
                raise
            delay = min(max_delay_seconds, base_delay_seconds * (2**attempt)) * random.uniform(0.85, 1.15)
            logger.warning("Attempt %d/%d failed (%s); retrying in %.2fs", attempt + 1, max_retries + 1, exc, delay)
            sleep_fn(delay)
    raise RuntimeError("unreachable")


def fetch_watermarks(conn: psycopg.Connection[Any]) -> Dict[Tuple[str, str], datetime]:
    with conn.cursor() as cur:
        cur.execute("SELECT metric_key, source, MAX(generated_at) FROM analytics_snapshots GROUP BY metric_key, source")
        return {(row[0], row[1]): ensure_utc(row[2]) for row in cur.fetchall() if row[2] is not None}


def deduplicate_newest(snapshots: Iterable[AnalyticsSnapshot]) -> List[AnalyticsSnapshot]:
    by_key: Dict[Tuple[str, str, str, datetime, datetime], AnalyticsSnapshot] = {}
    for snap in snapshots:
        key = snap.identity_key()
        if key not in by_key or snap.generated_at > by_key[key].generated_at:
            by_key[key] = snap
    return list(by_key.values())


def filter_synthetic_workspace_collisions(conn: psycopg.Connection[Any], snapshots: List[AnalyticsSnapshot]) -> Tuple[List[AnalyticsSnapshot], List[AnalyticsSnapshot]]:
    sim_ids = sorted({s.tenant_id for s in snapshots if s.source == "SIMULATED"})
    if not sim_ids:
        return snapshots, []
    with conn.cursor() as cur:
        cur.execute("SELECT id::text FROM tenants WHERE id = ANY(%s::uuid[])", (sim_ids,))
        real_ids = {r[0] for r in cur.fetchall()}
    if not real_ids:
        return snapshots, []
    accepted = [s for s in snapshots if not (s.source == "SIMULATED" and s.tenant_id in real_ids)]
    rejected = [s for s in snapshots if s.source == "SIMULATED" and s.tenant_id in real_ids]
    return accepted, rejected


def upsert_snapshots(conn: psycopg.Connection[Any], snapshots: Iterable[AnalyticsSnapshot], *, batch_size: int = 500) -> Dict[str, int]:
    deduped = deduplicate_newest(snapshots)
    if not deduped:
        return {"attempted": 0, "upserted": 0, "stale_or_unchanged": 0, "rejected_synthetic_collision": 0}
    accepted, rejected = filter_synthetic_workspace_collisions(conn, deduped)
    if rejected:
        logger.warning("Rejected %d SIMULATED snapshot(s) colliding with real workspace IDs", len(rejected))
    upserted = 0
    with conn.transaction(), conn.cursor() as cur:
        for i in range(0, len(accepted), batch_size):
            for snap in accepted[i : i + batch_size]:
                cur.execute(UPSERT_SNAPSHOT_SQL, (snap.tenant_id, snap.source, snap.metric_key, snap.window_start, snap.window_end, snap.metric_json(), snap.generated_at))
                if cur.fetchone() is not None:
                    upserted += 1
    return {"attempted": len(accepted), "upserted": upserted, "stale_or_unchanged": len(accepted) - upserted, "rejected_synthetic_collision": len(rejected)}


def filter_incremental_snapshots(snapshots: List[AnalyticsSnapshot], watermarks: Dict[Tuple[str, str], datetime]) -> Tuple[List[AnalyticsSnapshot], int]:
    selected: List[AnalyticsSnapshot] = []
    skipped = 0
    for s in snapshots:
        wm = watermarks.get((s.metric_key, s.source))
        if wm is not None and s.generated_at <= wm:
            skipped += 1
        else:
            selected.append(s)
    return selected, skipped


def run_export_cycle(
    config: ExporterConfig,
    *,
    incremental: bool = True,
    collector: Callable[[ExporterConfig], Tuple[List[AnalyticsSnapshot], Dict[str, Any]]] = collect_all_snapshots,
    sleep_fn: Callable[[float], None] = time.sleep,
) -> Dict[str, Any]:
    """Run one resilient, idempotent export pass from MinIO datasets to PostgreSQL analytics_snapshots."""
    snapshots, read_stats = run_with_retry(
        lambda: collector(config), max_retries=config.max_retries, base_delay_seconds=config.retry_base_seconds, max_delay_seconds=config.retry_max_seconds, sleep_fn=sleep_fn
    )

    def _persist() -> Dict[str, Any]:
        with psycopg.connect(config.db_url, connect_timeout=5) as conn:
            skipped = 0
            to_export = snapshots
            if incremental:
                to_export, skipped = filter_incremental_snapshots(snapshots, fetch_watermarks(conn))
            return {**upsert_snapshots(conn, to_export, batch_size=config.batch_size), "skipped_by_watermark": skipped}

    persist_stats = run_with_retry(
        _persist, max_retries=config.max_retries, base_delay_seconds=config.retry_base_seconds, max_delay_seconds=config.retry_max_seconds, sleep_fn=sleep_fn
    )
    return {"snapshot_id": config.graph_snapshot_id, "incremental": incremental, **read_stats, **persist_stats}


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="minicrm-analytics-exporter", description="Export MinIO Big Data analytics to PostgreSQL.")
    p.add_argument("--db-url", default=None)
    p.add_argument("--minio-endpoint", default=None)
    p.add_argument("--gold-base", default=None)
    p.add_argument("--graphframes-base", default=None)
    p.add_argument("--graphx-base", default=None)
    p.add_argument("--snapshot-id", default=None)
    p.add_argument("--interval-seconds", type=float, default=None)
    p.add_argument("--batch-size", type=int, default=None)
    p.add_argument("--max-retries", type=int, default=None)
    p.add_argument("--once", action="store_true")
    p.add_argument("--full-refresh", action="store_true")
    return p


def main(argv: Optional[List[str]] = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    args = build_parser().parse_args(argv)
    config = ExporterConfig.from_env(
        {
            "db_url": args.db_url, "minio_endpoint": args.minio_endpoint, "gold_base_path": args.gold_base,
            "graphframes_base_path": args.graphframes_base, "graphx_base_path": args.graphx_base,
            "graph_snapshot_id": args.snapshot_id, "interval_seconds": args.interval_seconds,
            "batch_size": args.batch_size, "max_retries": args.max_retries,
        }
    )
    stop = False

    def _stop(*_args: Any) -> None:
        nonlocal stop
        stop = True

    signal.signal(signal.SIGINT, _stop)
    signal.signal(signal.SIGTERM, _stop)
    while not stop:
        print(json.dumps(run_export_cycle(config, incremental=not args.full_refresh), indent=2))
        if args.once or stop:
            break
        remaining = config.interval_seconds
        while remaining > 0 and not stop:
            time.sleep(min(1.0, remaining))
            remaining -= 1.0
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
