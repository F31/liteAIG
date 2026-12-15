// Region-scoped Last Known Good storage used by the DR add-on.
package dr

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"github.com/F31/liteAIG/internal/platform/lkg"
)

// RegionStore wraps a Store per Region so one Region can boot its own LKG
// independently and a corrupt bundle in one Region never affects another.
type RegionStore struct {
	mu     sync.Mutex
	root   string
	stores map[string]*lkg.Store
	verify lkg.Verifier
}

// NewRegionStore builds a region-scoped LKG store rooted at dir. Layout:
// <dir>/regions/<region>/<tenant>/active.bundle.
func NewRegionStore(dir string, verifier lkg.Verifier) (*RegionStore, error) {
	if dir == "" {
		return nil, errors.New("region LKG directory is required")
	}
	if verifier == nil {
		return nil, errors.New("region LKG bundle verifier is required")
	}
	return &RegionStore{root: dir, stores: map[string]*lkg.Store{}, verify: verifier}, nil
}

func (r *RegionStore) storeFor(region string) (*lkg.Store, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if store, ok := r.stores[region]; ok {
		return store, nil
	}
	store, err := lkg.New(filepath.Join(r.root, "regions", region))
	if err != nil {
		return nil, err
	}
	r.stores[region] = store
	return store, nil
}

// Save writes a bundle into a Region's LKG.
func (r *RegionStore) Save(ctx context.Context, region, tenantRef string, bundle lkg.Bundle) error {
	store, err := r.storeFor(region)
	if err != nil {
		return err
	}
	return store.Save(ctx, tenantRef, bundle)
}

// Ready reports whether a Region has a loadable active or previous bundle for
// a tenant.
func (r *RegionStore) Ready(ctx context.Context, region, tenantRef string) bool {
	store, err := r.storeFor(region)
	if err != nil {
		return false
	}
	_, err = store.LoadVerified(ctx, tenantRef, r.verify)
	return err == nil
}

// RegionReady couples node readiness with the Region's tenant bundle.
func (r *RegionStore) RegionReady(ctx context.Context, region, tenantRef string, nodeReady bool) bool {
	return nodeReady && r.Ready(ctx, region, tenantRef)
}
