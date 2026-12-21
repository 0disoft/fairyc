package workspacecompiler

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestBrowserSDKConversions(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   target.ID
		body string
	}{
		{"wasm-max", target.Wasm32Emscripten, `x := num.i64_from_usize(0xffffffff) catch err { return 2 }
 if x == 4294967295 { return 1 }
 return 0`},
		{"wasm-reverse", target.Wasm32Emscripten, `x := num.usize_from_i64(4294967295) catch err { return 2 }
 if x == 0xffffffff { return 1 }
 return 0`},
		{"native-max", target.X8664LinuxGNU, `x := num.i64_from_usize(9223372036854775807) catch err { return 2 }
 if x == 9223372036854775807 { return 1 }
 return 0`},
		{"native-over", target.X8664LinuxGNU, `x := num.i64_from_usize(9223372036854775808) catch err { return 1 }
 return 0`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := integerWorkspace(t, "use std.num as num\nmain() -> i32 {\n"+tc.body+"\n}\n")
			r, err := CheckForTarget(w, tc.id)
			if err != nil || !r.Verified {
				t.Fatal(err, r.Semantic.Diagnostics, r.Semantic.Unsupported)
			}
			assertWorkspaceResult(t, w, r, 1)
		})
	}
}

func TestBrowserSDKCacheIsolation(t *testing.T) {
	w := integerWorkspace(t, `use std.num as num
main() -> i32 {
    x := num.usize_from_i64(4294967296) catch err { return 1 }
    if x > 0 { return 0 }
    return 2
}
`)
	cfg := persistentTestConfiguration(t.TempDir(), "sdk-width-test")
	for i, id := range []target.ID{target.X8664LinuxGNU, target.Wasm32Emscripten, target.Wasm32Emscripten, target.X8664LinuxGNU} {
		cfg.Target = id
		s, err := NewSourceSession(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.Check(w)
		if closeErr := s.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil || !r.Compiler.Verified || r.Compiler.MIR.USize() != target.USize(id) || (i < 2 && (r.Cache.Hits != 0 || r.Cache.Stored == 0)) || (i >= 2 && r.Cache.Hits == 0) {
			t.Fatal(i, err, r.Cache, r.Compiler.Semantic.Diagnostics, r.Compiler.Semantic.Unsupported)
		}
		var want int32
		if id == target.Wasm32Emscripten {
			want = 1
		}
		assertWorkspaceResult(t, w, r.Compiler, want)
	}
}

func TestBrowserSDKRejectsNativeImport(t *testing.T) {
	w := integerWorkspace(t, "use std.bytes as bytes\nmain() -> i32 { return 0 }\n")
	if _, err := CheckForTarget(w, target.Wasm32Emscripten); err == nil || !strings.Contains(err.Error(), "unsupported wasm32 SDK import std::bytes") {
		t.Fatal(err)
	}
}
