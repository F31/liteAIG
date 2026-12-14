package catalog

import "testing"

func TestMergeOverridesAndPreservesBaseOrder(t *testing.T) {
	capability := "chat"
	window := 128000
	base := ResourceCatalogView{
		Providers: []ProviderCatalogItem{{ID: "openai", Label: "OpenAI", Type: "openai"}},
		Models:    []ModelCatalogItem{{ID: "m1", ProviderID: "openai", Model: "old", Capabilities: []string{"chat"}}},
		Regions:   []RegionCatalogItem{{ID: "us", Label: "US"}},
	}
	feed := ResourceCatalogView{
		Providers: []ProviderCatalogItem{{ID: "openai", Label: "OpenAI v2", Type: "openai"}, {ID: "anthropic", Label: "Anthropic", Type: "anthropic"}},
		Models: []ModelCatalogItem{
			{ID: "m1", ProviderID: "openai", Model: "new", Capabilities: []string{"chat"}, ContextWindow: &window},
			{ID: "m2", ProviderID: "anthropic", Model: "claude", Capabilities: []string{capability}},
		},
		Regions: []RegionCatalogItem{{ID: "eu", Label: "EU"}},
	}
	merged := Merge(base, feed)
	if len(merged.Providers) != 2 || merged.Providers[0].Label != "OpenAI v2" || merged.Providers[1].ID != "anthropic" {
		t.Fatalf("providers = %+v", merged.Providers)
	}
	if len(merged.Models) != 2 || merged.Models[0].Model != "new" || merged.Models[1].ID != "m2" {
		t.Fatalf("models = %+v", merged.Models)
	}
	if base.Providers[0].Label != "OpenAI" || base.Models[0].Model != "old" {
		t.Fatal("Merge mutated base input")
	}
	merged.Models[0].Capabilities[0] = "changed"
	if base.Models[0].Capabilities[0] != "chat" || feed.Models[0].Capabilities[0] != "chat" {
		t.Fatal("Merge aliased capabilities slice")
	}
	cloned := CloneView(ResourceCatalogView{Version: "v1", Digest: "d", Source: "s", Models: merged.Models})
	if cloned.Version != "v1" || cloned.Digest != "d" || cloned.Source != "s" {
		t.Fatalf("CloneView dropped metadata: %+v", cloned)
	}
}
