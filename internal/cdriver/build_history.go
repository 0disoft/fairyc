package cdriver

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/buildidentity"
)

// NativeEvidence is diagnostic only. Neither field authorizes image reuse.
type NativeEvidence struct {
	Headers, Tools [32]byte
	Files          map[string][32]byte `json:"files,omitempty"`
}

// CompareBuildInputs compares successful v2 observations, not necessarily the
// build which supplied a cache entry. Only fixed category names and digests
// enter the disposable store. A failed observation never fails a build.
func (c *FinalBuild) CompareBuildInputs(root string, tc Toolchain, current map[string][32]byte, files map[string][]string) ([]string, bool) {
	if c == nil {
		return nil, false
	}
	id, err := buildidentity.Current()
	if err != nil {
		return nil, false
	}
	current["compiler"] = id
	current["toolchain"] = sha256.Sum256([]byte(fmt.Sprintf("%q %x", tc, c.evidence.Tools)))
	if c.evidence.Headers != [32]byte{} {
		current["headers"] = c.evidence.Headers
	}
	limits := runtimeObjectLimits()
	// Persist only hashed paths. Basenames are reconstructed from this build.
	for name, sum := range c.evidence.Files {
		current["headers/"+name] = sum
	}
	labels := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(current)) {
		sum := current[key]
		category, path, ok := strings.Cut(key, "/")
		if !ok {
			continue
		}
		delete(current, key)
		if len(labels) >= 512 {
			continue
		}
		id := fmt.Sprintf("%s/%x", category, sha256.Sum256([]byte(path)))
		labels[id] = filepath.Base(path)
		current[id] = sum
	}
	limits.MaxRecordBytes = 128 << 10
	limits.MaxBytes = 2 << 20
	store, err := openNativeObjectStore("build-explanation-v2-files", limits)
	if err != nil {
		return nil, false
	}
	defer store.Close()
	key := sha256.Sum256([]byte(root))
	var previous map[string][32]byte
	record, result := lookupNativeObject(store, key, func(data []byte) error { return json.Unmarshal(data, &previous) })
	known := result == "hit" && len(previous) != 0
	changed := []string{}
	for category, digest := range current {
		prior, found := previous[category]
		if name, ok := labels[category]; ok {
			if !found || prior != digest {
				kind, _, _ := strings.Cut(category, "/")
				files[kind] = append(files[kind], name)
			}
			continue
		}
		if !found || prior == [32]byte{} {
			known = false
		}
		if prior != digest {
			changed = append(changed, category)
		}
	}
	for key := range previous {
		if !strings.Contains(key, "/") {
			if _, ok := current[key]; !ok {
				known = false
			}
		}
	}
	if !known || len(changed) != 0 || len(files) != 0 || len(previous) != len(current) {
		data, err := json.Marshal(current)
		if err != nil {
			return nil, false
		}
		if result == "hit" && !store.DeleteIfMatch(record) {
			return nil, false
		}
		if store.Put(nativeObjectRecord(key, data)) != nil {
			return nil, false
		}
	}
	if !known {
		return nil, false
	}
	slices.Sort(changed)
	return changed, true
}

// ChangedHeaders diagnoses a rejected image even if the subsequent build
// fails its native lock. Do not replace the successful comparison baseline.
func (c *FinalBuild) ChangedHeaders() []string {
	if c == nil || len(c.staleHeaders) == 0 {
		return nil
	}
	var names []string
	for path, prior := range c.staleHeaders {
		if !filepath.IsAbs(path) {
			continue
		}
		if digest, err := nativeFileHash(path); err != nil || digest != prior {
			names = append(names, filepath.Base(path))
		}
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return names[:min(len(names), 16)]
}
