package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/0disoft/fairyc/internal/packagecache"
)

// HostCache is scoped to one build. It never approves a workspace lock.
type HostCache struct {
	store *packagecache.DiskStore
	tools []string
	stamp [32]byte
	key   [32]byte
}

// OpenHostCache supports the same packaged GCC and fixed relocation
// launcher as the Linux executable cache. Include the real driver as well
// as the launcher, subprocesses and effective search paths.
func OpenHostCache(ctx context.Context, cc string) (*HostCache, string) {
	if resolved, issue := finalGCC(); issue != nil || resolved != cc {
		return nil, "unsupported_toolchain"
	}
	version, err := runBoundedContext(ctx, commandTimeout, cc, "-v")
	if err != nil || !strings.HasPrefix(version, "Using built-in specs.\nCOLLECT_GCC=") || strings.Contains(version, "Reading specs from ") {
		return nil, "unknown_specs"
	}
	driver := strings.TrimPrefix(strings.SplitN(version, "\n", 3)[1], "COLLECT_GCC=")
	if !filepath.IsAbs(driver) {
		return nil, "unknown_driver"
	}
	tools, err := gccSubtools(ctx, cc)
	if err != nil {
		return nil, "unknown_tools"
	}
	tools = append(tools, cc, driver)
	search, err := runBoundedContext(ctx, commandTimeout, cc, "-print-search-dirs")
	if err != nil {
		return nil, "unknown_search"
	}
	found := 0
	for line := range strings.SplitSeq(search, "\n") {
		if !strings.HasPrefix(line, "libraries: =") && !strings.HasPrefix(line, "programs: =") {
			continue
		}
		_, paths, _ := strings.Cut(line, "=")
		for _, path := range filepath.SplitList(paths) {
			if !filepath.IsAbs(path) {
				return nil, "unknown_search"
			}
			tools = append(tools, path)
		}
		found++
	}
	stamp, ok := finalSignature(tools)
	if !ok || found != 2 {
		return nil, "unknown_tools"
	}
	data, err := json.Marshal([]any{"fairyc.host-toolchain/1", tools, stamp, version, search, canonicalRuntimeEnvironment(os.Environ())})
	if err != nil {
		return nil, "unknown_tools"
	}
	store, err := openNativeObjectStore("native-host-v1", runtimeObjectLimits())
	if err != nil {
		return nil, "store_unavailable"
	}
	return &HostCache{store: store, tools: tools, stamp: stamp, key: sha256.Sum256(data)}, "enabled"
}

func (c *HostCache) Close() { c.store.Close() }
func (c *HostCache) Unchanged() bool {
	stamp, ok := finalSignature(c.tools)
	return ok && stamp == c.stamp
}

func (c *HostCache) keyFor(kind string, inputs any) packagecache.Key {
	data, _ := json.Marshal([]any{kind, c.key, inputs})
	return sha256.Sum256(data)
}

func (c *HostCache) ObjectKey(target, profile, compiler, source, preprocessed string, flags []string) packagecache.Key {
	return c.keyFor("host-object/v1", []any{target, profile, compiler, source, preprocessed, flags})
}

func (c *HostCache) Restore(key packagecache.Key, path string) bool {
	_, reason := restoreNativeObject(c.store, key, path, validateLinuxRuntimeObject)
	return reason == "hit"
}

func (c *HostCache) RememberObject(key packagecache.Key, path string) {
	b, err := readArtifact(path)
	if err == nil && validateLinuxRuntimeObject(b) == nil {
		_ = c.store.Put(nativeObjectRecord(key, b))
	}
}

// The link report names selected dependencies. GNU ld's search trace also
// identifies unsuccessful lookups that may start shadowing them later.
type hostEvidence struct {
	Paths     []string
	Signature [32]byte
}

func hostLinkEvidence(dir string, trace []byte, objects []string) (hostEvidence, bool) {
	var empty hostEvidence
	if !bytes.HasPrefix(trace, []byte("GNU ld (GNU Binutils")) || len(trace) > 2<<20 {
		return empty, false
	}
	deps, err := readGNUDependencies(dir, "link.d", "library.so")
	if err != nil {
		return empty, false
	}
	local := map[string]bool{"exports.map": false}
	for _, name := range objects {
		local[name] = false
	}
	paths := map[string]bool{}
	add := func(path string) bool {
		if !filepath.IsAbs(path) || !utf8.ValidString(path) || strings.ContainsAny(path, " \r\n\t\\$") {
			return false
		}
		paths[path] = true
		return len(paths) <= 1024
	}
	for _, name := range deps {
		if _, ok := local[name]; ok {
			local[name] = true
			continue
		}
		if !add(name) {
			return empty, false
		}
	}
	for _, seen := range local {
		if !seen {
			return empty, false
		}
	}
	if len(paths) == 0 {
		return empty, false
	}
	pending := map[string]bool{}
	for path := range paths {
		pending[path] = true
	}
	for line := range strings.SplitSeq(string(trace), "\n") {
		attempt, ok := strings.CutPrefix(line, "attempt to open ")
		if !ok {
			continue
		}
		name, _, ok := strings.Cut(attempt, " ")
		if !ok {
			return empty, false
		}
		if attempt != name+" failed" && attempt != name+" succeeded" {
			return empty, false
		}
		if !filepath.IsAbs(name) {
			if local[name] {
				continue
			}
			// Searches relative to the fresh staging directory can only miss.
			if filepath.Base(name) != name || attempt != name+" failed" {
				return empty, false
			}
			if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
				return empty, false
			}
			continue
		}
		if attempt == name+" failed" {
			if _, err := os.Stat(name); !os.IsNotExist(err) {
				return empty, false
			}
		} else {
			delete(pending, name)
		}
		if !add(name) {
			return empty, false
		}
	}
	if len(pending) > 0 {
		return empty, false
	}
	e := hostEvidence{}
	for path := range paths {
		e.Paths = append(e.Paths, path)
	}
	slices.Sort(e.Paths)
	var ok bool
	e.Signature, ok = finalSignature(e.Paths)
	return e, ok
}

// Image data is only usable when the caller recomputes the original lock
// from the entire logical command stream and the returned bytes.
func (c *HostCache) Image(inputs [32]byte, verify func([]byte) bool) []byte {
	key := c.keyFor("host-image/v2", inputs)
	record, ok := c.store.Get(key)
	if !ok {
		return nil
	}
	if len(record.Artifacts) == 1 {
		header, image, found := bytes.Cut(record.Artifacts[0].Data, []byte{'\n'})
		var e hostEvidence
		if found && len(header) <= 1<<20 && json.Unmarshal(header, &e) == nil && len(e.Paths) > 0 && verify(image) {
			if stamp, ok := finalSignature(e.Paths); ok && stamp == e.Signature && c.Unchanged() {
				return image
			}
		}
	}
	c.store.DeleteIfMatch(record)
	return nil
}

func (c *HostCache) RememberImage(inputs [32]byte, dir string, trace []byte, objects []string, image []byte) bool {
	e, ok := hostLinkEvidence(dir, trace, objects)
	if !ok || !c.Unchanged() {
		return false
	}
	header, err := json.Marshal(e)
	if err != nil {
		return false
	}
	return c.store.Put(nativeObjectRecord(c.keyFor("host-image/v2", inputs), append(append(header, '\n'), image...))) == nil
}
