package cdriver

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/target"
)

const (
	windowsPartitionStoreName = "native-windows-partitions-v1"
	minCachedWindowsUnitBytes = 64 << 10
	maxCachedWindowsUnits     = 128
)

type windowsPartitionCache struct {
	store      *packagecache.DiskStore
	batch      *packagecache.DiskBatch
	identity   runtimeObjectIdentity
	headerHash [32]byte
	directory  string
	timeout    time.Duration
	env        []string
}

type windowsPartitionObject struct {
	key    packagecache.Key
	digest [32]byte
	reused bool
}

func newWindowsPartitionCache(tc WindowsHostToolchain, profile Profile, directory, header string, units []string, timeout time.Duration) *windowsPartitionCache {
	if profile != OptimizedProfile || len(units) > maxCachedWindowsUnits {
		return nil
	}
	large := false
	for _, unit := range units {
		if len(unit) >= minCachedWindowsUnitBytes {
			large = true
			break
		}
	}
	if !large {
		return nil
	}
	environment := canonicalRuntimeEnvironment(tc.Environment)
	if environmentValue(environment, "CL") != "" || environmentValue(environment, "_CL_") != "" {
		return nil
	}
	// cl delegates C compilation and optimization to these sibling binaries.
	var components [3][32]byte
	for index, filename := range []string{tc.Path, filepath.Join(filepath.Dir(tc.Path), "c1.dll"), filepath.Join(filepath.Dir(tc.Path), "c2.dll")} {
		data, err := readArtifact(filename)
		if err != nil {
			return nil
		}
		components[index] = sha256.Sum256(data)
	}
	var compiler [96]byte
	for index, digest := range components {
		copy(compiler[index*32:], digest[:])
	}
	limits := runtimeObjectLimits()
	limits.MaxEntries = maxCachedWindowsUnits
	store, err := openNativeObjectStore(windowsPartitionStoreName, limits)
	if err != nil {
		return nil
	}
	return &windowsPartitionCache{
		store: store, batch: store.BeginBatch(), headerHash: sourceDigest(header),
		directory: directory, timeout: timeout, env: tc.Environment,
		identity: runtimeObjectIdentity{
			CompilerPath: tc.Path, CompilerVersion: tc.Version, CompilerDigest: sha256.Sum256(compiler[:]),
			Target: string(target.X8664WindowsMSVC), SDKVersion: tc.SDKVersion, Mode: C11ConsumerMode,
			Profile: profile, Environment: environment,
		},
	}
}

func (cache *windowsPartitionCache) close() {
	_ = cache.batch.Close()
	_ = cache.store.Close()
}

// materialize attempts only generated bodies. Its fallback compiles the original
// source and reports the regular MSVC diagnostics.
func (cache *windowsPartitionCache) materialize(ctx context.Context, source windowsMSVCSource, objectName string, flags []string) (windowsPartitionObject, bool, error) {
	if len(source.Contents) < minCachedWindowsUnitBytes || !strings.HasPrefix(source.Name, "fy_unit_") {
		return windowsPartitionObject{}, false, nil
	}
	identity := cache.identity
	identity.Flags = flags
	snapshot, err := preprocessWindowsBuild(ctx, identity.CompilerPath, cache.env, cache.directory, cache.timeout,
		append(append([]string{}, flags...), "/EP", source.Name))
	if err != nil {
		if buildInterrupted(err) {
			return windowsPartitionObject{}, false, buildStep("preprocess", source.Name, cache.directory, err)
		}
		return windowsPartitionObject{}, false, nil
	}
	var inputs [64]byte
	copy(inputs[:32], cache.headerHash[:])
	digest := sourceDigest(source.Contents)
	copy(inputs[32:], digest[:])
	identity.Source = sha256.Sum256(inputs[:])
	identity.Preprocessed = sourceDigest(snapshot)
	key := identity.cacheKey("fairyc.native-windows-partition-object/1")
	objectPath := filepath.Join(cache.directory, objectName)
	if record, found := cache.store.Get(key); found {
		if record.PublicInterface == moduleinterface.Hash(key) && len(record.Artifacts) == 1 &&
			record.Artifacts[0].Kind == packagecache.ArtifactObject && inspectProjectObject(record.Artifacts[0].Data) == nil &&
			os.WriteFile(objectPath, record.Artifacts[0].Data, 0o600) == nil {
			return windowsPartitionObject{key: key, digest: sha256.Sum256(record.Artifacts[0].Data), reused: true}, true, nil
		}
		cache.store.DeleteIfMatch(record)
	}

	// Compile the exact snapshot used by the key, even if external headers
	// change before MSVC starts generating the object.
	snapshotName := strings.TrimSuffix(source.Name, ".c") + ".i"
	if err := os.WriteFile(filepath.Join(cache.directory, snapshotName), []byte(snapshot), 0o600); err != nil {
		return windowsPartitionObject{}, false, nil
	}
	defer os.Remove(filepath.Join(cache.directory, snapshotName))
	if err := runWindowsProjectCompileCommand(ctx, identity.CompilerPath, cache.env, cache.directory, maxProcessOutput,
		cache.timeout, append(append([]string{}, flags...), "/c", snapshotName, "/Fo:"+objectPath)...); err != nil {
		if buildInterrupted(err) {
			return windowsPartitionObject{}, false, buildStep("compile", source.Name, cache.directory, err)
		}
		return windowsPartitionObject{}, false, nil
	}
	contents, err := readArtifact(objectPath)
	if err != nil || inspectProjectObject(contents) != nil {
		return windowsPartitionObject{}, false, nil
	}
	_ = cache.batch.Put(packagecache.Record{Key: key, PublicInterface: moduleinterface.Hash(key),
		Artifacts: []packagecache.Artifact{{Kind: packagecache.ArtifactObject, Data: contents}}})
	return windowsPartitionObject{key: key, digest: sha256.Sum256(contents)}, true, nil
}

func (cache *windowsPartitionCache) discard(object windowsPartitionObject) {
	if record, found := cache.store.Get(object.key); found && len(record.Artifacts) == 1 &&
		record.Artifacts[0].Kind == packagecache.ArtifactObject && sha256.Sum256(record.Artifacts[0].Data) == object.digest {
		cache.store.DeleteIfMatch(record)
	}
}
