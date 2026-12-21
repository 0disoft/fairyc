package sdkstdlib

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/target"
)

func TestWasmNumSourceAndCacheIdentity(t *testing.T) {
	base := packagegraph.InstanceID{1}
	for _, version := range []string{Version, NameFirstVersion} {
		native, err := CompilationInstance(base, version, target.X8664LinuxGNU)
		if err != nil || native != base {
			t.Fatal(version, native, err)
		}
		wasm, err := CompilationInstance(base, version, target.Wasm32Emscripten)
		if err != nil || wasm == base {
			t.Fatal(version, wasm, err)
		}
		changed, err := CompilationInstance(packagegraph.InstanceID{2}, version, target.Wasm32Emscripten)
		if err != nil || changed == wasm {
			t.Fatal(version, changed, err)
		}
		m, err := WasmNum(version)
		if err != nil || m.TargetID != string(target.Wasm32Emscripten) || m.V2 != (version == NameFirstVersion) {
			t.Fatal(version, err)
		}
		original, err := ReadSource(version, "std/num.fy")
		if err != nil {
			t.Fatal(err)
		}
		selected, err := num32(version)
		if err != nil {
			t.Fatal(err)
		}
		// Only the two width-dependent conversion bodies and their docs may differ.
		bundle, err := LoadVersion(version, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range bundle.Sources {
			if file.Path != "std/num.fy" {
				continue
			}
			if len(m.Functions) != len(file.Module.Functions) {
				t.Fatal(version, "function count")
			}
			for i, fn := range file.Module.Functions {
				alt := m.Functions[i]
				end, altEnd := fn.Span.EndByte, alt.Span.EndByte
				if fn.Name == "i64_from_usize" || fn.Name == "usize_from_i64" {
					end, altEnd = fn.Body.Span.StartByte, alt.Body.Span.StartByte
				}
				if !bytes.Equal(original[fn.Span.StartByte:end], selected[alt.Span.StartByte:altEnd]) {
					t.Fatal(version, fn.Name, "unexpected ILP32 divergence")
				}
			}
		}
	}
}
