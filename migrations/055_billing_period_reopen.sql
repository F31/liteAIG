-- owner: finops
-- Reopened periods stay out of automatic settlement until an operator closes
-- them again manually.
ALTER TABLE billing_periods ADD COLUMN auto_close BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE billing_settlement_requests (
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    period TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','approved','rejected')),
    requested_by TEXT NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL,
    request_reason TEXT NOT NULL,
    decided_by TEXT NULL,
    decided_at TIMESTAMPTZ NULL,
    decision_reason TEXT NULL,
    PRIMARY KEY (tenant_id, period)
);


CREATE TABLE billing_settlement_events (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    period TEXT NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('requested','approved','rejected')),
    actor_id TEXT NOT NULL,
    reason TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_billing_settlement_events_period ON billing_settlement_events(tenant_id, period, occurred_at DESC);

CREATE TABLE billing_export_jobs (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    kind TEXT NOT NULL CHECK (kind IN ('settlement_events','snapshot_diff')),
    period TEXT NOT NULL DEFAULT '',
    base_snapshot_id TEXT NOT NULL DEFAULT '',
    target_snapshot_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('queued','running','completed','failed')),
    attempts INTEGER NOT NULL DEFAULT 0,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    file_name TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ NULL,
    completed_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_billing_export_jobs_status ON billing_export_jobs(tenant_id, status, created_at);
