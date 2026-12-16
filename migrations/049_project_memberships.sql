-- owner: organization
-- Project membership controls Console/project scoped access for local admins.
-- It is intentionally separate from tenant_memberships (organization attribution).
CREATE TABLE project_memberships (
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    project_id UUID NOT NULL REFERENCES projects(id),
    principal_id UUID NOT NULL REFERENCES local_admins(id),
    role TEXT NOT NULL CHECK (role IN ('project_admin','project_operator','project_viewer')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, project_id, principal_id)
);

CREATE INDEX idx_project_memberships_project ON project_memberships(tenant_id, project_id);
