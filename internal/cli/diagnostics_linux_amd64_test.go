package cli

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestWorkspaceDoctorDeep(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := t.TempDir()
	writeVecI64ViewWorkspace(t, root, "module main; fn i32 main(){return 0;}")
	inspect := func(want int, status, suggestion string) {
		t.Helper()
		before := remoteTree(t, root)
		code, out, diag := runForTest([]string{"doctor", "--workspace", "--deep", "--json"}, root)
		var report workspaceHealth
		if code != want || diag != "" || json.Unmarshal([]byte(out), &report) != nil || report.Schema != "fairyc.doctor-workspace/v2" || report.Native == nil || report.Native.Status != status || report.Native.Suggestion != suggestion {
			t.Fatalf("%d %s %s", code, out, diag)
		}
		if status != "failed" && status != "not_run" && len(report.Native.Profiles) != 4 {
			t.Fatal(out)
		}
		if !reflect.DeepEqual(remoteTree(t, root), before) {
			t.Fatal("deep doctor modified workspace")
		}
	}
	inspect(ExitPackageFailure, "needs_prepare", "fairyc prepare --all")
	prepareNativeProfile(t, root)
	inspect(ExitPackageFailure, "needs_prepare", "fairyc prepare --release")
	if code, _, diag := runForTest([]string{"prepare", "--all"}, root); code != 0 {
		t.Fatal(diag)
	}
	inspect(0, "matched", "")
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/probe.c"]}`)
	writeWorkspaceFile(t, root, "native/probe.c", "#ifdef __OPTIMIZE__\n#error release_failure\n#endif\nint probe(void){return 0;}\n")
	inspect(ExitBuildFailure, "failed", "")
	writeWorkspaceFile(t, root, "fairy.lock", "{}")
	inspect(ExitPackageFailure, "not_run", "")
}

func TestExplainBuildCacheV2(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := writeWorkspaceSessionFixture(t, `module main;
unsafe extern C fn i32 probe();
fn i32 main(){return unsafe{probe()};}`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/probe.c"]}`)
	writeWorkspaceFile(t, root, "native/probe.c", "#include <stdint.h>\n#include \"local.h\"\nint32_t probe(void){return VALUE;}\n")
	writeWorkspaceFile(t, root, "native/local.h", "#include \"value.h\"\n")
	writeWorkspaceFile(t, root, "native/value.h", "#define VALUE 1\n")
	args := []string{"build", "--locked", "--explain-cache=v2"}
	for _, bad := range [][]string{append(args, "--explain-cache"), append(args, "--timings"), {"run", "--explain-cache=v2"}, {"build", "--explain-cache=v3"}} {
		if code, _, _ := runForTest(bad, root); code != ExitInvalidInvocation {
			t.Fatal(bad, code)
		}
	}
	build := func(status, category string, flags ...string) cacheExplanation {
		t.Helper()
		code, _, diag := runForTest(append(args, flags...), root)
		var r cacheExplanation
		if code != 0 || strings.Contains(diag, root) || json.Unmarshal([]byte(diag), &r) != nil || r.Schema != "fairyc.cache-explanation/v2" || r.Comparison == nil || r.Comparison.Status != status || r.Comparison.Changed == nil || category != "" && !slices.Contains(r.Comparison.Changed, category) {
			t.Fatalf("%d %s", code, diag)
		}
		return r
	}
	prepareNativeProfile(t, root)
	build("unknown", "")
	if warm := build("unchanged", ""); warm.Image != "hit" || len(warm.Calls) != 0 || len(warm.Comparison.Changed) != 0 {
		t.Fatal(warm)
	}
	writeWorkspaceFile(t, root, "native/value.h", "#define VALUE 2\n")
	if code, _, diag := runForTest(args, root); code != ExitBuildFailure || !strings.Contains(diag, `"failed_stage":"native"`) || !strings.Contains(diag, `"invalidation":{"kind":"headers","files":["value.h"]`) || strings.Contains(diag, root) {
		t.Fatal(code, diag)
	}
	prepareNativeProfile(t, root)
	checkFile := func(r cacheExplanation, kind, stage, name string) {
		t.Helper()
		for _, impact := range r.Comparison.Impacts {
			if impact.Kind == kind && impact.Stage == stage && slices.Contains(impact.Files, name) && len(impact.ReuseCandidates) > 0 {
				return
			}
		}
		t.Fatalf("missing %s %s %s: %+v", kind, stage, name, r.Comparison)
	}
	checkFile(build("changed", "headers"), "headers", "native", "value.h")
	writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", "module answer; pub fn i32 value(){return 45;}")
	prepareNativeProfile(t, root)
	checkFile(build("changed", "dependencies"), "dependencies", "frontend", "answer.fy")
	writeWorkspaceFile(t, root, "src/main.fy", "module main; unsafe extern C fn i32 probe(); fn i32 main(){return unsafe{probe()}+1;}")
	prepareNativeProfile(t, root)
	checkFile(build("changed", "source"), "source", "frontend", "main.fy")
	build("changed", "options", "--cache")
	if code, _, diag := runForTest([]string{"build", "--locked", "--explain-cache"}, root); code != 0 || strings.Contains(diag, "comparison") {
		t.Fatal(code, diag)
	}
}
