package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/0disoft/fairyc/internal/packagecache"
)

const (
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
	if generatedCount > maxCachedPartitions {
		return nil
	}
	compiler, err := readArtifact(toolchain.Path)
	if err != nil {
		return nil
	}
	store, err := openPartitionStore("native-linux-partitions-v2")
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
func (cache *linuxPartitionCache) materialize(ctx context.Context, directory, part, source, object string, runtimeUnit bool) (available bool, reused packagecache.Record, snapshotHit bool) {
	identity := cache.identity
	inputs := partitionInputs(cache.header, source)
	identity.Source = sha256.Sum256(inputs[:])
	lane, domain := "partition", "fairyc.native-linux-partition-object/2"
	if runtimeUnit {
		lane, domain = "runtime", "fairyc.native-linux-partition-runtime/1"
		identity.Source = sourceDigest(source)
	}
	objectPath := filepath.Join(directory, object)
	if !runtimeUnit && cache.context != ([32]byte{}) && generatedPartitionBody(source) {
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
		observeNativeObject(ctx, lane, "snapshot_unavailable")
		return false, packagecache.Record{}, false
	}
	identity.Preprocessed = sourceDigest(preprocessed)
	key := identity.cacheKey(domain)
	record, reason := restoreNativeObject(cache.store, key, objectPath, validateLinuxRuntimeObject)
	observeNativeObject(ctx, lane, reason)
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

// materializeLocked regenerates the dependency report even for hits. The
// preprocessed bytes used for lookup are also the compiler input on a miss.
// Return false to rerun the normal command with original diagnostics.
func (cache *linuxPartitionCache) materializeLocked(ctx context.Context, dir, part, source, object, lane string, args []string, lock *NativeLock) (bool, packagecache.Record) {
	var empty packagecache.Record
	if volatileCInput(source) {
		observeNativeObject(ctx, lane, "volatile_input")
		return false, empty
	}
	preprocess := append(slices.Clone(args), "-E", "-Werror=date-time", part)
	text, err := preprocessRuntimeContext(ctx, cache.identity.CompilerPath, cache.environment, dir, preprocess)
	if err != nil || strings.Contains(text, ".incbin") || strings.Contains(text, ".include") {
		observeNativeObject(ctx, lane, "snapshot_unavailable")
		return false, empty
	}
	deps, err := readGNUDependencies(dir, part+".d", "fairy")
	if err != nil {
		observeNativeObject(ctx, lane, "dependency_unavailable")
		return false, empty
	}
	identity := cache.identity
	identity.CompilerDigest = lock.tools.key
	identity.Preprocessed = sourceDigest(text)
	h := sha256.New()
	fmt.Fprintf(h, "%q %q %x", part, args, sourceDigest(source))
	for _, path := range deps {
		switch path {
		case part:
			continue
		case "fy_bootstrap.h":
			fmt.Fprintf(h, " header=%x", cache.header)
		default:
			if !filepath.IsAbs(path) {
				return false, empty
			}
			hash, err := nativeFileHash(path)
			if err != nil {
				return false, empty
			}
			if prior, loaded := lock.observed.LoadOrStore(filepath.Clean(path), hash); loaded && prior != hash {
				observeNativeObject(ctx, lane, "dependency_changed")
				return false, empty
			}
			fmt.Fprintf(h, " %q %x", path, hash)
		}
	}
	copy(identity.Source[:], h.Sum(nil))
	key := identity.cacheKey("fairyc.native-locked-partition/1")
	record, reason := restoreNativeObject(cache.store, key, filepath.Join(dir, object), validateLinuxRuntimeObject)
	observeNativeObject(ctx, lane, reason)
	if reason == "hit" {
		return true, record
	}
	return cache.compileSnapshot(ctx, key, dir, part, object, text), empty
}
