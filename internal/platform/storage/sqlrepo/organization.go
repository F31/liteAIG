package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/F31/liteAIG/internal/organization"
	"github.com/F31/liteAIG/internal/tenancy"
)

// OrganizationRepository implements the effective-dated organization contract.
type OrganizationRepository struct{ db DBTX }

func NewOrganizationRepository(db DBTX) *OrganizationRepository {
	return &OrganizationRepository{db: db}
}

func (r *OrganizationRepository) GetUser(ctx context.Context, scope tenancy.TenantScope, id string) (*organization.User, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	// Users are global identity; tenant membership scopes the lookup.
	var user organization.User
	var createdAt databaseTime
	err := r.db.QueryRowContext(ctx, `
SELECT u.id, u.display_name, u.email, u.status, u.created_at
FROM users u
JOIN tenant_memberships tm ON tm.user_id = u.id AND tm.tenant_id = $1
WHERE u.id = $2`, scope.TenantID, id).Scan(
		&user.ID, &user.DisplayName, &user.Email, &user.Status, &createdAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, tenancy.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	user.CreatedAt = createdAt.Time
	return &user, nil
}

func (r *OrganizationRepository) ListUsers(ctx context.Context, scope tenancy.TenantScope) ([]organization.User, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT u.id, u.display_name, u.email, u.status, u.created_at
FROM users u
JOIN tenant_memberships tm ON tm.user_id = u.id AND tm.tenant_id = $1 AND tm.status = 'active'
ORDER BY u.display_name, u.id`, scope.TenantID)
	if err != nil {
		return nil, fmt.Errorf("list organization users: %w", err)
	}
	defer rows.Close()
	var result []organization.User
	for rows.Next() {
		var user organization.User
		var email sql.NullString
		var created databaseTime
		if err := rows.Scan(&user.ID, &user.DisplayName, &email, &user.Status, &created); err != nil {
			return nil, fmt.Errorf("scan organization user: %w", err)
		}
		user.Email = email.String
		user.CreatedAt = created.Time
		result = append(result, user)
	}
	return result, rows.Err()
}

func (r *OrganizationRepository) CreateTenantUser(ctx context.Context, scope tenancy.TenantScope, user organization.User) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if user.ID == "" || user.DisplayName == "" {
		return errors.New("user id and display name are required")
	}
	if user.Status == "" {
		user.Status = "active"
	}
	now := time.Now().UTC()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
INSERT INTO users(id, display_name, email, status, created_at)
VALUES ($1, $2, $3, $4, $5)`,
		user.ID, user.DisplayName, nullString(user.Email), user.Status, now); err != nil {
		return fmt.Errorf("create organization user: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO tenant_memberships(tenant_id, user_id, status, joined_at)
VALUES ($1, $2, 'active', $3)`, scope.TenantID, user.ID, now); err != nil {
		return fmt.Errorf("create tenant membership: %w", err)
	}
	return tx.Commit()
}

func (r *OrganizationRepository) GetOrgUnit(ctx context.Context, scope tenancy.TenantScope, id string) (*organization.OrgUnit, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	var unit organization.OrgUnit
	var parent, code, costCenter sql.NullString
	var createdAt databaseTime
	err := r.db.QueryRowContext(ctx, `
SELECT id, tenant_id, parent_id, name, code, cost_center_id, path, status, created_at
FROM org_units
WHERE tenant_id = $1 AND id = $2`, scope.TenantID, id).Scan(
		&unit.ID, &unit.TenantID, &parent, &unit.Name, &code, &costCenter, &unit.Path, &unit.Status, &createdAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, tenancy.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	unit.ParentID, unit.Code, unit.CostCenterID = parent.String, code.String, costCenter.String
	unit.CreatedAt = createdAt.Time
	return &unit, nil
}

func (r *OrganizationRepository) HasActiveTenantMembership(ctx context.Context, userID, tenantID string) (bool, error) {
	if userID == "" || tenantID == "" {
		return false, nil
	}
	var exists int
	err := r.db.QueryRowContext(ctx, `
SELECT 1
FROM tenant_memberships tm
JOIN tenants t ON t.id = tm.tenant_id AND t.status = 'active'
JOIN users u ON u.id = tm.user_id AND u.status = 'active'
WHERE tm.user_id = $1 AND tm.tenant_id = $2 AND tm.status = 'active'
LIMIT 1`, userID, tenantID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *OrganizationRepository) ActiveAssignment(ctx context.Context, scope tenancy.TenantScope, userID string, at time.Time) (*organization.UserOrgAssignment, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	return r.scanAssignment(r.db.QueryRowContext(ctx, `
SELECT a.id, a.tenant_id, a.user_id, a.org_unit_id, a.is_primary, a.valid_from, a.valid_to, a.created_at
FROM user_org_assignments a
WHERE a.tenant_id = $1 AND a.user_id = $2
  AND a.valid_from <= $3 AND (a.valid_to IS NULL OR a.valid_to > $3)
ORDER BY a.is_primary DESC, a.valid_from DESC
LIMIT 1`, scope.TenantID, userID, at))
}

func (r *OrganizationRepository) ListAssignments(ctx context.Context, scope tenancy.TenantScope, userID string) ([]organization.UserOrgAssignment, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT a.id, a.tenant_id, a.user_id, a.org_unit_id, a.is_primary, a.valid_from, a.valid_to, a.created_at
FROM user_org_assignments a
WHERE a.tenant_id = $1 AND a.user_id = $2
ORDER BY a.valid_from`, scope.TenantID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []organization.UserOrgAssignment
	for rows.Next() {
		assignment, err := r.scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *assignment)
	}
	return result, rows.Err()
}

func (r *OrganizationRepository) ListOrgUnits(ctx context.Context, scope tenancy.TenantScope) ([]organization.OrgUnit, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT id, tenant_id, parent_id, name, code, cost_center_id, path, status, created_at
FROM org_units WHERE tenant_id = $1 ORDER BY path, id`, scope.TenantID)
	if err != nil {
		return nil, fmt.Errorf("list org units: %w", err)
	}
	defer rows.Close()
	var result []organization.OrgUnit
	for rows.Next() {
		var unit organization.OrgUnit
		var parent, code, costCenter sql.NullString
		var created databaseTime
		if err := rows.Scan(&unit.ID, &unit.TenantID, &parent, &unit.Name, &code, &costCenter, &unit.Path, &unit.Status, &created); err != nil {
			return nil, fmt.Errorf("scan org unit: %w", err)
		}
		unit.ParentID, unit.Code, unit.CostCenterID = parent.String, code.String, costCenter.String
		unit.CreatedAt = created.Time
		result = append(result, unit)
	}
	return result, rows.Err()
}

func (r *OrganizationRepository) CreateOrgUnit(ctx context.Context, scope tenancy.TenantScope, unit organization.OrgUnit) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if unit.TenantID != scope.TenantID {
		return tenancy.ErrScopeMismatch
	}
	_, err := r.db.ExecContext(ctx, `
INSERT INTO org_units(id, tenant_id, parent_id, name, code, cost_center_id, path, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		unit.ID, unit.TenantID, nullString(unit.ParentID), unit.Name, nullString(unit.Code),
		nullString(unit.CostCenterID), unit.Path, unit.Status, unit.CreatedAt,
	)
	return err
}

func (r *OrganizationRepository) AssignUser(ctx context.Context, scope tenancy.TenantScope, assignment organization.UserOrgAssignment) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if assignment.TenantID != scope.TenantID {
		return tenancy.ErrScopeMismatch
	}
	if assignment.ValidTo != nil && !assignment.ValidTo.After(assignment.ValidFrom) {
		return errors.New("assignment valid_to must be after valid_from")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
UPDATE user_org_assignments SET valid_to = $3
WHERE tenant_id = $1 AND user_id = $2 AND valid_to IS NULL AND valid_from < $3`,
		scope.TenantID, assignment.UserID, assignment.ValidFrom); err != nil {
		return fmt.Errorf("close active assignments: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO user_org_assignments(id, tenant_id, user_id, org_unit_id, is_primary, valid_from, valid_to, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		assignment.ID, assignment.TenantID, assignment.UserID, assignment.OrgUnitID,
		assignment.IsPrimary, assignment.ValidFrom, assignment.ValidTo, assignment.CreatedAt,
	); err != nil {
		return fmt.Errorf("assign user: %w", err)
	}
	return tx.Commit()
}

func (r *OrganizationRepository) scanAssignment(row rowScanner) (*organization.UserOrgAssignment, error) {
	var assignment organization.UserOrgAssignment
	var validFrom, createdAt databaseTime
	var validTo nullableDatabaseTime
	err := row.Scan(
		&assignment.ID, &assignment.TenantID, &assignment.UserID, &assignment.OrgUnitID,
		&assignment.IsPrimary, &validFrom, &validTo, &createdAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, tenancy.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan assignment: %w", err)
	}
	assignment.ValidFrom = validFrom.Time
	assignment.CreatedAt = createdAt.Time
	if validTo.Valid {
		value := validTo.Time
		assignment.ValidTo = &value
	}
	return &assignment, nil
}

var _ organization.Repository = (*OrganizationRepository)(nil)

// ListProjectMembers returns the Console membership list for one project.
func (r *OrganizationRepository) ListProjectMembers(ctx context.Context, scope tenancy.TenantScope, projectID string) ([]organization.ProjectMember, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if projectID == "" {
		return nil, tenancy.ErrNotFound
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT tenant_id, project_id, principal_id, role, status, created_at, updated_at
FROM project_memberships
WHERE tenant_id = $1 AND project_id = $2 AND status = 'active'
ORDER BY created_at, principal_id`, scope.TenantID, projectID)
	if err != nil {
		return nil, fmt.Errorf("list project members: %w", err)
	}
	defer rows.Close()
	var result []organization.ProjectMember
	for rows.Next() {
		var member organization.ProjectMember
		var created, updated databaseTime
		if err := rows.Scan(&member.TenantID, &member.ProjectID, &member.PrincipalID, &member.Role, &member.Status, &created, &updated); err != nil {
			return nil, fmt.Errorf("scan project member: %w", err)
		}
		member.CreatedAt, member.UpdatedAt = created.Time, updated.Time
		result = append(result, member)
	}
	return result, rows.Err()
}

