package packageartifact

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/0disoft/fairyc/internal/contractstatemir"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/packagegraph"
)

var ErrStableCacheStore = errors.New("stable package artifact disk store failed")

// StableLookup is one cross-process cache result. A hit has passed the disk record checks, stable
// compilation codec, expected public-interface and package-instance checks, and exact expected
// contract-state body identity check.
type StableLookup struct {
	Status      string
	Reason      string
	compilation StableCompilationArtifact
	discard     func() bool
}

// Coordinate identifies the owner of a verified hit.
func (lookup StableLookup) Coordinate() packagegraph.CoordinateID {
	return lookup.compilation.MIR.Coordinate
}

// RebindStateBody still checks the current layout, HIR and expected body identity.
func (lookup StableLookup) RebindStateBody(expected contractstatemir.StateBodyHash, input hir.Package, packageID hir.PackageID,
	coordinates map[hir.PackageID]packagegraph.CoordinateID, symbols map[string]hir.SymbolID,
) (contractstatemir.ReboundStateBody, error) {
	return contractstatemir.RebindStableStateBodyWithSymbols(lookup.compilation.StateBody, expected, input, packageID, coordinates, symbols)
}

// RebindStableLookups only accepts payloads verified and retained by Get.
// Their MIR has never escaped the cache package. Cross-package and final
// program verification still run in the shared reassembly path.
func RebindStableLookups(lookups []StableLookup, coordinates map[hir.PackageID]packagegraph.CoordinateID) (StableReassembly, error) {
	artifacts := make([]StableArtifact, 0, len(lookups))
	firstForeign := hir.SymbolID(1)
	for _, lookup := range lookups {
		if lookup.Status != LookupHit || lookup.discard == nil {
			return StableReassembly{}, fmt.Errorf("stable compilation reassembly requires verified cache hits")
		}
		artifact := lookup.compilation.MIR
		next := firstForeign + hir.SymbolID(len(artifact.Functions))
		if next < firstForeign {
			return StableReassembly{}, fmt.Errorf("stable package symbol namespace overflows")
		}
		firstForeign = next
		artifacts = append(artifacts, artifact)
	}
	return rebindStableArtifactsWithBindings(artifacts, coordinates, 1, firstForeign, mir.LocalID(1), stableRebindPolicy{verified: true})
}

// StableCacheStats separates reusable stable artifacts from lower-level disk-record observations.
type StableCacheStats struct {
	Store        packagecache.DiskStats
	VerifiedHits uint64
	Misses       uint64
	Rejected     uint64
}

// StableCache connects exact-version stable package-compilation bytes to one bounded disposable
// DiskStore. It owns no default path, lifetime, or size policy; every policy input comes from its
// caller.
type StableCache struct {
	store            *packagecache.DiskStore
	maxArtifactBytes uint64

	mu           sync.Mutex
	verifiedHits uint64
	misses       uint64
	rejected     uint64
}

// NewStableCache creates a cross-process cache adapter with mandatory record and artifact bounds.
func NewStableCache(root string, limits packagecache.DiskLimits, maxArtifactBytes uint64) (*StableCache, error) {
	return newStableCache(nil, root, limits, maxArtifactBytes)
}

// NewStableCacheInRoot creates the cache beneath an already-open filesystem boundary.
func NewStableCacheInRoot(boundary *os.Root, root string, limits packagecache.DiskLimits, maxArtifactBytes uint64) (*StableCache, error) {
	if boundary == nil {
		return nil, fmt.Errorf("stable package artifact filesystem boundary must be initialized")
	}
	return newStableCache(boundary, root, limits, maxArtifactBytes)
}

func newStableCache(boundary *os.Root, root string, limits packagecache.DiskLimits, maxArtifactBytes uint64) (*StableCache, error) {
	if maxArtifactBytes == 0 {
		return nil, fmt.Errorf("stable package artifact byte limit must be positive")
	}
	if maxArtifactBytes > limits.MaxRecordBytes {
		return nil, fmt.Errorf("stable package artifact byte limit cannot exceed the disk record byte limit")
	}
	var store *packagecache.DiskStore
	var err error
	if boundary == nil {
		store, err = packagecache.NewDiskStore(root, limits)
	} else {
		store, err = packagecache.NewDiskStoreInRoot(boundary, root, limits)
	}
	if err != nil {
		return nil, err
	}
	return &StableCache{store: store, maxArtifactBytes: maxArtifactBytes}, nil
}

// Close releases the persistent cache filesystem handle.
func (cache *StableCache) Close() error {
	if cache == nil || cache.store == nil {
		return nil
	}
	return cache.store.Close()
}

// Put verifies a process-local MIR artifact and independently described state body, binds them to
// one package coordinate, canonically encodes the result, and publishes one immutable record.
func (cache *StableCache) Put(key packagecache.Key, publicInterface moduleinterface.Hash, artifact Artifact, stateBody contractstatemir.StableStateBodyArtifact) error {
	return cache.put(key, publicInterface, artifact, stateBody, nil, nil)
}

