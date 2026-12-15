// Package catalogfeed overlays a versioned, digest-verified external provider
// catalog feed on top of the local resource catalog with a TTL cache and
// last-known-good fallback.
package catalogfeed

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/F31/liteAIG/internal/catalog"
)

const (
	defaultTTL        = 5 * time.Minute
	defaultMaxBytes   = 2 << 20
	defaultMaxBackoff = 30 * time.Minute
)

// Base is the local resource catalog the feed overlays.
type Base interface {
	Catalog(context.Context) (catalog.ResourceCatalogView, error)
}

type Config struct {
	Base       Base
	URL        string
	SHA256     string // optional lowercase/uppercase hex digest of the feed body
	TTL        time.Duration
	Client     *http.Client
	Clock      func() time.Time
	MaxBytes   int64
	MaxBackoff time.Duration
	OnError    func(error)
	// OnRefresh reports a successful external feed refresh. changed is true when
	// the served version/digest differs from the previous cached overlay.
	OnRefresh func(version, digest string, changed bool, duration time.Duration)
}

// Feed serves the merged catalog and refreshes it from URL after TTL expiry.
type Feed struct {
	config      Config
	digest      []byte
	ttl         time.Duration
	maxBytes    int64
	mu          sync.Mutex
	refreshMu   sync.Mutex
	cached      catalog.ResourceCatalogView
	hasCache    bool
	fetchedAt   time.Time
	nextAttempt time.Time
	backoff     time.Duration
	maxBackoff  time.Duration
}

func New(config Config) (*Feed, error) {
	parsed, err := url.Parse(config.URL)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("catalog feed requires an http(s) URL")
	}
	if config.Base == nil {
		return nil, errors.New("catalog feed requires a base catalog")
	}
	var digest []byte
	if expected := strings.TrimSpace(config.SHA256); expected != "" {
		digest, err = hex.DecodeString(expected)
		if err != nil || len(digest) != sha256.Size {
			return nil, errors.New("catalog feed SHA256 must be 64 hex characters")
		}
	}
	if config.TTL <= 0 {
		config.TTL = defaultTTL
	}
	if config.MaxBackoff < 0 {
		return nil, errors.New("catalog feed MaxBackoff must not be negative")
	}
	if config.Client == nil {
		config.Client = http.DefaultClient
	}
	if config.Clock == nil {
		config.Clock = time.Now
	}
	maxBytes := config.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	maxBackoff := config.MaxBackoff
	if maxBackoff == 0 {
		maxBackoff = defaultMaxBackoff
	}
	return &Feed{config: config, digest: digest, ttl: config.TTL, maxBytes: maxBytes, maxBackoff: maxBackoff}, nil
}

// TTL reports the configured refresh interval.
func (f *Feed) TTL() time.Duration {
	if f == nil || f.ttl <= 0 {
		return defaultTTL
	}
	return f.ttl
}

// Warm fetches/refreshes the feed ahead of the first request. Failures fall
// back to the cached/base catalog and are reported through Config.OnError.
func (f *Feed) Warm(ctx context.Context) error {
	_, err := f.Catalog(ctx)
	return err
}

func (f *Feed) Catalog(ctx context.Context) (catalog.ResourceCatalogView, error) {
	if value, ok := f.available(); ok {
		return value, nil
	}
	started := time.Now()
	f.refreshMu.Lock()
	defer f.refreshMu.Unlock()
	if value, ok := f.available(); ok {
		return value, nil
	}
	overlay, err := f.fetch(ctx)
	if err != nil {
		return f.fallback(ctx, err)
	}
	base, err := f.config.Base.Catalog(ctx)
	if err != nil {
		return f.fallback(ctx, err)
	}
	merged := catalog.Merge(base, catalog.ResourceCatalogView{
		Providers: overlay.Providers, Models: overlay.Models, Regions: overlay.Regions,
	})
	if err := validateMerged(merged); err != nil {
		return f.fallback(ctx, err)
	}
	merged.Version = overlay.Version
	merged.Digest = overlay.Digest
	merged.Source = feedSource(f.config.URL)
	f.mu.Lock()
	changed := !f.hasCache || f.cached.Version != merged.Version || f.cached.Digest != merged.Digest
	f.cached = catalog.CloneView(merged)
	f.hasCache = true
	f.fetchedAt = f.config.Clock()
	f.nextAttempt = time.Time{}
	f.backoff = 0
	f.mu.Unlock()
	if f.config.OnRefresh != nil {
		f.config.OnRefresh(merged.Version, merged.Digest, changed, time.Since(started))
	}
	return merged, nil
}

func feedSource(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	parsed.User = nil
	parsed.RawQuery = ""
	return parsed.String()
}

