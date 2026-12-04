ALTER TABLE companies
    ADD CONSTRAINT uq_companies_tenant_id UNIQUE (tenant_id, id);

CREATE TABLE contacts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    company_id UUID,
    first_name TEXT NOT NULL CHECK (char_length(trim(first_name)) > 0),
    last_name TEXT NOT NULL CHECK (char_length(trim(last_name)) > 0),
    email TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    job_title TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_contacts_company_tenant
        FOREIGN KEY (tenant_id, company_id)
        REFERENCES companies (tenant_id, id)
        ON DELETE SET NULL (company_id)
);

CREATE INDEX idx_contacts_tenant_created
    ON contacts (tenant_id, created_at DESC, id DESC);

CREATE INDEX idx_contacts_tenant_name
    ON contacts (tenant_id, LOWER(last_name), LOWER(first_name));

CREATE INDEX idx_contacts_tenant_company
    ON contacts (tenant_id, company_id);
