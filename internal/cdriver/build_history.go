package cdriver

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/buildidentity"
)

// NativeEvidence is diagnostic only. Neither field authorizes image reuse.
type NativeEvidence struct {
	Headers, Tools [32]byte
}

// CompareBuildInputs compares successful v2 observations, not necessarily the
// build which supplied a cache entry. Only fixed category names and digests
// enter the disposable store. A failed observation never fails a build.
func (c *FinalBuild) CompareBuildInputs(root string, tc Toolchain, current map[string][32]byte) ([]string, bool) {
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
	limits.MaxRecordBytes = 16 << 10
	limits.MaxBytes = 2 << 20
	store, err := openNativeObjectStore("build-explanation-v2", limits)
	if err != nil {
		return nil, false
	}
	defer store.Close()
	key := sha256.Sum256([]byte(root))
	var previous map[string][32]byte
	record, result := lookupNativeObject(store, key, func(data []byte) error { return json.Unmarshal(data, &previous) })
	known := result == "hit" && len(previous) == len(current)
	changed := []string{}
	for category, digest := range current {
		prior, found := previous[category]
		if !found || prior == [32]byte{} {
			known = false
		}
		if prior != digest {
			changed = append(changed, category)
		}
	}
	if !known || len(changed) != 0 {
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
