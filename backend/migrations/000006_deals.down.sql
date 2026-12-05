DROP TABLE IF EXISTS deal_status_history;
DROP TABLE IF EXISTS deals;

ALTER TABLE contacts
    DROP CONSTRAINT IF EXISTS uq_contacts_tenant_id;
