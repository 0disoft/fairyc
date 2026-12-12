package cdriver

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/packagecache"
)

const maxRuntimePreprocessedBytes = 16 * 1024 * 1024

type runtimeStoreOpener func() (*packagecache.DiskStore, error)

// RuntimeObjectCacheStatus describes work avoided, not elapsed-time savings.
type RuntimeObjectCacheStatus string

const (
	RuntimeCacheBypass    RuntimeObjectCacheStatus = "bypass"
	RuntimeCacheMiss      RuntimeObjectCacheStatus = "miss"
	RuntimeCacheHit       RuntimeObjectCacheStatus = "hit"
	RuntimeCacheRecovered RuntimeObjectCacheStatus = "recovered"
)

// A runtime key describes the compiler's exact input, never the generated unit.
// The preprocessed snapshot is also the input to object compilation, closing the
// header-change race between preprocessing and compiling the original source.
type runtimeObjectIdentity struct {
	Version         string
	Host            string
	CompilerPath    string
	CompilerVersion string
	CompilerDigest  [32]byte
	Target          string
	Libc            string
	SDKVersion      string `json:",omitempty"`
	Mode            ConsumerMode
	Profile         Profile
	Flags           []string
	Environment     []string
	Source          [32]byte
	Preprocessed    [32]byte
}

func (identity runtimeObjectIdentity) key() packagecache.Key {
	identity.Environment = canonicalRuntimeEnvironment(identity.Environment)
	return identity.cacheKey("fairyc.native-runtime-object/1")
}

func (identity runtimeObjectIdentity) cacheKey(version string) packagecache.Key {
	identity.Version = version
	identity.Host = runtime.GOOS + "/" + runtime.GOARCH
	encoded, _ := json.Marshal(identity)
	return packagecache.Key(sha256.Sum256(encoded))
}

// exec.Cmd uses the last value of a duplicated environment name. Hash that
// effective environment rather than sorting conflicting duplicates together.
func canonicalRuntimeEnvironment(environment []string) []string {
	values := make(map[string]string, len(environment))
	for _, entry := range environment {
		name, value, found := strings.Cut(entry, "=")
		if !found || name == "" {
			continue
		}
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		values[name] = value
	}
	result := make([]string, 0, len(values))
	for name, value := range values {
		result = append(result, name+"="+value)
	}
	slices.Sort(result)
	return result
}

// Partition stores share admission limits and input encoding. Keep tool flags,
// snapshot verification and cache domains specific to each native driver.
const maxCachedPartitions = 128

func openPartitionStore(name string) (*packagecache.DiskStore, error) {
	limits := runtimeObjectLimits()
	limits.MaxEntries = maxCachedPartitions
	return openNativeObjectStore(name, limits)
}

func partitionInputs(header [32]byte, source string) [64]byte {
	var inputs [64]byte
	copy(inputs[:32], header[:])
	digest := sourceDigest(source)
	copy(inputs[32:], digest[:])
	return inputs
}

func openRuntimeObjectStore() (*packagecache.DiskStore, error) {
	return openNativeObjectStore("native-runtime-v1", runtimeObjectLimits())
}

func openNativeObjectStore(name string, limits packagecache.DiskLimits) (*packagecache.DiskStore, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, err
	}
	boundary, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer boundary.Close()
	return packagecache.NewDiskStoreInRoot(boundary, filepath.Join("fairyc", name), limits)
}

func runtimeObjectLimits() packagecache.DiskLimits {
	return packagecache.DiskLimits{MaxEntries: 64, MaxBytes: 64 * 1024 * 1024,
		MaxRecordBytes: 16 * 1024 * 1024, TempMaxAge: 24 * time.Hour}
}

// Cache errors are deliberately disposable. Only compilation/link errors fail
// a build. A rejected hit gets exactly one fresh compile and link attempt.
func useRuntimeObject(store *packagecache.DiskStore, key packagecache.Key,
	compile func() ([]byte, error), validate func([]byte) error, link func([]byte) error,
) (RuntimeObjectCacheStatus, error) {
	return useObservedObject(context.Background(), "", store, key, compile, validate, link)
}

