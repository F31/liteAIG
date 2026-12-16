// Package organization owns Users, OrgUnits, effective-dated memberships, and
// cost-center attribution.
package organization

import (
	"context"
	"time"

	"github.com/F31/liteAIG/internal/tenancy"
)

type User struct {
	ID          string
	DisplayName string
	Email       string
	Status      string
	CreatedAt   time.Time
}

type OrgUnit struct {
	ID           string
	TenantID     string
	ParentID     string
	Name         string
	Code         string
	CostCenterID string
	Path         string
	Status       string
	CreatedAt    time.Time
}

// UserOrgAssignment is an effective-dated membership. Personnel moves close the
// previous interval and open a new one; history is never rewritten.
type UserOrgAssignment struct {
	ID        string
	TenantID  string
	UserID    string
	OrgUnitID string
	IsPrimary bool
	ValidFrom time.Time
	ValidTo   *time.Time
	CreatedAt time.Time
}

// ProjectMember is a Console principal's role inside one project. It is
// intentionally separate from organization UserOrgAssignment (cost attribution).
type ProjectMember struct {
	TenantID    string
	ProjectID   string
	PrincipalID string
	Role        string
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ProjectModelGrant authorizes one logical model inside a project. Effective
// key access is the intersection of project grants and the key allowlist.
type ProjectModelGrant struct {
	TenantID     string
	ProjectID    string
	LogicalModel string
	CreatedAt    time.Time
}

// PrincipalAttribution is the snapshot written into usage/request facts.
type PrincipalAttribution struct {
	UserID           string
	OrgUnitID        string
	OrgPath          string
	CostCenterID     string
	AttributionTrust string
}

// Repository exposes tenant-scoped organization reads and effective-dated writes.
type Repository interface {
	GetUser(context.Context, tenancy.TenantScope, string) (*User, error)
	ListUsers(context.Context, tenancy.TenantScope) ([]User, error)
	CreateTenantUser(context.Context, tenancy.TenantScope, User) error
	GetOrgUnit(context.Context, tenancy.TenantScope, string) (*OrgUnit, error)
	ListOrgUnits(context.Context, tenancy.TenantScope) ([]OrgUnit, error)
	ActiveAssignment(context.Context, tenancy.TenantScope, string, time.Time) (*UserOrgAssignment, error)
	ListAssignments(context.Context, tenancy.TenantScope, string) ([]UserOrgAssignment, error)
	CreateOrgUnit(context.Context, tenancy.TenantScope, OrgUnit) error
	AssignUser(context.Context, tenancy.TenantScope, UserOrgAssignment) error
	ListProjectMembers(context.Context, tenancy.TenantScope, string) ([]ProjectMember, error)
	ListProjectRolesForPrincipal(context.Context, tenancy.TenantScope, string) (map[string]string, error)
	UpsertProjectMember(context.Context, tenancy.TenantScope, ProjectMember) error
	RemoveProjectMember(context.Context, tenancy.TenantScope, string, string) error
	ListProjectModelGrants(context.Context, tenancy.TenantScope, string) ([]ProjectModelGrant, error)
	ListTenantProjectModelGrants(context.Context, tenancy.TenantScope) ([]ProjectModelGrant, error)
	UpsertProjectModelGrant(context.Context, tenancy.TenantScope, ProjectModelGrant) error
	RemoveProjectModelGrant(context.Context, tenancy.TenantScope, string, string) error
}
