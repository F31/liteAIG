-- owner: organization
-- Project RBAC resolves the caller's active project roles on every
-- project-scoped Admin API request; keep that lookup index-backed.
CREATE INDEX idx_project_memberships_principal
    ON project_memberships(tenant_id, principal_id);
