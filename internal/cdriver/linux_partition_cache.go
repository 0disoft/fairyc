package cdriver

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/packagecache"
)

const maxCachedLinuxPartitions = 128

type linuxPartitionCache struct {
	store       *packagecache.DiskStore
	batch       *packagecache.DiskBatch
	publish     sync.Mutex // DiskBatch has a single caller.
	identity    runtimeObjectIdentity
	preprocess  []string
	environment []string
	header      [32]byte
}

func newLinuxPartitionCache(toolchain Toolchain, profile Profile, flags []string, directory, header string, generatedCount int) *linuxPartitionCache {
	if generatedCount > maxCachedLinuxPartitions {
		return nil
	}
	compiler, err := readArtifact(toolchain.Path)
	if err != nil {
		return nil
	}
	limits := runtimeObjectLimits()
	limits.MaxEntries = maxCachedLinuxPartitions
	store, err := openNativeObjectStore("native-linux-partitions-v1", limits)
	if err != nil {
		return nil
	}
	environment := append(os.Environ(), "LC_ALL=C", "LANG=C")
	return &linuxPartitionCache{
		store: store, batch: store.BeginBatch(), header: sourceDigest(header),
		preprocess:  append(append([]string(nil), flags...), "-E"),
		environment: append(append([]string(nil), environment...), "TMPDIR="+directory),
		identity: runtimeObjectIdentity{
			CompilerPath: toolchain.Path, CompilerVersion: toolchain.Version, CompilerDigest: sha256.Sum256(compiler),
			Target: string(toolchain.Target), Libc: toolchain.Libc, Mode: C11ConsumerMode, Profile: profile,
			Flags: linuxRuntimeSnapshotFlags(toolchain.Name, flags), Environment: canonicalRuntimeEnvironment(environment),
		},
	}
}

func (cache *linuxPartitionCache) close() {
	_ = cache.batch.Close()
	_ = cache.store.Close()
}

// materialize returns the observed generation only for a reused object. A
// failed snapshot or cache operation allows the ordinary C path to proceed.
func (cache *linuxPartitionCache) materialize(ctx context.Context, directory, part, source, object string) (bool, packagecache.Record) {
	preprocessed, err := preprocessRuntimeContext(ctx, cache.identity.CompilerPath, cache.environment, directory,
		append(append([]string(nil), cache.preprocess...), part))
	if err != nil {
		return false, packagecache.Record{}
	}
	identity := cache.identity
	var inputs [64]byte
	copy(inputs[:32], cache.header[:])
	sourceHash := sourceDigest(source)
	copy(inputs[32:], sourceHash[:])
	identity.Source = sha256.Sum256(inputs[:])
	identity.Preprocessed = sourceDigest(preprocessed)
	key := identity.cacheKey("fairyc.native-linux-partition-object/1")
	objectPath := filepath.Join(directory, object)
	if record, found := cache.store.Get(key); found {
		if record.PublicInterface == moduleinterface.Hash(key) && len(record.Artifacts) == 1 &&
			record.Artifacts[0].Kind == packagecache.ArtifactObject && validateLinuxRuntimeObject(record.Artifacts[0].Data) == nil &&
			os.WriteFile(objectPath, record.Artifacts[0].Data, 0o600) == nil {
			return true, record
		}
		cache.store.DeleteIfMatch(record)
	}

	// Compile the snapshot that was hashed so header changes between the
	// lookup and the object compilation cannot publish bytes under a stale key.
	snapshot := strings.TrimSuffix(part, ".c") + ".i"
	if err := os.WriteFile(filepath.Join(directory, snapshot), []byte(preprocessed), 0o600); err != nil {
		return false, packagecache.Record{}
	}
	defer os.Remove(filepath.Join(directory, snapshot))
	args := append(append([]string(nil), identity.Flags...), "-c", snapshot, "-o", object)
	if err := runPartitionCommand(ctx, identity.CompilerPath, directory, args...); err != nil {
		return false, packagecache.Record{}
	}
	contents, err := readArtifact(objectPath)
	if err != nil || validateLinuxRuntimeObject(contents) != nil {
		return false, packagecache.Record{}
	}
	cache.publish.Lock()
	_ = cache.batch.Put(packagecache.Record{Key: key, PublicInterface: moduleinterface.Hash(key),
		Artifacts: []packagecache.Artifact{{Kind: packagecache.ArtifactObject, Data: contents}}})
	cache.publish.Unlock()
	return true, packagecache.Record{}
}