func useObservedObject(ctx context.Context, kind string, store *packagecache.DiskStore, key packagecache.Key,
	compile func() ([]byte, error), validate func([]byte) error, link func([]byte) error,
) (RuntimeObjectCacheStatus, error) {
	status := RuntimeCacheBypass
	reason := "store_unavailable"
	if store != nil {
		status = RuntimeCacheMiss
		record, outcome := lookupNativeObject(store, key, validate)
		reason = outcome
		if reason == "hit" {
			err := link(record.Artifacts[0].Data)
			if err == nil || buildInterrupted(err) {
				observeNativeObject(ctx, kind, "hit")
				return RuntimeCacheHit, err
			}
			status = RuntimeCacheRecovered
			reason = "link_rejected"
			store.DeleteIfMatch(record)
		}
	}
	observeNativeObject(ctx, kind, reason)
	object, err := compile()
	if err != nil {
		return status, err
	}
	if err := validate(object); err != nil {
		return status, err
	}
	if err := link(object); err != nil {
		return status, err
	}
	if store != nil {
		_ = store.Put(nativeObjectRecord(key, object))
	}
	return status, nil
}

func nativeObjectRecord(key packagecache.Key, object []byte) packagecache.Record {
	return packagecache.Record{Key: key, PublicInterface: moduleinterface.Hash(key),
		Artifacts: []packagecache.Artifact{{Kind: packagecache.ArtifactObject, Data: object}}}
}

func lookupNativeObject(store *packagecache.DiskStore, key packagecache.Key, validate func([]byte) error) (packagecache.Record, string) {
	record, found := store.Get(key)
	if !found {
		return packagecache.Record{}, "no_record"
	}
	if record.PublicInterface == moduleinterface.Hash(key) && len(record.Artifacts) == 1 &&
		record.Artifacts[0].Kind == packagecache.ArtifactObject && validate(record.Artifacts[0].Data) == nil {
		return record, "hit"
	}
	store.DeleteIfMatch(record)
	return packagecache.Record{}, "invalid_object"
}

func restoreNativeObject(store *packagecache.DiskStore, key packagecache.Key, objectPath string, validate func([]byte) error) (packagecache.Record, string) {
	record, reason := lookupNativeObject(store, key, validate)
	if reason == "hit" && os.WriteFile(objectPath, record.Artifacts[0].Data, 0o600) != nil {
		store.DeleteIfMatch(record)
		return packagecache.Record{}, "input_unavailable"
	}
	return record, reason
}

// Preprocessor stdout is kept separate from diagnostics: warnings must never
// become C input. An oversized/failed snapshot causes the uncached build path.
func preprocessRuntime(path string, environment []string, directory string, arguments []string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	return preprocessRuntimeContext(ctx, path, environment, directory, arguments)
}

func preprocessRuntimeContext(ctx context.Context, path string, environment []string, directory string, arguments []string) (string, error) {
	stdout, _, err := capturePreprocessing(ctx, path, environment, directory, arguments)
	return stdout, err
}

func capturePreprocessing(ctx context.Context, path string, environment []string, directory string, arguments []string) (string, string, error) {
	return capturePreprocessingWithRunner(ctx, path, environment, directory, arguments, (*exec.Cmd).Run)
}

func capturePreprocessingWithRunner(ctx context.Context, path string, environment []string, directory string, arguments []string, run func(*exec.Cmd) error) (string, string, error) {
	defer startNativeStep(ctx, "preprocess")()
	command := exec.CommandContext(ctx, path, arguments...)
	configureToolCancellation(command)
	command.WaitDelay = 2 * time.Second
	command.Dir = directory
	command.Env = environment
	output := newBoundedProcessOutput(maxRuntimePreprocessedBytes)
	command.Stdout, command.Stderr = output.stdoutWriter(), output.stderrWriter()
	err := run(command)
	stdout, stderr, truncated := output.values()
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	if truncated || err != nil || stdout == "" {
		return "", "", fmt.Errorf("runtime preprocessing failed: %v: %s", err, stderr)
	}
	return stdout, stderr, nil
}
