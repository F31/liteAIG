package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/identity/usercontext"
)

func signUserContext(t *testing.T, secret, tenantID, projectID, userID string) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims, err := json.Marshal(map[string]any{
		"iss": "liteaig", "aud": "liteaig-gateway", "sub": userID,
		"tenant_ref": tenantID, "project_id": projectID,
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "jti": "jti-" + userID + "-" + time.Now().Format("150405.000000000"),
	})
	if err != nil {
		t.Fatal(err)
	}
	body := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestOrganizationAttributionAndUserBudget(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	t.Setenv("LITEAIG_USER_CONTEXT_SECRET", secret)
	provider := newTestProviderServer(t)
	lite, err := NewLite(context.Background(), LiteOptions{DSN: testMemoryDSN(t, "organization-attribution")})
	if err != nil {
		t.Fatal(err)
	}
	admin := httptest.NewServer(lite.Handler())
	gateway := httptest.NewServer(lite.GatewayHandler())
	t.Cleanup(func() { gateway.Close(); admin.Close(); _ = lite.Close() })

	status, body := doJSON(t, admin.URL+"/api/admin/setup", http.MethodPost, map[string]string{
		"username": "admin", "adminPassword": "password-123456", "tenantName": "Acme",
		"providerName": "Test Provider", "providerType": "openai",
		"providerEndpoint": providerEndpoint(provider), "providerSecret": testProviderKey,
		"selectedModel": "gpt-4o-mini",
	}, "", "")
	if status != http.StatusOK {
		t.Fatalf("setup status=%d body=%s", status, body)
	}
	var setup struct {
		VirtualKey string `json:"virtualKey"`
		TenantID   string `json:"tenantId"`
		ProjectID  string `json:"projectId"`
	}
	if err := json.Unmarshal([]byte(body), &setup); err != nil {
		t.Fatal(err)
	}
	status, loginBody, cookies := doJSONFull(t, admin.URL+"/api/admin/session", http.MethodPost, map[string]string{
		"username": "admin", "password": "password-123456",
	}, "")
	if status != http.StatusOK {
		t.Fatalf("login status=%d body=%s", status, loginBody)
	}
	var session struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.Unmarshal([]byte(loginBody), &session); err != nil {
		t.Fatal(err)
	}

	status, body = doJSON(t, admin.URL+"/api/admin/organization/org-units", http.MethodPost, map[string]string{"name": "Engineering", "code": "eng"}, cookies, session.CSRFToken)
	if status != http.StatusOK {
		t.Fatalf("create org unit status=%d body=%s", status, body)
	}
	var unit struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(body), &unit); err != nil {
		t.Fatal(err)
	}
	status, body = doJSON(t, admin.URL+"/api/admin/organization/users", http.MethodPost, map[string]string{"displayName": "Alice", "email": "alice@example.com"}, cookies, session.CSRFToken)
	if status != http.StatusOK {
		t.Fatalf("create user status=%d body=%s", status, body)
	}
	var user struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &user); err != nil {
		t.Fatal(err)
	}
	status, body = doJSON(t, admin.URL+"/api/admin/organization/users/"+user.ID+"/assignment", http.MethodPost, map[string]any{"orgUnitId": unit.ID, "isPrimary": true}, cookies, session.CSRFToken)
	if status != http.StatusOK || !strings.Contains(body, unit.ID) || !strings.Contains(body, "/eng") {
		t.Fatalf("assign status=%d body=%s", status, body)
	}

	// Publish a trusted user-scoped budget. Plain key-bound traffic must not match it.
	status, body = doJSON(t, admin.URL+"/api/admin/config/drafts", http.MethodPost, nil, cookies, session.CSRFToken)
	if status != http.StatusOK {
		t.Fatalf("draft status=%d body=%s", status, body)
	}
	var draft struct {
		ID       string          `json:"ID"`
		Revision int64           `json:"Revision"`
		Config   json.RawMessage `json:"Config"`
	}
	if err := json.Unmarshal([]byte(body), &draft); err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(draft.Config, &document); err != nil {
		t.Fatal(err)
	}
	document["budget_policies"] = []map[string]any{{
		"id": "user-budget", "tenant_id": setup.TenantID, "user_id": user.ID,
		"window_hours": 1, "token_limit": 20.0, "mode": "hard",
	}}
	updated, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	status, body = doJSON(t, admin.URL+"/api/admin/config/drafts/"+draft.ID, http.MethodPut, map[string]any{"revision": draft.Revision, "config": json.RawMessage(updated)}, cookies, session.CSRFToken)
	if status != http.StatusOK {
		t.Fatalf("update draft status=%d body=%s", status, body)
	}
	var updatedDraft struct {
		Revision int64 `json:"Revision"`
	}
	if err := json.Unmarshal([]byte(body), &updatedDraft); err != nil {
		t.Fatal(err)
	}
	status, body = doJSON(t, admin.URL+"/api/admin/config/drafts/"+draft.ID+"/publish", http.MethodPost, map[string]int64{"revision": updatedDraft.Revision}, cookies, session.CSRFToken)
	if status != http.StatusOK {
		t.Fatalf("publish status=%d body=%s", status, body)
	}

	call := func(withContext bool) int {
		payload, _ := json.Marshal(map[string]any{"model": "default-chat", "messages": []map[string]string{{"role": "user", "content": "What is the capital of France?"}}})
		request, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/chat/completions", strings.NewReader(string(payload)))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+setup.VirtualKey)
		request.Header.Set("Content-Type", "application/json")
		if withContext {
			request.Header.Set(usercontext.HeaderName, signUserContext(t, secret, setup.TenantID, setup.ProjectID, user.ID))
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		_, _ = io.Copy(io.Discard, response.Body)
		return response.StatusCode
	}
	if status := call(false); status != http.StatusOK {
		t.Fatalf("key-bound request status=%d", status)
	}
	var admitted, rejected int
	for i := 0; i < 5; i++ {
		switch status := call(true); status {
		case http.StatusOK:
			admitted++
		case http.StatusTooManyRequests:
			rejected++
		default:
			t.Fatalf("attributed request %d status=%d", i, status)
		}
	}
	if admitted == 0 || rejected == 0 {
		t.Fatalf("user budget admitted=%d rejected=%d", admitted, rejected)
	}

	status, body = doJSON(t, admin.URL+"/api/admin/requests", http.MethodGet, nil, cookies, session.CSRFToken)
	if status != http.StatusOK {
		t.Fatalf("requests status=%d body=%s", status, body)
	}
	if !strings.Contains(body, user.ID) || !strings.Contains(body, unit.ID) || !strings.Contains(body, "verified") {
		t.Fatalf("request attribution missing: %s", body)
	}
}
