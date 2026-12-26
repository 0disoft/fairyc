package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestHostLibraryLockedBuild(t *testing.T) {
	root := boundaryProject(t, "v4")
	putBoundary(t, root, "extern C offset(x: i32) -> i32\nexport answer(x: i32) -> i32 { return unsafe { offset(x) } }\n")
	if err := os.Mkdir(filepath.Join(root, "host"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	const config = `{"schema":"fairyc.host-library/v1","profile":"cabi","sources":["host.c"],"headers":["config.h"],"imports":["offset"],"exports":["main::answer=fairy_answer"]}`
	const source = "#include \"config.h\"\nint offset(int x){return x+DELTA;}\n"
	write("fairy.host.json", config)
	write("host/host.c", source)
	write("host/config.h", "#define DELTA 2\n")
	const prepare = "prepare --host-library --all"
	const build = "build-lib --host-library --locked --output build/libdemo.so"
	run := func(cmd string, want int) string {
		t.Helper()
		code, out, msg := runForTest(strings.Fields(cmd), root)
		if code != want {
			t.Fatalf("%s: %d %s %s", cmd, code, msg, out)
		}
		return out
	}
	before := remoteTree(t, root)
	var report preparationReport
	out := run(prepare+" --dry-run --json", 0)
	if json.Unmarshal([]byte(out), &report) != nil || report.Status != "would_update" || len(report.Native) != 2 || !reflect.DeepEqual(before, remoteTree(t, root)) {
		t.Fatal(out)
	}
	run(prepare, 0)
	lock := read("fairy.lock")
	run(build, 0)
	run(build+" --release", 0)
	library := read("build/libdemo.so")
	write("consumer.c", "extern int fairy_answer(int); int main(void){return fairy_answer(40)!=42;}")
	for _, args := range [][]string{{"gcc", "consumer.c", "build/libdemo.so", "-o", "consumer"}, {"./consumer"}} {
		cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
		cmd.Dir = root
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	write("host/config.h", "#define DELTA 3\n")
	run(build+" --release", ExitBuildFailure)
	if out := run(prepare+" --dry-run --json", 0); strings.Count(out, "inputs_or_toolchain_changed") != 2 {
		t.Fatal(out)
	}
	write("host/config.h", "#define DELTA 2\n")
	write("host/host.c", source+"// changed\n")
	run(build, ExitBuildFailure)
	write("host/host.c", "int unrelated(void){return 1;}\n")
	run(prepare, ExitBuildFailure)
	write("host/host.c", source)
	for _, bad := range []string{strings.Replace(config, "offset", "undeclared", 1), strings.Replace(config, "host.c", "../host.c", 1), strings.Replace(config, "host.c", "-plugin.c", 1)} {
		write("fairy.host.json", bad)
		run(prepare, ExitBuildFailure)
	}
	if !bytes.Equal(lock, read("fairy.lock")) || !bytes.Equal(library, read("build/libdemo.so")) {
		t.Fatal("failed command replaced lock or shared library")
	}
}

func TestHostLibraryExplain(t *testing.T) {
	root := boundaryProject(t, "v4")
	putBoundary(t, root, "extern C offset(x: i32) -> i32\nexport answer(x: i32) -> i32 { return unsafe { offset(x) } }\n")
	if err := os.Mkdir(filepath.Join(root, "host"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("fairy.host.json", `{"schema":"fairyc.host-library/v1","profile":"cabi","sources":["host.c"],"headers":["config.h"],"imports":["offset"],"exports":["main::answer=fairy_answer"]}`)
	write("host/config.h", "#define VALUE 2\n")
	const src = "#include \"config.h\"\nint offset(int x){return x+VALUE;}\n"
	write("host/host.c", src)
	run := func(args string, want int) string {
		t.Helper()
		code, out, msg := runForTest(strings.Fields(args), root)
		if code != want {
			t.Fatalf("%s: %d %s %s", args, code, msg, out)
		}
		return out
	}
	const base = "build-lib --host-library --locked --output build/test.so"
	const explain = base + " --explain-build --json"
	const compare = explain + " --compare-build build/previous.json"
	for _, flags := range []string{" --explain-build", " --json", " --compare-build build/previous.json", " --explain-build --json --compare-build ../outside.json"} {
		run(base+flags, ExitInvalidInvocation)
	}
	run("prepare --host-library --all", 0)
	run(compare, ExitBuildFailure)
	if out := run(base, 0); out != "build/test.so\n" {
		t.Fatal(out)
	}
	report := func(raw string) hostBuildReport {
		t.Helper()
		var r hostBuildReport
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatal(err, raw)
		}
		if r.Schema != hostReportSchema || r.Preprocess.Calls != 2 || r.Compile.Calls != 2 || r.Link.Calls != 1 || r.Compile.ElapsedNS <= 0 || strings.Contains(raw, root) || strings.Contains(raw, "fairyc-host-") {
			t.Fatal(raw)
		}
		return r
	}
	raw := run(explain, 0)
	first := report(raw)
	if first.Status != "published" || first.Comparison != "unavailable" || len(first.Changes) != 0 {
		t.Fatal(raw)
	}
	write("build/previous.json", raw)
	if r := report(run(compare, 0)); r.Comparison != "unchanged" || r.Lock != first.Lock || r.Image != first.Image {
		t.Fatal(r)
	}
	if r := report(run(compare+" --release", 0)); !slices.Contains(r.Changes, "configuration") {
		t.Fatal(r)
	}
	write("build/previous.json", run(explain+" --release", 0))
	before := remoteTree(t, root)
	mismatch := func(reason string) {
		t.Helper()
		r := report(run(compare+" --release", ExitBuildFailure))
		if r.Status != "lock_mismatch" || r.Comparison != "changed" || !slices.Contains(r.Changes, reason) {
			t.Fatal(r)
		}
	}
	write("host/config.h", "#define VALUE 3\n")
	mismatch("header:config.h")
	write("host/config.h", "#define VALUE 2\n")
	write("host/host.c", src+"// edited\n")
	mismatch("source:host.c")
	write("host/host.c", src)
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	if err := os.WriteFile(filepath.Join(tools, "gcc"), []byte("#!/bin/sh\nexec \"$TEST_REAL_GCC\" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_REAL_GCC", gcc)
	t.Setenv("PATH", tools+":"+os.Getenv("PATH"))
	mismatch("compiler")
	if !reflect.DeepEqual(before, remoteTree(t, root)) {
		t.Fatal("rejected build changed workspace")
	}
	write("build/previous.json", "{}")
	run(compare, ExitBuildFailure)
}
