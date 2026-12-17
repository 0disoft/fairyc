package main

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestReferenceData(t *testing.T) {
	t.Chdir("../..")
	for _, tool := range []string{"scalar", "document"} {
		exe := filepath.Join(t.TempDir(), "oracle")
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		invoke(120, false, "go", "build", "-o", exe, "./tools/candidate/fairyc-candidate-toml-"+tool+"-reference")
		for kind := range specs {
			if (kind == "scalars") != (tool == "scalar") {
				continue
			}
			t.Run(kind, func(t *testing.T) {
				r := run{out: t.TempDir(), kind: kind, reference: exe}
				o, _ := r.referenceData()
				t.Log(o["cases"])
			})
		}
	}
}
