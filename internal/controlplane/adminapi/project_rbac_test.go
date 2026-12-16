package adminapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/F31/liteAIG/internal/controlplane/rbac"
	"github.com/F31/liteAIG/internal/tenancy"
)

type projectRBACBackend struct {
	*fakeBackend
	projects []ProjectSummary
}

func (b *projectRBACBackend) Projects(context.Context, tenancy.TenantScope) ([]ProjectSummary, error) {
	return b.projects, nil
}

func projectRequest(t *testing.T, server *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	return recorder
}

func TestProjectRBACEnforcesMembershipRoles(t *testing.T) {
	backend := &projectRBACBackend{
		fakeBackend: &fakeBackend{projectRoles: map[string]string{"project": rbac.RoleProjectViewer}},
		projects:    []ProjectSummary{{ID: "project"}, {ID: "other"}},
	}
	server := New(AllOf(backend), authorizer{session: Session{AdminID: "viewer", TenantID: "tenant", Role: rbac.RoleViewer}})

	if got := projectRequest(t, server, http.MethodGet, "/api/admin/projects/project/members", ""); got.Code != http.StatusOK {
		t.Fatalf("viewer members status=%d body=%s", got.Code, got.Body.String())
	}
	if got := projectRequest(t, server, http.MethodPost, "/api/admin/projects/project/members", `{"principalId":"principal","role":"project_viewer"}`); got.Code != http.StatusForbidden {
		t.Fatalf("viewer member write status=%d body=%s", got.Code, got.Body.String())
	}
	if got := projectRequest(t, server, http.MethodGet, "/api/admin/projects/other/models", ""); got.Code != http.StatusForbidden {
		t.Fatalf("non-member project status=%d body=%s", got.Code, got.Body.String())
	}

	list := projectRequest(t, server, http.MethodGet, "/api/admin/projects", "")
	if list.Code != http.StatusOK {
		t.Fatalf("project list status=%d body=%s", list.Code, list.Body.String())
	}
	var projects []ProjectSummary
	if err := json.Unmarshal(list.Body.Bytes(), &projects); err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].ID != "project" {
		t.Fatalf("filtered projects=%+v", projects)
	}

	backend.projectRoles["project"] = rbac.RoleProjectOperator
	if got := projectRequest(t, server, http.MethodPost, "/api/admin/projects/project/models", `{"logicalModel":"chat"}`); got.Code != http.StatusOK {
		t.Fatalf("operator model write status=%d body=%s", got.Code, got.Body.String())
	}
	if got := projectRequest(t, server, http.MethodPost, "/api/admin/projects/project/price-overrides", `{"logicalModel":"chat","currency":"USD"}`); got.Code != http.StatusForbidden {
		t.Fatalf("operator price write status=%d body=%s", got.Code, got.Body.String())
	}

	backend.projectRoles["project"] = rbac.RoleProjectAdmin
	if got := projectRequest(t, server, http.MethodPost, "/api/admin/projects/project/members", `{"principalId":"principal","role":"project_viewer"}`); got.Code != http.StatusOK {
		t.Fatalf("project admin member write status=%d body=%s", got.Code, got.Body.String())
	}
	if got := projectRequest(t, server, http.MethodPost, "/api/admin/projects/project/price-overrides", `{"logicalModel":"chat","currency":"USD"}`); got.Code != http.StatusOK {
		t.Fatalf("project admin price write status=%d body=%s", got.Code, got.Body.String())
	}
}

func TestTenantAdminBypassesProjectMembership(t *testing.T) {
	backend := &projectRBACBackend{
		fakeBackend: &fakeBackend{},
		projects:    []ProjectSummary{{ID: "project"}, {ID: "other"}},
	}
	server := New(AllOf(backend), authorizer{session: Session{AdminID: "admin", TenantID: "tenant", Role: rbac.RoleTenantAdmin}})
	if got := projectRequest(t, server, http.MethodPost, "/api/admin/projects/other/members", `{"principalId":"principal","role":"project_viewer"}`); got.Code != http.StatusOK {
		t.Fatalf("tenant admin member write status=%d body=%s", got.Code, got.Body.String())
	}
	list := projectRequest(t, server, http.MethodGet, "/api/admin/projects", "")
	var projects []ProjectSummary
	if err := json.Unmarshal(list.Body.Bytes(), &projects); err != nil {
		t.Fatal(err)
	}
	if len(projects) != 2 {
		t.Fatalf("tenant admin projects=%+v", projects)
	}
}
