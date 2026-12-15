package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseProfile(t *testing.T) {
	for input, want := range map[string]Profile{"": ProfileLite, "lite": ProfileLite, "STANDARD": ProfileStandard, "enterprise": ProfileEnterprise} {
		got, err := ParseProfile(input)
		if err != nil || got != want {
			t.Fatalf("ParseProfile(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	if _, err := ParseProfile("startup"); err == nil {
		t.Fatal("ParseProfile accepted an unknown profile")
	}
	if !ProfileEnterprise.Allows(CapabilitySSO) || ProfileStandard.Allows(CapabilitySSO) || ProfileLite.Allows(CapabilityPostgresRLS) || ProfileStandard.Allows(CapabilityAdvancedRetention) {
		t.Fatal("profile capabilities do not follow the lite < standard < enterprise envelope")
	}
}

func TestValidateProfileOptions(t *testing.T) {
	oidc := &OIDCOptions{Issuer: "https://idp.example"}
	cases := []struct {
		name    string
		profile Profile
		options LiteOptions
		wantErr bool
	}{
		{name: "lite sqlite", profile: ProfileLite, options: LiteOptions{DSN: "file:lite.db"}},
		{name: "lite postgres rejected", profile: ProfileLite, options: LiteOptions{DSN: "postgres://user:pass@host/db"}, wantErr: true},
		{name: "lite coordinator rejected", profile: ProfileLite, options: LiteOptions{CoordinatorURL: "redis://localhost:6379/0"}, wantErr: true},
		{name: "lite dynamic catalog rejected", profile: ProfileLite, options: LiteOptions{DynamicCatalogURL: "https://catalog.example/feed.json"}, wantErr: true},
		{name: "lite otlp rejected", profile: ProfileLite, options: LiteOptions{OTLPTracesEndpoint: "http://collector:4318"}, wantErr: true},
		{name: "lite oidc rejected", profile: ProfileLite, options: LiteOptions{OIDC: oidc}, wantErr: true},
		{name: "standard oidc rejected", profile: ProfileStandard, options: LiteOptions{OIDC: oidc}, wantErr: true},
		{name: "enterprise oidc allowed", profile: ProfileEnterprise, options: LiteOptions{OIDC: oidc}},
		{name: "standard postgres allowed", profile: ProfileStandard, options: LiteOptions{DSN: "postgres://user:pass@host/db"}},
		{name: "enteprise external guard allowed", profile: ProfileEnterprise, options: LiteOptions{ExternalGuardrailURL: "https://guard.example/check"}},
		{name: "standard external guard rejected", profile: ProfileStandard, options: LiteOptions{ExternalGuardrailURL: "https://guard.example/check"}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateProfileOptions(tc.profile, tc.options)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateProfileOptions() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestLiteAdminProfileEndpoint(t *testing.T) {
	provider := newTestProviderServer(t)
	lite, err := NewLite(context.Background(), LiteOptions{DSN: testMemoryDSN(t, "profile-api")})
	if err != nil {
		t.Fatal(err)
	}
	admin := httptest.NewServer(lite.Handler())
	t.Cleanup(func() { admin.Close(); _ = lite.Close() })

	status, body := doJSON(t, admin.URL+"/api/admin/setup", http.MethodPost, map[string]string{
		"username": "admin", "adminPassword": "password-123456", "tenantName": "Acme",
		"providerName": "Test Provider", "providerType": "openai",
		"providerEndpoint": providerEndpoint(provider), "providerSecret": testProviderKey,
		"selectedModel": "gpt-4o-mini",
	}, "", "")
	if status != http.StatusOK {
		t.Fatalf("setup status=%d body=%s", status, body)
	}
	status, loginBody, cookies := doJSONFull(t, admin.URL+"/api/admin/session", http.MethodPost, map[string]string{
		"username": "admin", "password": "password-123456",
	}, "")
	if status != http.StatusOK {
		t.Fatalf("login status=%d body=%s", status, loginBody)
	}
	status, body = doJSON(t, admin.URL+"/api/admin/profile", http.MethodGet, nil, cookies, "")
	if status != http.StatusOK {
		t.Fatalf("profile status=%d body=%s", status, body)
	}
	var profile struct {
		Profile      string   `json:"profile"`
		Capabilities []string `json:"capabilities"`
	}
	if err := json.Unmarshal([]byte(body), &profile); err != nil {
		t.Fatal(err)
	}
	if profile.Profile != string(ProfileLite) || len(profile.Capabilities) == 0 {
		t.Fatalf("profile response = %+v", profile)
	}
	status, body = doJSON(t, admin.URL+"/api/admin/federation", http.MethodGet, nil, cookies, "")
	if status != http.StatusForbidden || !strings.Contains(body, "CAPABILITY_REQUIRED") {
		t.Fatalf("lite federation status=%d body=%s, want 403 CAPABILITY_REQUIRED", status, body)
	}
}
