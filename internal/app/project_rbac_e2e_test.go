package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestProjectMembershipRBACEndToEnd(t *testing.T) {
	_, server, setup, adminCookies, adminCSRF := setupLite(t)
	projectID := setup["projectId"]

	status, body := doJSON(t, server.URL+"/api/admin/users", http.MethodPost, map[string]string{
		"username": "project-viewer", "password": "password-123456", "role": "viewer",
	}, adminCookies, adminCSRF)
	if status != http.StatusCreated {
		t.Fatalf("create viewer status=%d body=%s", status, body)
	}
	var user struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &user); err != nil || user.ID == "" {
		t.Fatalf("created user body=%s err=%v", body, err)
	}

	status, body = doJSON(t, server.URL+"/api/admin/projects/"+projectID+"/members", http.MethodPost, map[string]string{
		"principalId": user.ID, "role": "project_viewer",
	}, adminCookies, adminCSRF)
	if status != http.StatusOK {
		t.Fatalf("add member status=%d body=%s", status, body)
	}

	status, loginBody, viewerCookies := doJSONFull(t, server.URL+"/api/admin/session", http.MethodPost, map[string]string{
		"username": "project-viewer", "password": "password-123456",
	}, "")
	if status != http.StatusOK {
		t.Fatalf("viewer login status=%d body=%s", status, loginBody)
	}
	var session struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.Unmarshal([]byte(loginBody), &session); err != nil {
		t.Fatal(err)
	}

	if status, body = doJSON(t, server.URL+"/api/admin/projects/"+projectID+"/members", http.MethodGet, nil, viewerCookies, session.CSRFToken); status != http.StatusOK {
		t.Fatalf("viewer read status=%d body=%s", status, body)
	}
	if status, body = doJSON(t, server.URL+"/api/admin/projects/"+projectID+"/members", http.MethodPost, map[string]string{
		"principalId": user.ID, "role": "project_admin",
	}, viewerCookies, session.CSRFToken); status != http.StatusForbidden {
		t.Fatalf("viewer write status=%d body=%s", status, body)
	}
}
