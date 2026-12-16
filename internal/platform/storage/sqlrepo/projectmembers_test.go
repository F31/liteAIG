package sqlrepo

import (
	"context"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/organization"
	"github.com/F31/liteAIG/internal/platform/storage/sqlite"
	"github.com/F31/liteAIG/internal/tenancy"
	"github.com/F31/liteAIG/migrations"
)

func TestProjectMembershipRepository(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, "file:project-members?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	tenantID := "00000000-0000-4000-8000-000000000101"
	projectID := "00000000-0000-4000-8000-000000000102"
	principalID := "00000000-0000-4000-8000-000000000103"
	for _, statement := range []string{
		`INSERT INTO tenants(id, public_ref, name, status) VALUES ('` + tenantID + `', 'ref', 'Tenant', 'active')`,
		`INSERT INTO projects(id, tenant_id, name, status) VALUES ('` + projectID + `', '` + tenantID + `', 'Project', 'active')`,
		`INSERT INTO local_admins(id, username, password_hash, role, status) VALUES ('` + principalID + `', 'admin', 'hash', 'tenant_admin', 'active')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewOrganizationRepository(db)
	scope := tenancy.TenantScope{TenantID: tenantID}
	now := time.Now().UTC().Truncate(time.Second)
	member := organization.ProjectMember{
		TenantID: tenantID, ProjectID: projectID, PrincipalID: principalID,
		Role: "project_admin", Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.UpsertProjectMember(ctx, scope, member); err != nil {
		t.Fatal(err)
	}
	members, err := repo.ListProjectMembers(ctx, scope, projectID)
	if err != nil || len(members) != 1 || members[0].Role != "project_admin" {
		t.Fatalf("members=%+v err=%v", members, err)
	}
	roles, err := repo.ListProjectRolesForPrincipal(ctx, scope, principalID)
	if err != nil || roles[projectID] != "project_admin" {
		t.Fatalf("roles=%+v err=%v", roles, err)
	}
	member.Role = "project_viewer"
	member.UpdatedAt = now.Add(time.Minute)
	if err := repo.UpsertProjectMember(ctx, scope, member); err != nil {
		t.Fatal(err)
	}
	members, err = repo.ListProjectMembers(ctx, scope, projectID)
	if err != nil || members[0].Role != "project_viewer" {
		t.Fatalf("members=%+v err=%v", members, err)
	}
	roles, err = repo.ListProjectRolesForPrincipal(ctx, scope, principalID)
	if err != nil || roles[projectID] != "project_viewer" {
		t.Fatalf("roles=%+v err=%v", roles, err)
	}
	if err := repo.RemoveProjectMember(ctx, scope, projectID, principalID); err != nil {
		t.Fatal(err)
	}
	members, err = repo.ListProjectMembers(ctx, scope, projectID)
	if err != nil || len(members) != 0 {
		t.Fatalf("members=%+v err=%v", members, err)
	}
	grant := organization.ProjectModelGrant{TenantID: tenantID, ProjectID: projectID, LogicalModel: "default-chat", CreatedAt: now}
	if err := repo.UpsertProjectModelGrant(ctx, scope, grant); err != nil {
		t.Fatal(err)
	}
	grants, err := repo.ListProjectModelGrants(ctx, scope, projectID)
	if err != nil || len(grants) != 1 || grants[0].LogicalModel != "default-chat" {
		t.Fatalf("grants=%+v err=%v", grants, err)
	}
	if err := repo.RemoveProjectModelGrant(ctx, scope, projectID, "default-chat"); err != nil {
		t.Fatal(err)
	}
	grants, err = repo.ListProjectModelGrants(ctx, scope, projectID)
	if err != nil || len(grants) != 0 {
		t.Fatalf("grants=%+v err=%v", grants, err)
	}
}