func (cache *StableCache) put(key packagecache.Key, publicInterface moduleinterface.Hash, artifact Artifact, stateBody contractstatemir.StableStateBodyArtifact, publish func(packagecache.Record) error, projection *StableCompilationArtifact) error {
	if cache == nil || cache.store == nil || cache.maxArtifactBytes == 0 {
		return fmt.Errorf("stable package artifact cache is not initialized")
	}
	compilation, err := DescribeStableCompilationArtifact(artifact, stateBody, cache.maxArtifactBytes)
	if err != nil {
		return err
	}
	// Projection validated both payloads and their owner; the local result has
	// not escaped or changed. Marshal directly under the checked positive limit.
	if projection != nil {
		compilation.LocalOrder = projection.LocalOrder
	}
	encoded, err := marshalStableCompilationArtifact(compilation, cache.maxArtifactBytes)
	if err != nil {
		return err
	}
	if projection != nil {
		*projection = compilation
	}
	if publish == nil {
		publish = cache.store.Put
	}
	if err := publish(packagecache.Record{
		Key: key, PublicInterface: publicInterface,
		Artifacts: []packagecache.Artifact{{Kind: packagecache.ArtifactCompilation, Data: encoded}},
	}); err != nil {
		return fmt.Errorf("%w: %w", ErrStableCacheStore, err)
	}
	return nil
}

// MayContain is an availability hint for callers that require every package.
func (cache *StableCache) MayContain(key packagecache.Key) bool {
	return cache.store.MayContain(key)
}

// Get returns only a stable compilation for the exact expected interface, package instance, and
// contract-state body hash. Every record-derived semantic rejection quarantines only the complete
// generation that produced it.
func (cache *StableCache) Get(key packagecache.Key, expectedInterface moduleinterface.Hash, expectedPackage packagegraph.InstanceID, expectedBody contractstatemir.StateBodyHash) StableLookup {
	return cache.GetContext(context.Background(), key, expectedInterface, expectedPackage, expectedBody)
}

// GetContext carries cancellation into the disk generation scan.
func (cache *StableCache) GetContext(ctx context.Context, key packagecache.Key, expectedInterface moduleinterface.Hash, expectedPackage packagegraph.InstanceID, expectedBody contractstatemir.StateBodyHash) StableLookup {
	if cache == nil || cache.store == nil || cache.maxArtifactBytes == 0 {
		return StableLookup{Status: LookupRejected, Reason: "stable package artifact cache is not initialized"}
	}
	if expectedBody == (contractstatemir.StateBodyHash{}) {
		cache.recordStableRejected()
		return StableLookup{Status: LookupRejected, Reason: "expected contract-state body hash must be set"}
	}
	record, found := cache.store.GetWithOptions(key, packagecache.DiskGetOptions{Context: ctx})
	if !found {
		cache.recordStableMiss()
		return StableLookup{Status: LookupMiss}
	}
	if record.PublicInterface != expectedInterface {
		return cache.rejectStable(record, "cached public interface does not match the expected package interface")
	}
	if len(record.Artifacts) != 1 || record.Artifacts[0].Kind != packagecache.ArtifactCompilation || len(record.Artifacts[0].Data) == 0 {
		return cache.rejectStable(record, "cached stable package artifact set is not exactly one compilation payload")
	}
	compilation, err := DecodeStableCompilationArtifact(record.Artifacts[0].Data, cache.maxArtifactBytes)
	if err != nil {
		return cache.rejectStable(record, err.Error())
	}
	if compilation.MIR.Package != expectedPackage {
		return cache.rejectStable(record, "cached stable package artifact belongs to a different package instance")
	}
	if compilation.StateBody.Hash != expectedBody {
		return cache.rejectStable(record, "cached contract-state body does not match the expected body hash")
	}
	cache.mu.Lock()
	cache.verifiedHits++
	cache.mu.Unlock()
	return StableLookup{Status: LookupHit, compilation: compilation, discard: func() bool {
		if !cache.store.DeleteIfMatch(record) {
			return false
		}
		cache.recordStableRejected()
		return true
	}}
}

// Stats returns current disk retention plus completed adapter outcomes.
func (cache *StableCache) Stats() (StableCacheStats, error) {
	if cache == nil || cache.store == nil {
		return StableCacheStats{}, fmt.Errorf("stable package artifact cache is not initialized")
	}
	store, err := cache.store.Stats()
	if err != nil {
		return StableCacheStats{}, err
	}
	cache.mu.Lock()
	stats := StableCacheStats{Store: store, VerifiedHits: cache.verifiedHits, Misses: cache.misses, Rejected: cache.rejected}
	cache.mu.Unlock()
	return stats, nil
}

func (cache *StableCache) rejectStable(record packagecache.Record, reason string) StableLookup {
	cache.store.DeleteIfMatch(record)
	cache.recordStableRejected()
	return StableLookup{Status: LookupRejected, Reason: reason}
}

func (cache *StableCache) recordStableRejected() {
	cache.mu.Lock()
	cache.rejected++
	cache.mu.Unlock()
}

func (cache *StableCache) recordStableMiss() {
	cache.mu.Lock()
	cache.misses++
	cache.mu.Unlock()
}

// Discard quarantines only the immutable generation observed by this lookup.
// It preserves distinct concurrent generations.
func (lookup StableLookup) Discard() bool {
	return lookup.Status == LookupHit && lookup.discard != nil && lookup.discard()
}
