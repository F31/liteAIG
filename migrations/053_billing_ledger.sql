-- owner: finops
-- Persisted billed/profitability facts. Snapshot billing recomputes entries from
-- usage facts and the active selling/project price; historical rows are not
-- rewritten by later price version activation unless explicitly snapshotted.
CREATE TABLE billing_ledger_entries (
    request_id TEXT PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    project_id UUID NULL,
    logical_model TEXT NOT NULL,
    billed_amount DOUBLE PRECISION NOT NULL,
    currency TEXT NOT NULL,
    provider_cost DOUBLE PRECISION NULL,
    gross_margin DOUBLE PRECISION NULL,
    pricing_version TEXT NOT NULL,
    pricing_source TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_billing_ledger_tenant ON billing_ledger_entries(tenant_id, created_at);
