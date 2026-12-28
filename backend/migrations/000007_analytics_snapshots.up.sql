CREATE TABLE analytics_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('REAL', 'SIMULATED')),
    metric_key TEXT NOT NULL CHECK (length(btrim(metric_key)) > 0),
    window_start TIMESTAMPTZ NOT NULL,
    window_end TIMESTAMPTZ NOT NULL,
    metric_value JSONB NOT NULL,
    generated_at TIMESTAMPTZ NOT NULL,
    exported_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_analytics_snapshots_window CHECK (window_end >= window_start),
    CONSTRAINT uq_analytics_snapshots_key UNIQUE (tenant_id, source, metric_key, window_start, window_end)
);

CREATE INDEX idx_analytics_snapshots_tenant_source_metric
    ON analytics_snapshots (tenant_id, source, metric_key, generated_at DESC);

CREATE INDEX idx_analytics_snapshots_freshness
    ON analytics_snapshots (source, generated_at DESC);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'minicrm_analytics_exporter') THEN
        CREATE ROLE minicrm_analytics_exporter LOGIN PASSWORD 'minicrm_exporter_dev';
    END IF;
END
$$;

GRANT USAGE ON SCHEMA public TO minicrm_analytics_exporter;
GRANT SELECT, INSERT, UPDATE ON TABLE analytics_snapshots TO minicrm_analytics_exporter;
GRANT SELECT (id) ON TABLE tenants TO minicrm_analytics_exporter;
