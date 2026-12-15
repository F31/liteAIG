package config

import "testing"

func TestFederationCapabilityDiagnostics(t *testing.T) {
	service := NewService(nil, nil, nil, nil, nil)
	document := TenantConfig{
		FederatedAgents:         []FederatedAgent{{ID: "ext"}},
		FederationRelationships: []FederationRelationship{{ID: "rel"}},
	}
	service.SetFederationEnabled(false)
	var capabilityErrors []Diagnostic
	for _, diagnostic := range service.validateForTenant(SystemConfig{}, document, "tenant-1") {
		if diagnostic.Code == "capability_required" {
			capabilityErrors = append(capabilityErrors, diagnostic)
		}
	}
	if len(capabilityErrors) != 2 {
		t.Fatalf("capability errors = %+v, want 2 federation errors", capabilityErrors)
	}
	for _, diagnostic := range capabilityErrors {
		if diagnostic.Severity != SeverityError || diagnostic.Params["capability"] != "federation" {
			t.Fatalf("diagnostic = %+v", diagnostic)
		}
	}
	service.SetFederationEnabled(true)
	for _, diagnostic := range service.validateForTenant(SystemConfig{}, document, "tenant-1") {
		if diagnostic.Code == "capability_required" {
			t.Fatalf("enabled capability diagnostic = %+v", diagnostic)
		}
	}
}
