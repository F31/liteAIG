-- owner: finops
-- Replace the early mutable billing ledger with an append-only snapshot model.
DROP TABLE IF EXISTS billing_ledger_entries;

CREATE TABLE billing_periods (
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    period TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('open','locked')),
    locked_at TIMESTAMPTZ NULL,
    locked_by TEXT NULL,
    PRIMARY KEY (tenant_id, period)
);

CREATE TABLE billing_snapshots (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    period TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    created_by TEXT NOT NULL,
    entry_count INTEGER NOT NULL,
    total_billed DOUBLE PRECISION NOT NULL,
    currency TEXT NOT NULL
);

CREATE TABLE billing_ledger_entries (
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    snapshot_id UUID NOT NULL REFERENCES billing_snapshots(id),
    request_id TEXT NOT NULL,
    project_id UUID NULL,
    logical_model TEXT NOT NULL,
    billed_amount DOUBLE PRECISION NOT NULL,
    currency TEXT NOT NULL,
    provider_cost DOUBLE PRECISION NULL,
    gross_margin DOUBLE PRECISION NULL,
    pricing_version TEXT NOT NULL,
    pricing_source TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, snapshot_id, request_id)
);

CREATE INDEX idx_billing_snapshots_period ON billing_snapshots(tenant_id, period, created_at DESC);
