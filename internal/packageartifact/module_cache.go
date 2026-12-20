package packageartifact

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"maps"
	"slices"

	"github.com/0disoft/fairyc/internal/contractstatemir"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/packagecache"
)

// Module records are disposable projections, never complete package hits.
type moduleRecord struct {
	Context    ContextDescriptor
	Functions  []StableBodyArtifact
	LocalOrder [][]int
}

func (batch *StableCacheBatch) PutWithModules(key packagecache.Key, public moduleinterface.Hash, artifact Artifact, state contractstatemir.StableStateBodyArtifact, keys map[string]packagecache.Key, live map[hir.SymbolID]*hir.Function) error {
	if live == nil {
		return batch.Put(key, public, artifact, state)
	}
	projection := StableCompilationArtifact{LocalOrder: sourceOrders(artifact, live)}
	if err := batch.cache.put(key, public, artifact, state, batch.disk.Put, &projection); err != nil {
		return err
	}
	if len(keys) == 0 || len(projection.LocalOrder) == 0 {
		return nil
	}
	stable := projection.MIR
	groups := map[string][]StableBodyArtifact{}
	orders := map[string][][]int{}
	for i, body := range stable.Functions {
		path := body.Function.Span.Source
		groups[path] = append(groups[path], body)
		orders[path] = append(orders[path], projection.LocalOrder[i])
	}
	// Bound context duplication independently of module count.
	remaining := batch.cache.maxArtifactBytes * 2
	for _, path := range slices.Sorted(maps.Keys(keys)) {
		if len(groups[path]) == 0 {
			continue
		}
		data, err := json.Marshal(moduleRecord{stable.Context, groups[path], orders[path]})
		if err != nil || uint64(len(data)) > remaining {
			break
		}
		remaining -= uint64(len(data))
		if err := batch.disk.Put(packagecache.Record{Key: keys[path], PublicInterface: public, Artifacts: []packagecache.Artifact{{Kind: packagecache.ArtifactMIR, Data: data}}}); err != nil {
			break
		}
	}
	return nil
}

func (cache *StableCache) Module(ctx context.Context, key packagecache.Key, public moduleinterface.Hash, owner hir.PackageID, path string, inlineLeaves bool) (PartialBodies, bool) {
	group, ok := readProjection(ctx, cache.store, cache.maxArtifactBytes, key, public, owner, path)
	group.allowInline = inlineLeaves
	return group, ok
}
func readProjection(ctx context.Context, store *packagecache.DiskStore, limit uint64, key packagecache.Key, public moduleinterface.Hash, owner hir.PackageID, path string) (PartialBodies, bool) {
	record, found := store.GetWithOptions(key, packagecache.DiskGetOptions{Context: ctx})
	if !found {
		return PartialBodies{}, false
	}
	var m moduleRecord
	if record.PublicInterface == public && len(record.Artifacts) == 1 && record.Artifacts[0].Kind == packagecache.ArtifactMIR {
		data := record.Artifacts[0].Data
		if uint64(len(data)) <= limit && json.Unmarshal(data, &m) == nil && len(m.Functions) > 0 {
			canonical, err := json.Marshal(m)
			if err == nil && bytes.Equal(data, canonical) {
				return PartialBodies{discard: func() bool { return store.DeleteIfMatch(record) }, owner: owner, source: path, descriptor: m.Context, bodies: m.Functions, orders: m.LocalOrder}, true
			}
		}
	}
	store.DeleteIfMatch(record)
	return PartialBodies{}, false
}

// FirstPartialEdit is an admission hint, never a source of executable data.
// A repeated request (or an unavailable hint store) publishes normally.
// The hint lives under a disjoint key in the same bounded disposable store.
func (cache *StableCache) FirstPartialEdit(key packagecache.Key, public moduleinterface.Hash) bool {
	hint := sha256.Sum256(append([]byte("fairyc.partial-edit/1:"), key[:]...))
	if cache.store.MayContain(hint) {
		return false
	}
	return cache.store.Put(packagecache.Record{Key: hint, PublicInterface: public, Artifacts: []packagecache.Artifact{{Kind: packagecache.ArtifactObject, Data: []byte("partial-edit")}}}) == nil
}
