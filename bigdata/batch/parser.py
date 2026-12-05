from __future__ import annotations

from datetime import datetime
import json
from typing import Any, Dict, NamedTuple, Optional, Tuple
import uuid

VALID_STATUSES = frozenset(["SUCCESS", "FAILURE", "DENIED"])
REQUIRED_FIELDS = (
    "event_id",
    "tenant_id",
    "user_id",
    "role_id",
    "resource_id",
    "resource_type",
    "action",
    "status",
    "error_code",
    "duration_ms",
    "event_time",
)


class ParsedEvent(NamedTuple):
    event_id: str
    tenant_id: Optional[str]
    status: str
    duration_ms: int
    resource_type: str
    action: str
    event_time: str


def _is_valid_uuid(raw: Any) -> bool:
    if not isinstance(raw, str) or not raw.strip():
        return False
    try:
        uuid.UUID(raw.strip())
        return True
    except ValueError:
        return False


def _is_valid_iso_timestamp(raw: Any) -> bool:
    if not isinstance(raw, str) or not raw.strip():
        return False
    cleaned = raw.strip()
    if cleaned.endswith("Z"):
        cleaned = cleaned[:-1] + "+00:00"
    try:
        datetime.fromisoformat(cleaned)
        return True
    except ValueError:
        return False


def parse_event_line(raw_line: str) -> Optional[ParsedEvent]:
    """Parse and validate a single JSONL ActivityEvent line; returns None if invalid."""
    if not isinstance(raw_line, str):
        return None
    stripped = raw_line.strip()
    if not stripped:
        return None

    try:
        obj = json.loads(stripped)
    except ValueError:
        return None

    if not isinstance(obj, dict):
        return None

    for field in REQUIRED_FIELDS:
        if field not in obj:
            return None

    if not _is_valid_uuid(obj["event_id"]):
        return None

    raw_tenant = obj["tenant_id"]
    tenant_id: Optional[str] = None
    if raw_tenant is not None:
        if not _is_valid_uuid(raw_tenant):
            return None
        tenant_id = str(raw_tenant).strip().lower()

    status = obj["status"]
    if not isinstance(status, str) or status not in VALID_STATUSES:
        return None

    resource_type = obj["resource_type"]
    action = obj["action"]
    if not isinstance(resource_type, str) or not resource_type.strip():
        return None
    if not isinstance(action, str) or not action.strip():
        return None

    duration_ms = obj["duration_ms"]
    if isinstance(duration_ms, bool) or not isinstance(duration_ms, int) or duration_ms < 0:
        return None

    if not _is_valid_iso_timestamp(obj["event_time"]):
        return None

    return ParsedEvent(
        event_id=str(obj["event_id"]).strip().lower(),
        tenant_id=tenant_id,
        status=status,
        duration_ms=duration_ms,
        resource_type=resource_type.strip(),
        action=action.strip(),
        event_time=str(obj["event_time"]).strip(),
    )


def parse_tenant_line(raw_line: str) -> Optional[Tuple[str, Dict[str, Any]]]:
    """Parse a JSONL tenant reference line into (tenant_id, metadata dict)."""
    if not isinstance(raw_line, str) or not raw_line.strip():
        return None
    try:
        obj = json.loads(raw_line)
    except ValueError:
        return None
    if not isinstance(obj, dict) or not _is_valid_uuid(obj.get("tenant_id")):
        return None

    tid = str(obj["tenant_id"]).strip().lower()
    return (
        tid,
        {
            "tenant_code": str(obj.get("tenant_code", "")),
            "sector": str(obj.get("sector", "UNKNOWN")),
            "plan": str(obj.get("plan", "UNKNOWN")),
        },
    )
