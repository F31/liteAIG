package adminapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/F31/liteAIG/internal/controlplane/rbac"
)

func TestProjectAccessRoutes(t *testing.T) {
	backend := &fakeBackend{}
	server := New(AllOf(backend), authorizer{session: Session{AdminID: "admin-1", TenantID: "tenant", Role: rbac.RoleTenantAdmin}})
	cases := []struct {
		method string
		path   string
		body   string
		want   int
		text   string
	}{
		{http.MethodGet, "/api/admin/projects/project/members", "", http.StatusOK, "[]"},
		{http.MethodPost, "/api/admin/projects/project/members", `{"principalId":"principal","role":"project_viewer"}`, http.StatusOK, "principal"},
		{http.MethodDelete, "/api/admin/projects/project/members/principal", "", http.StatusOK, `"ok":true`},
		{http.MethodPost, "/api/admin/projects/project/members", `{"principalId":""}`, http.StatusBadRequest, ""},
		{http.MethodGet, "/api/admin/projects/project/models", "", http.StatusOK, "[]"},
		{http.MethodPost, "/api/admin/projects/project/models", `{"logicalModel":"chat"}`, http.StatusOK, "chat"},
		{http.MethodDelete, "/api/admin/projects/project/models/chat", "", http.StatusOK, `"ok":true`},
		{http.MethodPost, "/api/admin/projects/project/models", `{"logicalModel":""}`, http.StatusBadRequest, ""},
		{http.MethodGet, "/api/admin/projects/project/price-overrides", "", http.StatusOK, "[]"},
		{http.MethodPost, "/api/admin/projects/project/price-overrides", `{"logicalModel":"chat","currency":"USD","inputPerMillion":1,"outputPerMillion":2}`, http.StatusOK, "chat"},
		{http.MethodDelete, "/api/admin/projects/project/price-overrides/chat", "", http.StatusOK, `"ok":true`},
		{http.MethodPost, "/api/admin/projects/project/price-overrides", `{"logicalModel":"chat"}`, http.StatusBadRequest, ""},
	}
	for _, tc := range cases {
		request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)
		if recorder.Code != tc.want {
			t.Fatalf("%s %s status = %d body=%s, want %d", tc.method, tc.path, recorder.Code, recorder.Body.String(), tc.want)
		}
		if tc.text != "" && !strings.Contains(recorder.Body.String(), tc.text) {
			t.Fatalf("%s %s body=%s, want substring %q", tc.method, tc.path, recorder.Body.String(), tc.text)
		}
	}
}
