package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPrepareMSVCProfiles(t *testing.T) {
	root := t.TempDir()
	writeVecI64ViewWorkspace(t, root, "module main; fn i32 main(){return 0;}")
	writeWorkspaceFile(t, root, "fairy.windows.json", `{"schema":"fairyc.windows-build/v1","subsystem":"console","sources":["native/bridge.c"]}`)
	writeWorkspaceFile(t, root, "native/bridge.c", "#include \"native/value.h\"\nint bridge(void){return VALUE;}\n")
	writeWorkspaceFile(t, root, "native/value.h", "#define VALUE 1\n")
	run := func(args ...string) string {
		t.Helper()
		code, out, diag := runForTest(args, root)
		if code != 0 || diag != "" {
			t.Fatal(args, code, out, diag)
		}
		return out
	}
	var report preparationReport
	if err := json.Unmarshal([]byte(run("prepare", "--all", "--json")), &report); err != nil || len(report.Native) != 4 {
		t.Fatal(err, report)
	}
	for i, name := range []string{"development", "development-run", "release", "release-run"} {
		if report.Native[i].Key != "x86_64-windows-msvc/"+name {
			t.Fatal(report)
		}
	}
	lock := readSourceFixture(t, root, "fairy.lock")
	run("doctor", "--workspace", "--deep", "--json")
	for _, cmd := range []string{"build", "run"} {
		run(cmd, "--locked")
		run(cmd, "--locked", "--release")
		if cmd == "build" {
			code, _, diag := runForTest([]string{"build", "--locked", "--release", "--explain-cache=v2"}, root)
			var r cacheExplanation
			if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || r.Image != "hit" || r.Reason != "verified_image" || len(r.Calls) != 0 {
				t.Fatal(code, diag)
			}
		}
	}
	writeWorkspaceFile(t, root, "native/value.h", "#define VALUE 2\n")
	if code, out, diag := runForTest([]string{"build", "--locked", "--release"}, root); code != ExitBuildFailure || out != "" || !strings.Contains(diag, "native inputs differ") {
		t.Fatal(code, out, diag)
	}
	if !bytes.Equal(lock, readSourceFixture(t, root, "fairy.lock")) {
		t.Fatal("changed lock")
	}
}
