-- owner: organization
-- Project-scoped logical model grants. The data plane intersects these grants
-- with the API key allowlist once the runtime wiring is enabled.
CREATE TABLE project_model_grants (
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    project_id UUID NOT NULL REFERENCES projects(id),
    logical_model TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, project_id, logical_model)
);

CREATE INDEX idx_project_model_grants_project ON project_model_grants(tenant_id, project_id);
