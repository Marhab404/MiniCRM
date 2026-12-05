from __future__ import annotations

from collections import deque
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
import random
from typing import Iterator
import uuid

from .models import ActivityEvent, TenantMember, TenantProfile, format_utc_iso

SECTORS: tuple[tuple[str, float], ...] = (
    ("TECHNOLOGY", 0.24),
    ("FINTECH", 0.16),
    ("HEALTHCARE", 0.14),
    ("RETAIL", 0.14),
    ("MANUFACTURING", 0.10),
    ("LOGISTICS", 0.08),
    ("EDUCATION", 0.08),
    ("MEDIA", 0.06),
)

PLANS: tuple[tuple[str, int, int, float, float], ...] = (
    # (plan, monthly_price_usd, max_seats, tenant_share, activity_weight)
    ("FREE", 0, 3, 0.30, 0.50),
    ("STARTER", 49, 10, 0.35, 1.25),
    ("GROWTH", 199, 50, 0.25, 2.30),
    ("ENTERPRISE", 799, 250, 0.10, 4.20),
)


@dataclass(frozen=True)
class ActionSpec:
    resource_type: str
    action: str
    weight: float
    base_ms: int
    allowed_roles: tuple[str, ...]
    failure_codes: tuple[str, ...]


ACTION_CATALOG: tuple[ActionSpec, ...] = (
    ActionSpec("auth", "auth.login", 0.09, 45, ("ADMIN", "MANAGER", "MEMBER"), ("INVALID_CREDENTIALS", "RATE_LIMITED")),
    ActionSpec("auth", "auth.session.refresh", 0.05, 12, ("ADMIN", "MANAGER", "MEMBER"), ("UNAUTHORIZED",)),
    ActionSpec("workspace", "workspace.update", 0.03, 28, ("ADMIN",), ("VALIDATION_FAILED", "CONFLICT")),
    ActionSpec("membership", "membership.add", 0.03, 34, ("ADMIN",), ("VALIDATION_FAILED", "CONFLICT")),
    ActionSpec("membership", "membership.role.update", 0.02, 26, ("ADMIN",), ("LAST_ADMIN", "NOT_FOUND")),
    ActionSpec("company", "company.list", 0.14, 18, ("ADMIN", "MANAGER", "MEMBER"), ("INTERNAL_ERROR",)),
    ActionSpec("company", "company.create", 0.07, 32, ("ADMIN", "MANAGER"), ("VALIDATION_FAILED",)),
    ActionSpec("company", "company.update", 0.06, 25, ("ADMIN", "MANAGER"), ("NOT_FOUND", "VALIDATION_FAILED")),
    ActionSpec("contact", "contact.list", 0.14, 19, ("ADMIN", "MANAGER", "MEMBER"), ("INTERNAL_ERROR",)),
    ActionSpec("contact", "contact.create", 0.08, 30, ("ADMIN", "MANAGER"), ("VALIDATION_FAILED", "INVALID_COMPANY")),
    ActionSpec("contact", "contact.update", 0.06, 24, ("ADMIN", "MANAGER"), ("NOT_FOUND", "VALIDATION_FAILED")),
    ActionSpec("deal", "deal.list", 0.09, 22, ("ADMIN", "MANAGER", "MEMBER"), ("INTERNAL_ERROR",)),
    ActionSpec("deal", "deal.summary", 0.05, 16, ("ADMIN", "MANAGER", "MEMBER"), ("INTERNAL_ERROR",)),
    ActionSpec("deal", "deal.create", 0.04, 38, ("ADMIN", "MANAGER"), ("VALIDATION_FAILED", "INVALID_COMPANY")),
    ActionSpec("deal", "deal.stage_change", 0.03, 35, ("ADMIN", "MANAGER"), ("DEAL_CLOSED", "VALIDATION_FAILED")),
    ActionSpec("audit", "audit.list", 0.02, 24, ("ADMIN", "MANAGER"), ("INTERNAL_ERROR",)),
)


@dataclass(frozen=True)
class GeneratedRecord:
    event: ActivityEvent
    is_late: bool
    is_duplicate: bool


def seeded_uuid(rng: random.Random) -> str:
    return str(uuid.UUID(int=rng.getrandbits(128), version=4))


def generate_tenants(seed: int, count: int) -> list[TenantProfile]:
    """Deterministically build synthetic multi-tenant reference profiles."""
    rng = random.Random(seed)
    sector_names = [s[0] for s in SECTORS]
    sector_weights = [s[1] for s in SECTORS]
    plan_weights = [p[3] for p in PLANS]

    tenants: list[TenantProfile] = []
    for idx in range(1, count + 1):
        sector = rng.choices(sector_names, weights=sector_weights, k=1)[0]
        plan_name, price, max_seats, _, base_weight = rng.choices(
            PLANS, weights=plan_weights, k=1
        )[0]
        tenant_id = seeded_uuid(rng)
        team_size = _team_size_for_plan(rng, plan_name)
        members = _build_members(rng, team_size)
        resources = {
            "workspace": (tenant_id,),
            "membership": tuple(m.user_id for m in members),
            "company": tuple(seeded_uuid(rng) for _ in range(rng.randint(3, 8))),
            "contact": tuple(seeded_uuid(rng) for _ in range(rng.randint(5, 14))),
            "deal": tuple(seeded_uuid(rng) for _ in range(rng.randint(3, 10))),
            "audit": (tenant_id,),
            "auth": tuple(m.user_id for m in members),
        }
        # Give each tenant slightly varied activity multiplier for realistic skew.
        skew = round(base_weight * rng.uniform(0.6, 1.8), 3)
        tenants.append(
            TenantProfile(
                tenant_id=tenant_id,
                tenant_code=f"syn-tenant-{idx:03d}",
                sector=sector,
                plan=plan_name,
                monthly_price_usd=price,
                max_seats=max_seats,
                activity_weight=skew,
                members=members,
                resource_ids=resources,
            )
        )
    return tenants


