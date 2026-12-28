from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
import json
import os
from typing import Any, Dict, Optional
import uuid

VALID_SOURCES = ("REAL", "SIMULATED")
SNAPSHOT_WINDOW_SENTINEL = datetime(1970, 1, 1, 0, 0, 0, tzinfo=timezone.utc)

GOLD_METRIC_KEYS: Dict[str, str] = {
    "tumbling_10m": "gold.kpi_tumbling_10m",
    "sliding_10m_5m": "gold.kpi_sliding_10m_5m",
    "session_5m": "gold.kpi_session_5m",
}


def normalize_uuid(raw: Any) -> str:
    """Validate and return canonical lowercase UUID string."""
    if raw is None:
        raise ValueError("tenant_id cannot be null")
    text = str(raw).strip()
    if not text or text.lower() == "global":
        raise ValueError(f"invalid tenant_id {raw!r}")
    return str(uuid.UUID(text))


def ensure_utc(value: Any) -> datetime:
    """Convert a datetime or ISO-8601 timestamp string to timezone-aware UTC datetime."""
    if isinstance(value, str):
        parsed = datetime.fromisoformat(value.strip().replace("Z", "+00:00"))
    elif isinstance(value, datetime):
        parsed = value
    else:
        raise ValueError(f"unsupported timestamp value: {value!r}")

    if parsed.tzinfo is None:
        return parsed.replace(tzinfo=timezone.utc)
    return parsed.astimezone(timezone.utc)


@dataclass(frozen=True)
class AnalyticsSnapshot:
    """Standardized analytics snapshot contract persisted to PostgreSQL."""

    tenant_id: str
    source: str
    metric_key: str
    window_start: datetime
    window_end: datetime
    metric_value: Dict[str, Any]
    generated_at: datetime

    def __post_init__(self) -> None:
        clean_tenant = normalize_uuid(self.tenant_id)
        clean_source = str(self.source or "").strip().upper()
        if clean_source not in VALID_SOURCES:
            raise ValueError(f"invalid source {self.source!r}; expected one of {VALID_SOURCES}")

        clean_key = str(self.metric_key or "").strip()
        if not clean_key:
            raise ValueError("metric_key cannot be empty")

        ws = ensure_utc(self.window_start)
        we = ensure_utc(self.window_end)
        if we < ws:
            raise ValueError(f"window_end ({we.isoformat()}) must be >= window_start ({ws.isoformat()})")

        ga = ensure_utc(self.generated_at)
        if not isinstance(self.metric_value, dict):
            raise ValueError("metric_value must be a dict")
        # Verify JSON serializability once at contract boundary.
        json.dumps(self.metric_value, sort_keys=True, default=str)

        object.__setattr__(self, "tenant_id", clean_tenant)
        object.__setattr__(self, "source", clean_source)
        object.__setattr__(self, "metric_key", clean_key)
        object.__setattr__(self, "window_start", ws)
        object.__setattr__(self, "window_end", we)
        object.__setattr__(self, "generated_at", ga)

    @property
    def conflict_key(self) -> tuple[str, str, str, datetime, datetime]:
        return (self.tenant_id, self.source, self.metric_key, self.window_start, self.window_end)

    def metric_json(self) -> str:
        return json.dumps(self.metric_value, sort_keys=True, separators=(",", ":"), default=str)


@dataclass(frozen=True)
class ExporterConfig:
    """Configuration for the standalone MiniCRM analytics exporter."""

    db_url: str
    minio_endpoint: str
    minio_access_key: str
    minio_secret_key: str
    gold_base_path: str
    graphframes_base_path: str
    graphx_base_path: str
    graph_snapshot_id: str
    interval_seconds: float
    batch_size: int
    max_retries: int
    retry_base_seconds: float
    retry_max_seconds: float

    @classmethod
    def from_env(cls, overrides: Optional[Dict[str, Any]] = None) -> "ExporterConfig":
        ov = overrides or {}
        db_url = str(ov.get("db_url") or os.getenv("ANALYTICS_DB_URL", "")).strip()
        if not db_url:
            raise ValueError("ANALYTICS_DB_URL environment variable (or --db-url) is required")

        return cls(
            db_url=db_url,
            minio_endpoint=str(ov.get("minio_endpoint") or os.getenv("MINIO_ENDPOINT", "http://localhost:9000")),
            minio_access_key=str(ov.get("minio_access_key") or os.getenv("MINIO_ACCESS_KEY", "minicrm")),
            minio_secret_key=str(ov.get("minio_secret_key") or os.getenv("MINIO_SECRET_KEY", "minicrm123")),
            gold_base_path=str(ov.get("gold_base_path") or os.getenv("GOLD_BASE_PATH", "s3a://minicrm-datalake/gold")),
            graphframes_base_path=str(
                ov.get("graphframes_base_path")
                or os.getenv("GRAPHFRAMES_BASE_PATH", "s3a://minicrm-datalake/graphs/graphframes")
            ),
            graphx_base_path=str(
                ov.get("graphx_base_path")
                or os.getenv("GRAPHX_BASE_PATH", "s3a://minicrm-datalake/graphs/graphx")
            ),
            graph_snapshot_id=str(ov.get("graph_snapshot_id") or os.getenv("GRAPH_SNAPSHOT_ID", "crm19_v1")),
            interval_seconds=float(
                ov.get("interval_seconds")
                if ov.get("interval_seconds") is not None
                else os.getenv("EXPORT_INTERVAL_SECONDS", "60")
            ),
            batch_size=int(ov.get("batch_size") or os.getenv("EXPORT_BATCH_SIZE", "500")),
            max_retries=int(
                ov.get("max_retries")
                if ov.get("max_retries") is not None
                else os.getenv("EXPORT_MAX_RETRIES", "3")
            ),
            retry_base_seconds=float(
                ov.get("retry_base_seconds")
                if ov.get("retry_base_seconds") is not None
                else os.getenv("EXPORT_RETRY_BASE_SECONDS", "1.0")
            ),
            retry_max_seconds=float(
                ov.get("retry_max_seconds")
                if ov.get("retry_max_seconds") is not None
                else os.getenv("EXPORT_RETRY_MAX_SECONDS", "15.0")
            ),
        )
