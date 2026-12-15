package adminapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/F31/liteAIG/internal/controlplane/rbac"
)

func TestCapabilityRoutesRejectLowerProfiles(t *testing.T) {
	backend := &fakeBackend{}
	session := authorizer{session: Session{AdminID: "admin-1", TenantID: "tenant", Role: rbac.RoleTenantAdmin}}
	lite := New(AllOf(backend), session).WithProfile("lite", []string{"core_governance"})
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/admin/federation", nil),
		httptest.NewRequest(http.MethodGet, "/api/admin/federation/push-outbox", nil),
		httptest.NewRequest(http.MethodPost, "/api/admin/federation/discover", strings.NewReader(`{"url":"https://agent.example"}`)),
		httptest.NewRequest(http.MethodGet, "/api/admin/audit/retention", nil),
		httptest.NewRequest(http.MethodPut, "/api/admin/audit/retention", strings.NewReader(`{"retentionDays":90}`)),
		httptest.NewRequest(http.MethodGet, "/api/admin/evidence", nil),
	} {
		recorder := httptest.NewRecorder()
		lite.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "CAPABILITY_REQUIRED") {
			t.Fatalf("%s %s status=%d body=%s, want capability rejection", request.Method, request.URL.Path, recorder.Code, recorder.Body.String())
		}
	}

	enterprise := New(AllOf(backend), session).WithProfile("enterprise", []string{"federation", "advanced_retention", "advanced_evidence"})
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/admin/federation", nil),
		httptest.NewRequest(http.MethodGet, "/api/admin/audit/retention", nil),
		httptest.NewRequest(http.MethodGet, "/api/admin/evidence", nil),
	} {
		recorder := httptest.NewRecorder()
		enterprise.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s %s status=%d body=%s, want 200", request.Method, request.URL.Path, recorder.Code, recorder.Body.String())
		}
	}
}
