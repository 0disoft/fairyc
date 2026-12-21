package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV321BrowserSDKSelection(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, `use std.num as num
export echo(x: i32) -> i32 { return x }
main() -> i32 {
    x := num.i64_from_usize(0xffffffff) catch err { return 2 }
    if x == 4294967295 { return 0 }
    return 1
}
`)
	run := func(args string) string {
		t.Helper()
		code, out, msg := runForTest(strings.Fields(args), root)
		if code != ExitSuccess || msg != "" {
			t.Fatal(args, code, msg)
		}
		return out
	}
	run("lock")
	lock := func() string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, "fairy.lock"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	before := lock()
	run("check --locked")
	run("check --target wasm32-unknown-emscripten")
	if !strings.Contains(run(browserPlanCommand+"--locked --export main::echo=fairy_echo"), "fairy_echo") {
		t.Fatal("missing export")
	}
	run("check --locked")
	if lock() != before {
		t.Fatal("target selection changed lock")
	}
	putBoundary(t, root, "use std.vec as vec\nmain() -> i32 { return 0 }\n")
	if code, out, msg := runForTest(strings.Fields("check --target wasm32-unknown-emscripten"), root); code != ExitPackageFailure || out != "" || !strings.Contains(msg, "unsupported wasm32 SDK import std::vec") {
		t.Fatal(code, out, msg)
	}
}
