-- owner: finops
-- Project-specific selling price overrides. Effective customer charge uses the
-- project override when present, otherwise the tenant selling price version.
CREATE TABLE project_price_overrides (
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    project_id UUID NOT NULL REFERENCES projects(id),
    logical_model TEXT NOT NULL,
    currency TEXT NOT NULL,
    input_per_million DOUBLE PRECISION NOT NULL,
    output_per_million DOUBLE PRECISION NOT NULL,
    cache_read_per_million DOUBLE PRECISION NOT NULL,
    cache_write_per_million DOUBLE PRECISION NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, project_id, logical_model)
);

CREATE INDEX idx_project_price_overrides_project ON project_price_overrides(tenant_id, project_id);
