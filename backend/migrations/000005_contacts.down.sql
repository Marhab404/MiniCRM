DROP TABLE IF EXISTS contacts;

ALTER TABLE companies
    DROP CONSTRAINT IF EXISTS uq_companies_tenant_id;
