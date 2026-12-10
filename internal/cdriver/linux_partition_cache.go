package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/0disoft/fairyc/internal/packagecache"
)

const (
	maxCachedLinuxPartitions = 128
	// The shared probe runs before the parallel compiles. Small builds keep
	// their direct per-partition lookups to avoid adding serial work.
	minGeneratedSnapshotPartitions = 4
)

type linuxPartitionCache struct {
	store       *packagecache.DiskStore
	batch       *packagecache.DiskBatch
	publish     sync.Mutex // DiskBatch has a single caller.
	identity    runtimeObjectIdentity
	preprocess  []string
	environment []string
	header      [32]byte
	context     [32]byte
}

func newLinuxPartitionCache(ctx context.Context, toolchain Toolchain, profile Profile, flags []string, directory, header string, generatedCount int, generatedOnly bool) *linuxPartitionCache {
	if generatedCount > maxCachedLinuxPartitions {
		return nil
	}
	compiler, err := readArtifact(toolchain.Path)
	if err != nil {
		return nil
	}
	limits := runtimeObjectLimits()
	limits.MaxEntries = maxCachedLinuxPartitions
	store, err := openNativeObjectStore("native-linux-partitions-v2", limits)
	if err != nil {
		return nil
	}
	environment := append(os.Environ(), "LC_ALL=C", "LANG=C")
	cache := &linuxPartitionCache{
		store: store, batch: store.BeginBatch(), header: sourceDigest(header),
		preprocess:  append(append([]string(nil), flags...), "-E"),
		environment: append(append([]string(nil), environment...), "TMPDIR="+directory),
		identity: runtimeObjectIdentity{
			CompilerPath: toolchain.Path, CompilerVersion: toolchain.Version, CompilerDigest: sha256.Sum256(compiler),
			Target: string(toolchain.Target), Libc: toolchain.Libc, Mode: C11ConsumerMode, Profile: profile,
			Flags: linuxRuntimeSnapshotFlags(toolchain.Name, flags), Environment: canonicalRuntimeEnvironment(environment),
		},
	}
	if generatedOnly && generatedCount >= minGeneratedSnapshotPartitions && bytes.HasPrefix(compiler, []byte("\x7fELF")) &&
		systemGCCSnapshot(toolchain, environment) && generatedPartitionHeader(header) {
		cache.observeGeneratedContext(ctx, directory)
	}
	return cache
}

func (cache *linuxPartitionCache) close() {
	_ = cache.batch.Close()
	_ = cache.store.Close()
}

// materialize returns the observed generation only for a reused object. A
// failed snapshot or cache operation allows the ordinary C path to proceed.
func (cache *linuxPartitionCache) materialize(ctx context.Context, directory, part, source, object string) (available bool, reused packagecache.Record, snapshotHit bool) {
	identity := cache.identity
	var inputs [64]byte
	copy(inputs[:32], cache.header[:])
	sourceHash := sourceDigest(source)
	copy(inputs[32:], sourceHash[:])
	identity.Source = sha256.Sum256(inputs[:])
	objectPath := filepath.Join(directory, object)
	if cache.context != ([32]byte{}) && generatedPartitionBody(source) {
		shortcut := identity
		// The body may expand a source-location macro. Bind the exact relative
		// filename as well as the bytes and the observed shared context.
		shortcut.Source = sha256.Sum256(append(inputs[:], part...))
		shortcut.Preprocessed = cache.context
		key := shortcut.cacheKey("fairyc.native-linux-generated-snapshot/2")
		record, reason := restoreNativeObject(cache.store, key, objectPath, validateLinuxRuntimeObject)
		observeNativeObject(ctx, "partition_snapshot", reason)
		if reason == "hit" {
			return true, record, true
		}
		args := append(slices.Clone(cache.preprocess), "-dD", "-Werror=date-time", part)
		preprocessed, err := preprocessRuntimeContext(ctx, identity.CompilerPath, cache.environment, directory, args)
		if err == nil {
			// Check the prefix from the very snapshot being compiled. A system
			// header can change after the probe or take a different branch in
			// this file. Neither snapshot may populate the shortcut in that case.
			if observed, valid := generatedContextDigest(preprocessed, part); valid && observed == cache.context {
				return cache.compileSnapshot(ctx, key, directory, part, object, preprocessed), packagecache.Record{}, false
			}
		}
	}
	preprocessed, err := preprocessRuntimeContext(ctx, identity.CompilerPath, cache.environment, directory,
		append(slices.Clone(cache.preprocess), part))
	if err != nil {
		observeNativeObject(ctx, "partition", "snapshot_unavailable")
		return false, packagecache.Record{}, false
	}
	identity.Preprocessed = sourceDigest(preprocessed)
	key := identity.cacheKey("fairyc.native-linux-partition-object/2")
	record, reason := restoreNativeObject(cache.store, key, objectPath, validateLinuxRuntimeObject)
	observeNativeObject(ctx, "partition", reason)
	if reason == "hit" {
		return true, record, false
	}
	return cache.compileSnapshot(ctx, key, directory, part, object, preprocessed), packagecache.Record{}, false
}

func (cache *linuxPartitionCache) compileSnapshot(ctx context.Context, key packagecache.Key, directory, part, object, preprocessed string) bool {
	// Compile the snapshot that was hashed so header changes between the
	// lookup and the object compilation cannot publish bytes under a stale key.
	snapshot := strings.TrimSuffix(part, ".c") + ".i"
	if err := os.WriteFile(filepath.Join(directory, snapshot), []byte(preprocessed), 0o600); err != nil {
		return false
	}
	defer os.Remove(filepath.Join(directory, snapshot))
	args := append(slices.Clone(cache.identity.Flags), "-c", snapshot, "-o", object)
	if err := runNativePartitionCommand(ctx, "compile", cache.identity.CompilerPath, directory, cache.environment, args...); err != nil {
		return false
	}
	contents, err := readArtifact(filepath.Join(directory, object))
	if err != nil || validateLinuxRuntimeObject(contents) != nil {
		return false
	}
	cache.publish.Lock()
	_ = cache.batch.Put(nativeObjectRecord(key, contents))
	cache.publish.Unlock()
	return true
}
