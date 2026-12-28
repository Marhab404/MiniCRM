REVOKE ALL ON TABLE analytics_snapshots FROM minicrm_analytics_exporter;
REVOKE SELECT (id) ON TABLE tenants FROM minicrm_analytics_exporter;
REVOKE USAGE ON SCHEMA public FROM minicrm_analytics_exporter;
DROP TABLE IF EXISTS analytics_snapshots;
DROP ROLE IF EXISTS minicrm_analytics_exporter;