// ListProjectRolesForPrincipal returns the active project roles for one local
// principal. Missing projects are omitted.
func (r *OrganizationRepository) ListProjectRolesForPrincipal(ctx context.Context, scope tenancy.TenantScope, principalID string) (map[string]string, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if principalID == "" {
		return nil, tenancy.ErrNotFound
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT project_id, role FROM project_memberships
WHERE tenant_id = $1 AND principal_id = $2 AND status = 'active'`, scope.TenantID, principalID)
	if err != nil {
		return nil, fmt.Errorf("list project roles: %w", err)
	}
	defer rows.Close()
	roles := make(map[string]string)
	for rows.Next() {
		var projectID, role string
		if err := rows.Scan(&projectID, &role); err != nil {
			return nil, fmt.Errorf("scan project role: %w", err)
		}
		roles[projectID] = role
	}
	return roles, rows.Err()
}

// UpsertProjectMember creates or updates one Console principal's project role.
func (r *OrganizationRepository) UpsertProjectMember(ctx context.Context, scope tenancy.TenantScope, member organization.ProjectMember) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if member.TenantID != scope.TenantID {
		return tenancy.ErrScopeMismatch
	}
	if member.ProjectID == "" || member.PrincipalID == "" {
		return tenancy.ErrNotFound
	}
	if member.Role != "project_admin" && member.Role != "project_operator" && member.Role != "project_viewer" {
		return errors.New("invalid project role")
	}
	if member.Status == "" {
		member.Status = "active"
	}
	if member.Status != "active" && member.Status != "disabled" {
		return errors.New("invalid project member status")
	}
	_, err := r.db.ExecContext(ctx, `
INSERT INTO project_memberships(tenant_id, project_id, principal_id, role, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (tenant_id, project_id, principal_id) DO UPDATE SET
  role = excluded.role,
  status = excluded.status,
  updated_at = excluded.updated_at`,
		member.TenantID, member.ProjectID, member.PrincipalID, member.Role, member.Status, member.CreatedAt, member.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert project member: %w", err)
	}
	return nil
}

// RemoveProjectMember removes a principal from a project.
func (r *OrganizationRepository) RemoveProjectMember(ctx context.Context, scope tenancy.TenantScope, projectID, principalID string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	result, err := r.db.ExecContext(ctx, `
DELETE FROM project_memberships WHERE tenant_id = $1 AND project_id = $2 AND principal_id = $3`,
		scope.TenantID, projectID, principalID)
	if err != nil {
		return fmt.Errorf("remove project member: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return tenancy.ErrNotFound
	}
	return nil
}

func (r *OrganizationRepository) ListProjectModelGrants(ctx context.Context, scope tenancy.TenantScope, projectID string) ([]organization.ProjectModelGrant, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if projectID == "" {
		return nil, tenancy.ErrNotFound
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT tenant_id, project_id, logical_model, created_at
FROM project_model_grants
WHERE tenant_id = $1 AND project_id = $2
ORDER BY logical_model`, scope.TenantID, projectID)
	if err != nil {
		return nil, fmt.Errorf("list project model grants: %w", err)
	}
	defer rows.Close()
	var result []organization.ProjectModelGrant
	for rows.Next() {
		var grant organization.ProjectModelGrant
		var created databaseTime
		if err := rows.Scan(&grant.TenantID, &grant.ProjectID, &grant.LogicalModel, &created); err != nil {
			return nil, fmt.Errorf("scan project model grant: %w", err)
		}
		grant.CreatedAt = created.Time
		result = append(result, grant)
	}
	return result, rows.Err()
}

func (r *OrganizationRepository) ListTenantProjectModelGrants(ctx context.Context, scope tenancy.TenantScope) ([]organization.ProjectModelGrant, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT tenant_id, project_id, logical_model, created_at
FROM project_model_grants
WHERE tenant_id = $1
ORDER BY project_id, logical_model`, scope.TenantID)
	if err != nil {
		return nil, fmt.Errorf("list tenant project model grants: %w", err)
	}
	defer rows.Close()
	var result []organization.ProjectModelGrant
	for rows.Next() {
		var grant organization.ProjectModelGrant
		var created databaseTime
		if err := rows.Scan(&grant.TenantID, &grant.ProjectID, &grant.LogicalModel, &created); err != nil {
			return nil, fmt.Errorf("scan tenant project model grant: %w", err)
		}
		grant.CreatedAt = created.Time
		result = append(result, grant)
	}
	return result, rows.Err()
}

func (r *OrganizationRepository) UpsertProjectModelGrant(ctx context.Context, scope tenancy.TenantScope, grant organization.ProjectModelGrant) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if grant.TenantID != scope.TenantID {
		return tenancy.ErrScopeMismatch
	}
	if grant.ProjectID == "" || grant.LogicalModel == "" {
		return tenancy.ErrNotFound
	}
	_, err := r.db.ExecContext(ctx, `
INSERT INTO project_model_grants(tenant_id, project_id, logical_model, created_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id, project_id, logical_model) DO NOTHING`,
		grant.TenantID, grant.ProjectID, grant.LogicalModel, grant.CreatedAt)
	if err != nil {
		return fmt.Errorf("upsert project model grant: %w", err)
	}
	return nil
}

func (r *OrganizationRepository) RemoveProjectModelGrant(ctx context.Context, scope tenancy.TenantScope, projectID, logicalModel string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	result, err := r.db.ExecContext(ctx, `
DELETE FROM project_model_grants WHERE tenant_id = $1 AND project_id = $2 AND logical_model = $3`,
		scope.TenantID, projectID, logicalModel)
	if err != nil {
		return fmt.Errorf("remove project model grant: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return tenancy.ErrNotFound
	}
	return nil
}
