from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
import json
from typing import Any, Optional


def format_utc_iso(ts: datetime) -> str:
    """Format a timezone-aware UTC datetime matching Go RFC3339Nano/Z serialization."""
    utc_ts = ts.astimezone(timezone.utc)
    return utc_ts.isoformat().replace("+00:00", "Z")


@dataclass(frozen=True)
class TenantMember:
    user_id: str
    role_id: str


@dataclass(frozen=True)
class TenantProfile:
    tenant_id: str
    tenant_code: str
    sector: str
    plan: str
    monthly_price_usd: int
    max_seats: int
    activity_weight: float
    members: tuple[TenantMember, ...]
    resource_ids: dict[str, tuple[str, ...]]

    def to_reference_dict(self) -> dict[str, Any]:
        """Serialize synthetic tenant metadata for Spark/BI dimension enrichment."""
        return {
            "tenant_id": self.tenant_id,
            "tenant_code": self.tenant_code,
            "sector": self.sector,
            "plan": self.plan,
            "monthly_price_usd": self.monthly_price_usd,
            "max_seats": self.max_seats,
        }


@dataclass(frozen=True)
class ActivityEvent:
    """Standardized 11-field CRM-8 ActivityEvent contract without modification."""

    event_id: str
    tenant_id: Optional[str]
    user_id: Optional[str]
    role_id: Optional[str]
    resource_id: Optional[str]
    resource_type: str
    action: str
    status: str
    error_code: Optional[str]
    duration_ms: int
    event_time: str

    def to_dict(self) -> dict[str, Any]:
        return {
            "event_id": self.event_id,
            "tenant_id": self.tenant_id,
            "user_id": self.user_id,
            "role_id": self.role_id,
            "resource_id": self.resource_id,
            "resource_type": self.resource_type,
            "action": self.action,
            "status": self.status,
            "error_code": self.error_code,
            "duration_ms": self.duration_ms,
            "event_time": self.event_time,
        }

    def to_json_line(self) -> str:
        return json.dumps(self.to_dict(), separators=(",", ":"))

    def to_json_bytes(self) -> bytes:
        return self.to_json_line().encode("utf-8")
