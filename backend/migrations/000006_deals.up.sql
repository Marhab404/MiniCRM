ALTER TABLE contacts
    ADD CONSTRAINT uq_contacts_tenant_id UNIQUE (tenant_id, id);

CREATE TABLE deals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL,
    stage VARCHAR(32) NOT NULL CHECK (stage IN ('NEW', 'CONTACTED', 'NEGOTIATION', 'WON', 'LOST')),
    amount_cents BIGINT NOT NULL DEFAULT 0 CHECK (amount_cents >= 0),
    expected_close_date DATE NULL,
    closed_at TIMESTAMPTZ NULL,
    assigned_to_user_id UUID NULL,
    company_id UUID NULL,
    contact_id UUID NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_deals_tenant_id UNIQUE (tenant_id, id),
    CONSTRAINT chk_deals_won_positive_amount CHECK (stage <> 'WON' OR amount_cents > 0),
    FOREIGN KEY (tenant_id, assigned_to_user_id)
        REFERENCES memberships (tenant_id, user_id)
        ON DELETE SET NULL (assigned_to_user_id),
    FOREIGN KEY (tenant_id, company_id)
        REFERENCES companies (tenant_id, id)
        ON DELETE SET NULL (company_id),
    FOREIGN KEY (tenant_id, contact_id)
        REFERENCES contacts (tenant_id, id)
        ON DELETE SET NULL (contact_id)
);

CREATE INDEX idx_deals_tenant_stage
    ON deals (tenant_id, stage);

CREATE INDEX idx_deals_tenant_updated_at
    ON deals (tenant_id, updated_at DESC);

CREATE INDEX idx_deals_tenant_company
    ON deals (tenant_id, company_id)
    WHERE company_id IS NOT NULL;

CREATE INDEX idx_deals_tenant_contact
    ON deals (tenant_id, contact_id)
    WHERE contact_id IS NOT NULL;

CREATE INDEX idx_deals_tenant_assignee
    ON deals (tenant_id, assigned_to_user_id)
    WHERE assigned_to_user_id IS NOT NULL;

CREATE TABLE deal_status_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    deal_id UUID NOT NULL,
    from_stage VARCHAR(32) NULL CHECK (from_stage IS NULL OR from_stage IN ('NEW', 'CONTACTED', 'NEGOTIATION', 'WON', 'LOST')),
    to_stage VARCHAR(32) NOT NULL CHECK (to_stage IN ('NEW', 'CONTACTED', 'NEGOTIATION', 'WON', 'LOST')),
    changed_by_user_id UUID NULL REFERENCES users (id) ON DELETE SET NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (tenant_id, deal_id)
        REFERENCES deals (tenant_id, id)
        ON DELETE CASCADE
);

CREATE INDEX idx_deal_status_history_deal
    ON deal_status_history (tenant_id, deal_id, changed_at DESC);
