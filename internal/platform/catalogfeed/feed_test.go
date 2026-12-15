package catalogfeed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/F31/liteAIG/internal/catalog"
)

type baseCatalog struct {
	view catalog.ResourceCatalogView
	err  error
}

func (b baseCatalog) Catalog(context.Context) (catalog.ResourceCatalogView, error) {
	return catalog.CloneView(b.view), b.err
}

func testBase() baseCatalog {
	return baseCatalog{view: catalog.ResourceCatalogView{
		Providers: []catalog.ProviderCatalogItem{{ID: "openai", Label: "OpenAI", Type: "openai"}},
		Models:    []catalog.ModelCatalogItem{{ID: "base", ProviderID: "openai", Model: "base-model", Capabilities: []string{"chat"}}},
		Regions:   []catalog.RegionCatalogItem{{ID: "us", Label: "US"}},
	}}
}

func feedJSON(version string) string {
	return `{"version":"` + version + `","providers":[{"id":"anthropic","label":"Anthropic","type":"anthropic"}],"models":[{"id":"claude","providerId":"anthropic","model":"claude-sonnet","capabilities":["chat","vision"],"contextWindow":200000}],"regions":[{"id":"eu","label":"EU"}]}`
}

func digestOf(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

func TestFeedMergesVerifiesCachesAndFallsBack(t *testing.T) {
	body := feedJSON("2026.12-v1")
	var hits atomic.Int32
	var bad atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if bad.Load() {
			_, _ = w.Write([]byte(`{"version":"bad"}`))
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	now := time.Unix(100, 0)
	var errorsSeen, refreshes atomic.Int32
	var versionChanged atomic.Bool
	feed, err := New(Config{
		Base: testBase(), URL: server.URL, SHA256: digestOf(body), TTL: time.Minute,
		Client: server.Client(), Clock: func() time.Time { return now }, MaxBytes: 1 << 20,
		OnError: func(error) { errorsSeen.Add(1) },
		OnRefresh: func(_, _ string, changed bool, _ time.Duration) {
			refreshes.Add(1)
			versionChanged.Store(changed)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := feed.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view.Version != "2026.12-v1" || view.Digest != digestOf(body) || view.Source != server.URL {
		t.Fatalf("metadata = %+v", view)
	}
	if len(view.Providers) != 2 || len(view.Models) != 2 || len(view.Regions) != 2 {
		t.Fatalf("merged view = %+v", view)
	}
	if refreshes.Load() != 1 || !versionChanged.Load() {
		t.Fatalf("refresh callback = %d changed=%v", refreshes.Load(), versionChanged.Load())
	}
	// Mutating the returned view must not corrupt the cache.
	view.Models[0].Capabilities[0] = "mutated"
	cached, err := feed.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("cache miss within TTL: hits=%d", hits.Load())
	}
	if cached.Models[0].Capabilities[0] != "chat" {
		t.Fatalf("cache mutated through returned view: %+v", cached.Models[0])
	}
	// A failed refresh keeps the last-known-good snapshot.
	now = now.Add(2 * time.Minute)
	bad.Store(true)
	stale, err := feed.Catalog(context.Background())
	if err != nil || errorsSeen.Load() == 0 {
		t.Fatalf("fallback = %+v err=%v errors=%d", stale, err, errorsSeen.Load())
	}
	if stale.Version != "2026.12-v1" {
		t.Fatalf("stale version = %q", stale.Version)
	}
	// A failed refresh backs off for one TTL instead of refetching per request.
	now = now.Add(30 * time.Second)
	if _, err := feed.Catalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 || errorsSeen.Load() != 1 {
		t.Fatalf("fallback did not suppress refetch: hits=%d errors=%d", hits.Load(), errorsSeen.Load())
	}
	// The next failure doubles the backoff; 90s later is inside 2x TTL.
	now = now.Add(30 * time.Second)
	if _, err := feed.Catalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 3 || errorsSeen.Load() != 2 {
		t.Fatalf("second failure = hits %d errors %d", hits.Load(), errorsSeen.Load())
	}
	now = now.Add(90 * time.Second)
	if _, err := feed.Catalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 3 || errorsSeen.Load() != 2 {
		t.Fatalf("exponential backoff not applied: hits=%d errors=%d", hits.Load(), errorsSeen.Load())
	}
}

func TestFeedWithoutCacheFallsBackToBaseAndValidatesConfig(t *testing.T) {
	body := feedJSON("v1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	// Wrong digest -> base catalog is served instead of an error.
	feed, err := New(Config{Base: testBase(), URL: server.URL, SHA256: digestOf("other"), Client: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	view, err := feed.Catalog(context.Background())
	if err != nil || len(view.Providers) != 1 || view.Providers[0].ID != "openai" {
		t.Fatalf("base fallback = %+v,%v", view, err)
	}
	// Validation rejects invalid payloads and falls back to base.
	invalidBody := `{"version":"v1","models":[{"id":"m","providerId":"missing","model":"x"}]}`
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(invalidBody))
	})
	feed, err = New(Config{Base: testBase(), URL: server.URL, Client: server.Client(), Clock: func() time.Time { return time.Unix(100, 0) }})
	if err != nil {
		t.Fatal(err)
	}
	// A fresh ephemeral feed (TTL expiry advanced) must reject the unknown provider.
	view, err = feed.Catalog(context.Background())
	if err != nil || len(view.Models) != 1 || view.Models[0].ID != "base" {
		t.Fatalf("invalid feed fallback = %+v,%v", view, err)
	}
	invalidConfigs := []Config{
		{Base: testBase(), URL: "ftp://example.com/feed.json"},
		{Base: testBase(), URL: server.URL, SHA256: "not-hex"},
		{URL: server.URL},
	}
	for _, config := range invalidConfigs {
		if _, err := New(config); err == nil {
			t.Fatalf("invalid config accepted: %+v", config)
		}
	}
}

func TestFeedRejectsNegativeBackoff(t *testing.T) {
	_, err := New(Config{Base: testBase(), URL: "https://catalog.example", MaxBackoff: -time.Second})
	if err == nil {
		t.Fatal("negative MaxBackoff accepted")
	}
}
