package cli

import (
	"os"
	"strings"
	"testing"
)

func TestV315RuntimeProfile(t *testing.T) {
	root := boundaryProject(t, "v3")
	t.Setenv("PATH", t.TempDir())
	src, err := os.ReadFile("../../examples/brownie_runtime/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	putBoundary(t, root, string(src))
	flags := "experimental build-lib --target wasm32-unknown-emscripten --cc emcc --abi5-runtime --output build/runtime.zip"
	all := flags
	for _, name := range strings.Fields("roundtrip width word add sub mul div rem extend") {
		all += " --export main::" + name + "=fairy_" + name
	}
	if code, out, msg := runForTest(strings.Fields(all), root); code != ExitBuildFailure || out != "" || !strings.Contains(msg, "require emcc") {
		t.Fatal(code, out, msg)
	}
	for _, other := range []string{"--abi5-cells", "--frame-buffer", "--f32-bits", "--abi-records"} {
		if code, _, msg := runForTest(strings.Fields(all+" "+other), root); code != ExitInvalidInvocation {
			t.Fatal(other, code, msg)
		}
	}
	for _, name := range []string{"bc5_extend", "bc5_div", "bc5_width", "bc5_bounded_word", "bc5_stopped", "bc5_expired", "host_read"} {
		putBoundary(t, root, "extern C "+name+"(x: i64) -> i64\nexport call_host(x: i64) -> i64 { return unsafe { "+name+"(x) } }\n")
		if code, out, msg := runForTest(strings.Fields(flags+" --export main::call_host=fairy_host"), root); code != ExitBuildFailure || out != "" || !strings.Contains(msg, "extern "+name) {
			t.Fatal(name, code, out, msg)
		}
	}
}
