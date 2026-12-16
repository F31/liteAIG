-- owner: finops
-- Tenant-scoped immutable price versions. rates_json contains the versioned
-- model/currency rate list; activating a version never rewrites old ledger
-- facts. Only one active version per tenant/kind is allowed.
CREATE TABLE pricing_versions (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    kind TEXT NOT NULL CHECK (kind IN ('reference','procurement','selling')),
    version INTEGER NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active','archived')),
    currency TEXT NOT NULL,
    rates_json TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    created_by TEXT NOT NULL,
    UNIQUE (tenant_id, kind, version)
);

CREATE UNIQUE INDEX idx_pricing_versions_active
    ON pricing_versions(tenant_id, kind)
    WHERE status = 'active';
