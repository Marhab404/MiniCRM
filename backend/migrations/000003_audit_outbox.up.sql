CREATE TABLE activity_events (
    event_id UUID PRIMARY KEY,
    tenant_id UUID,
    user_id UUID,
    role_id TEXT,
    resource_id TEXT,
    resource_type TEXT NOT NULL,
    action TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('SUCCESS', 'FAILURE', 'DENIED')),
    error_code TEXT,
    duration_ms BIGINT NOT NULL CHECK (duration_ms >= 0),
    event_time TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_activity_events_tenant_time
    ON activity_events (tenant_id, event_time DESC, event_id DESC);

CREATE INDEX idx_activity_events_tenant_filters
    ON activity_events (tenant_id, status, resource_type, action);

CREATE TABLE event_outbox (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL UNIQUE,
    tenant_id UUID,
    topic TEXT NOT NULL,
    partition_key TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PUBLISHED', 'FAILED')),
    attempts INT NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    max_attempts INT NOT NULL DEFAULT 5 CHECK (max_attempts > 0),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_error TEXT,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_event_outbox_pending
    ON event_outbox (status, next_attempt_at, created_at)
    WHERE status = 'PENDING';
