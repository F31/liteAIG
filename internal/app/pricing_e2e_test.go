package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestPricingVersionEffectiveWindowEndToEnd(t *testing.T) {
	_, server, _, cookies, csrf := setupLite(t)
	create := func(input float64) map[string]any {
		status, body := doJSON(t, server.URL+"/api/admin/pricing/versions", http.MethodPost, map[string]any{
			"kind": "reference", "currency": "USD",
			"rates": []map[string]any{{
				"model": "gpt-4o-mini", "currency": "USD",
				"inputPerMillion": input, "outputPerMillion": 2,
				"cacheReadPerMillion": 0, "cacheWritePerMillion": 0,
			}},
		}, cookies, csrf)
		if status != http.StatusOK {
			t.Fatalf("create status=%d body=%s", status, body)
		}
		var version map[string]any
		if err := json.Unmarshal([]byte(body), &version); err != nil {
			t.Fatal(err)
		}
		return version
	}
	list := func() []map[string]any {
		status, body := doJSON(t, server.URL+"/api/admin/pricing/versions?kind=reference", http.MethodGet, nil, cookies, csrf)
		if status != http.StatusOK {
			t.Fatalf("list status=%d body=%s", status, body)
		}
		var versions []map[string]any
		if err := json.Unmarshal([]byte(body), &versions); err != nil {
			t.Fatal(err)
		}
		return versions
	}

	first := create(1)
	if first["effectiveFrom"] == "" || first["effectiveTo"] != nil {
		t.Fatalf("first effective window=%+v", first)
	}
	second := create(3)
	if second["effectiveFrom"] == "" {
		t.Fatalf("second effective window=%+v", second)
	}
	versions := list()
	if len(versions) != 2 || versions[0]["status"] != "active" || versions[1]["effectiveTo"] == nil {
		t.Fatalf("versions=%+v", versions)
	}
	status, body := doJSON(t, server.URL+"/api/admin/pricing/versions/"+first["id"].(string)+"/activate", http.MethodPost, map[string]string{"kind": "reference"}, cookies, csrf)
	if status != http.StatusOK {
		t.Fatalf("activate status=%d body=%s", status, body)
	}
	versions = list()
	var active, archived map[string]any
	for _, version := range versions {
		switch version["status"] {
		case "active":
			active = version
		case "archived":
			archived = version
		}
	}
	if active == nil || active["id"] != first["id"] || active["effectiveTo"] != nil || archived == nil || archived["effectiveTo"] == nil {
		t.Fatalf("reactivated versions=%+v", versions)
	}
}
