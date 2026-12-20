package cli

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestV37SourceCheck(t *testing.T) {
	root := boundaryProject(t, "v3")
	for _, tc := range []struct{ src, want string }{
		{"const N: usize = 0xffffffff", ""},
		{"const N: usize = 0x100000000", "E4303"},
		{"const N: usize = 0xffffffff + 1", "E4303"},
		{"const N: usize = 1 << 31", ""},
		{"const N: usize = 1 << 32", "E4303"},
		{"const N: usize = 1 >> 32", "E4303"},
		{"const N: usize = 1073741823 * 4", ""},
		{"const N: usize = 1073741824 * 4", "E4303"},
		{"const X: u32 = 0xffffffff\nconst N: usize = X as usize", ""},
		{"value() -> usize { return 0x100000000 }", "E1013"},
		{"value() -> usize { return 0xffffffff }", ""},
	} {
		putBoundary(t, root, tc.src+"\nmain() -> i32 { return 0 }\n")
		code, out, msg := runForTest([]string{"check", "--target", string(target.Wasm32Emscripten)}, root)
		if tc.want == "" {
			if code != 0 || msg != "" || !strings.Contains(out, "verified MIR") {
				t.Error(tc.src, code, out, msg)
			}
		} else if code != ExitSourceDiagnostics || out != "" || !strings.Contains(msg, tc.want) {
			t.Error(tc.src, code, out, msg)
		}
	}
}

func TestV37RejectLegacyBrowserSource(t *testing.T) {
	root := boundaryProject(t, "v2")
	code, out, msg := runForTest([]string{"check", "--target", string(target.Wasm32Emscripten)}, root)
	if code != ExitPackageFailure || out != "" || !strings.Contains(msg, "language 23") {
		t.Fatal(code, out, msg)
	}
}