func (f *Feed) available() (catalog.ResourceCatalogView, bool) {
	now := f.config.Clock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.hasCache {
		return catalog.ResourceCatalogView{}, false
	}
	if now.Before(f.nextAttempt) || now.Sub(f.fetchedAt) < f.ttl {
		return catalog.CloneView(f.cached), true
	}
	return catalog.ResourceCatalogView{}, false
}

// fallback prefers the last-known-good snapshot, then the local base catalog;
// a base snapshot served after a failed refresh is cached for one TTL so a
// down feed is not fetched on every request.
func (f *Feed) fallback(ctx context.Context, cause error) (catalog.ResourceCatalogView, error) {
	if f.config.OnError != nil {
		f.config.OnError(cause)
	}
	f.mu.Lock()
	if f.hasCache {
		value := catalog.CloneView(f.cached)
		now := f.config.Clock()
		if f.backoff <= 0 {
			f.backoff = f.ttl
		} else {
			f.backoff *= 2
			if f.backoff > f.maxBackoff {
				f.backoff = f.maxBackoff
			}
		}
		f.fetchedAt = now
		f.nextAttempt = now.Add(f.backoff)
		f.mu.Unlock()
		return value, nil
	}
	f.mu.Unlock()
	base, baseErr := f.config.Base.Catalog(ctx)
	if baseErr != nil {
		return catalog.ResourceCatalogView{}, cause
	}
	f.mu.Lock()
	f.cached = catalog.CloneView(base)
	f.hasCache = true
	f.fetchedAt = f.config.Clock()
	f.mu.Unlock()
	return base, nil
}

func (f *Feed) fetch(ctx context.Context) (catalog.ResourceCatalogView, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, f.config.URL, nil)
	if err != nil {
		return catalog.ResourceCatalogView{}, err
	}
	response, err := f.config.Client.Do(request)
	if err != nil {
		return catalog.ResourceCatalogView{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return catalog.ResourceCatalogView{}, fmt.Errorf("catalog feed status %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, f.maxBytes+1))
	if err != nil {
		return catalog.ResourceCatalogView{}, err
	}
	if int64(len(body)) > f.maxBytes {
		return catalog.ResourceCatalogView{}, errors.New("catalog feed exceeds maximum size")
	}
	sum := sha256.Sum256(body)
	if len(f.digest) > 0 && subtle.ConstantTimeCompare(f.digest, sum[:]) != 1 {
		return catalog.ResourceCatalogView{}, errors.New("catalog feed digest mismatch")
	}
	var document catalog.Feed
	if err := json.Unmarshal(body, &document); err != nil {
		return catalog.ResourceCatalogView{}, errors.New("catalog feed is not valid JSON")
	}
	if err := validateFeedDocument(document); err != nil {
		return catalog.ResourceCatalogView{}, err
	}
	return catalog.ResourceCatalogView{
		Version: strings.TrimSpace(document.Version), Digest: hex.EncodeToString(sum[:]),
		Providers: document.Providers, Models: document.Models, Regions: document.Regions,
	}, nil
}

func validateFeedDocument(document catalog.Feed) error {
	if strings.TrimSpace(document.Version) == "" {
		return errors.New("catalog feed version is required")
	}
	providers := map[string]bool{}
	for _, item := range document.Providers {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Type) == "" {
			return errors.New("catalog feed provider is invalid")
		}
		if providers[item.ID] {
			return errors.New("catalog feed has duplicate provider id")
		}
		providers[item.ID] = true
	}
	models := map[string]bool{}
	for _, item := range document.Models {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.ProviderID) == "" || strings.TrimSpace(item.Model) == "" {
			return errors.New("catalog feed model is invalid")
		}
		if models[item.ID] {
			return errors.New("catalog feed has duplicate model id")
		}
		models[item.ID] = true
		if item.ContextWindow != nil && *item.ContextWindow <= 0 {
			return errors.New("catalog feed model context window is invalid")
		}
		for _, capability := range item.Capabilities {
			if strings.TrimSpace(capability) == "" {
				return errors.New("catalog feed model capability is invalid")
			}
		}
	}
	regions := map[string]bool{}
	for _, item := range document.Regions {
		if strings.TrimSpace(item.ID) == "" {
			return errors.New("catalog feed region is invalid")
		}
		if regions[item.ID] {
			return errors.New("catalog feed has duplicate region id")
		}
		regions[item.ID] = true
	}
	return nil
}

func validateMerged(view catalog.ResourceCatalogView) error {
	providers := map[string]bool{}
	for _, item := range view.Providers {
		providers[item.ID] = true
	}
	for _, item := range view.Models {
		if !providers[item.ProviderID] {
			return errors.New("catalog feed model references an unknown provider")
		}
	}
	return nil
}