class SaaSEventGenerator:
    """Generic seeded SaaS activity event generator with configurable anomalies."""

    def __init__(
        self,
        tenants: list[TenantProfile],
        *,
        seed: int = 42,
        late_rate: float = 0.05,
        duplicate_rate: float = 0.02,
    ) -> None:
        if not tenants:
            raise ValueError("tenants list cannot be empty")
        self._rng = random.Random(seed + 1009)
        self._tenants = tenants
        self._tenant_weights = [t.activity_weight for t in tenants]
        self._action_weights = [a.weight for a in ACTION_CATALOG]
        self._late_rate = late_rate
        self._duplicate_rate = duplicate_rate
        self._recent: deque[ActivityEvent] = deque(maxlen=256)

    def next_event(self, emit_time: datetime) -> GeneratedRecord:
        """Emit one standardized event, optionally re-emitting a duplicate or late timestamp."""
        if self._recent and self._rng.random() < self._duplicate_rate:
            dup = self._rng.choice(self._recent)
            return GeneratedRecord(event=dup, is_late=False, is_duplicate=True)

        tenant = self._rng.choices(self._tenants, weights=self._tenant_weights, k=1)[0]
        member = self._rng.choice(tenant.members)
        spec = self._rng.choices(ACTION_CATALOG, weights=self._action_weights, k=1)[0]

        is_late = self._rng.random() < self._late_rate
        actual_time = emit_time.astimezone(timezone.utc)
        if is_late:
            actual_time = actual_time - timedelta(seconds=self._rng.randint(120, 2700))

        status, error_code = self._pick_outcome(member.role_id, spec)
        duration_ms = self._pick_duration_ms(spec, status)
        res_pool = tenant.resource_ids.get(spec.resource_type, ())
        resource_id = self._rng.choice(res_pool) if res_pool else None

        ev = ActivityEvent(
            event_id=seeded_uuid(self._rng),
            tenant_id=tenant.tenant_id,
            user_id=member.user_id,
            role_id=member.role_id,
            resource_id=resource_id,
            resource_type=spec.resource_type,
            action=spec.action,
            status=status,
            error_code=error_code,
            duration_ms=duration_ms,
            event_time=format_utc_iso(actual_time),
        )
        self._recent.append(ev)
        return GeneratedRecord(event=ev, is_late=is_late, is_duplicate=False)

    def _pick_outcome(self, role_id: str, spec: ActionSpec) -> tuple[str, str | None]:
        if role_id not in spec.allowed_roles:
            return "DENIED", "FORBIDDEN"

        roll = self._rng.random()
        if roll < 0.08:
            return "FAILURE", self._rng.choice(spec.failure_codes)
        if roll < 0.10:
            return "DENIED", "FORBIDDEN"
        return "SUCCESS", None

    def _pick_duration_ms(self, spec: ActionSpec, status: str) -> int:
        jitter = self._rng.lognormvariate(0.0, 0.45)
        factor = 1.6 if status == "FAILURE" else (0.45 if status == "DENIED" else 1.0)
        return max(1, min(15000, int(round(spec.base_ms * jitter * factor))))


def generate_historical_stream(
    generator: SaaSEventGenerator,
    *,
    event_count: int,
    reference_time: datetime,
    days: int,
    seed: int,
) -> Iterator[GeneratedRecord]:
    """Yield chronological SaaS events with simulated late arrivals and duplicates."""
    time_rng = random.Random(seed + 4099)
    total_seconds = days * 86400
    start_time = reference_time.astimezone(timezone.utc) - timedelta(seconds=total_seconds)
    step = total_seconds / float(event_count)

    for idx in range(event_count):
        offset_sec = (idx + time_rng.random()) * step
        emit_time = start_time + timedelta(seconds=offset_sec)
        yield generator.next_event(emit_time)


def _team_size_for_plan(rng: random.Random, plan: str) -> int:
    if plan == "FREE":
        return rng.randint(1, 3)
    if plan == "STARTER":
        return rng.randint(3, 6)
    if plan == "GROWTH":
        return rng.randint(6, 12)
    return rng.randint(10, 20)


def _build_members(rng: random.Random, size: int) -> tuple[TenantMember, ...]:
    members = [TenantMember(user_id=seeded_uuid(rng), role_id="ADMIN")]
    for idx in range(1, size):
        role = "MANAGER" if idx % 3 == 0 else "MEMBER"
        members.append(TenantMember(user_id=seeded_uuid(rng), role_id=role))
    return tuple(members)
