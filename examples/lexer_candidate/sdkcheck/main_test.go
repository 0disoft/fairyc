package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSDKInputs(t *testing.T) {
	paths, e := filepath.Glob("cases/*.json")
	check(e)
	count := 0
	for _, path := range paths {
		var c config
		check(json.Unmarshal(read(path), &c))
		count += len(c.Cases)
		for _, name := range append([]string{c.SDK}, c.Dependencies...) {
			if _, e := os.Stat(filepath.Join("../../..", name)); e != nil {
				t.Errorf("%s: %v", path, e)
			}
		}
		for _, name := range c.Runtime {
			if _, e := os.Stat(filepath.Join("../../../internal/cstdlib", name)); e != nil {
				t.Error(e)
			}
		}
		for _, tc := range c.Cases {
			if !filepath.IsLocal(tc.Name) || tc.Body == "" || strings.Contains(tc.Body, "/home/") {
				t.Error(path, tc.Name)
			}
		}
	}
	if count != 221 || len(paths) != 20 {
		t.Fatal(count, len(paths))
	}
}

func TestScannerEvidence(t *testing.T) {
	b := `{"passed":true,"framedCases":1,"profiles":[{"passed":true,"batches":1,"malformedFrames":23},{"passed":true,"batches":2,"malformedFrames":23}]}`
	validateCorpus([]byte(b))
	defer func() {
		if recover() == nil {
			t.Fatal("partial corpus accepted")
		}
	}()
	validateCorpus([]byte(strings.Replace(b, "23", "22", 1)))
}
