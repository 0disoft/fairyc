package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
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
	if len(first.Configuration) != 64 || !slices.Equal(first.Plan.Imports, []string{"offset"}) || !slices.Equal(first.Plan.Exports, []string{"fairy_answer"}) {
		t.Fatal(raw)
	}
	for _, v := range []string{first.Configuration, first.Lock, first.Compiler, first.Image, first.Preprocessed["engine.c"]} {
		write("build/previous.json", strings.Replace(raw, v, strings.Repeat("x", 64), 1))
		run(compare, ExitBuildFailure)
	}
	if code, _, msg := runForTest(strings.Fields(base+" --strict-abi --release"), root); code != ExitBuildFailure || !strings.Contains(msg, "prepare --host-library --strict-abi --release") {
		t.Fatal(code, msg)
	}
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

func TestHostLibraryCache(t *testing.T) {
	root := boundaryProject(t, "v4")
	putBoundary(t, root, "extern C offset(x: i32) -> i32\nexport answer(x: i32) -> i32 { return unsafe { offset(x) } }\n")
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.Mkdir(filepath.Join(root, "host"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("fairy.host.json", `{"schema":"fairyc.host-library/v1","profile":"cabi","sources":["host.c","other.c"],"headers":["config.h","inner.h"],"imports":["offset"],"exports":["main::answer=fairy_answer"]}`)
	write("host/inner.h", "#define VALUE 2\n")
	write("host/config.h", "#include \"inner.h\"\n")
	write("host/host.c", "#include \"config.h\"\nint offset(int x){return x+VALUE;}\n")
	write("host/other.c", "int other(void){return 0;}\n")
	run := func(args string, want int) string {
		t.Helper()
		code, out, msg := runForTest(strings.Fields(args), root)
		if code != want {
			t.Fatalf("%s: %d %s %s", args, code, msg, out)
		}
		return out
	}
	const prepare = "prepare --host-library --cache"
	const base = "build-lib --host-library --locked --output build/test.so --explain-build --json"
	run("prepare --cache", ExitInvalidInvocation)
	run(prepare+" --dry-run --json", 0)
	if entries, err := os.ReadDir(cache); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	run(prepare+" --all", 0)
	build := func(extra string, code int) hostBuildReport {
		t.Helper()
		var r hostBuildReport
		if err := json.Unmarshal([]byte(run(base+extra, code)), &r); err != nil {
			t.Fatal(err)
		}
		if r.Preprocess.Calls != 3 {
			t.Fatal(r)
		}
		return r
	}
	full := build("", 0)
	if full.Cache != nil || full.Compile.Calls != 3 || full.Link.Calls != 1 {
		t.Fatal(full)
	}
	hit := build(" --cache", 0)
	if hit.Lock != full.Lock || hit.Image != full.Image || hit.Cache == nil {
		t.Fatal(hit)
	}
	// Only the expected lock changes. The cached inputs and image still match.
	lock, err := os.ReadFile(filepath.Join(root, "fairy.lock"))
	if err != nil || len(full.Lock) != 64 || bytes.Count(lock, []byte(full.Lock)) != 1 {
		t.Fatal("missing unique development lock", err)
	}
	wrong := strings.Repeat("0", 64)
	write("fairy.lock", strings.Replace(string(lock), full.Lock, wrong, 1))
	write("build/test.so", "previously published output")
	prior := remoteTree(t, root)
	rejected := build(" --cache", ExitBuildFailure)
	if rejected.Status != "lock_mismatch" || rejected.Cache == nil || rejected.Cache.Image == "hit" || rejected.Link.Calls == 0 || rejected.Lock != full.Lock || rejected.Image != full.Image {
		t.Fatal(rejected)
	}
	if !reflect.DeepEqual(prior, remoteTree(t, root)) {
		t.Fatal("lock rejection changed the workspace")
	}
	write("fairy.lock", string(lock))
	recovered := build(" --cache", 0)
	image, err := os.ReadFile(filepath.Join(root, "build/test.so"))
	if err != nil || recovered.Status != "published" || recovered.Lock != full.Lock || recovered.Image != full.Image || fmt.Sprintf("%x", sha256.Sum256(image)) != full.Image {
		t.Fatal("failed to restore the locked image", recovered, err)
	}
	if hit.Cache.Status == "unsupported_toolchain" || hit.Cache.Status == "unknown_specs" || hit.Cache.Status == "unknown_tools" || hit.Cache.Status == "unknown_search" {
		if hit.Compile.Calls != 3 || hit.Link.Calls != 1 {
			t.Fatal(hit)
		}
		return
	}
	if hit.Compile.Calls != 0 || len(hit.Cache.Objects) != 3 {
		t.Fatal(hit)
	}
	if hit.Cache.Image == "hit" && hit.Link.Calls != 0 {
		t.Fatal(hit)
	}
	if hit.Cache.Image != "hit" && (hit.Cache.Image != "bypass" || hit.Link.Calls == 0) {
		t.Fatal(hit)
	}
	release := build(" --cache --release", 0)
	if release.Lock == hit.Lock || release.Compile.Calls != 0 {
		t.Fatal(release)
	}
	before := remoteTree(t, root)
	write("host/inner.h", "#define VALUE 3\n")
	partial := build(" --cache --release", ExitBuildFailure)
	if partial.Compile.Calls != 1 || partial.Link.Calls == 0 || !slices.Equal(partial.Cache.Objects, []string{"engine.c", "other.c"}) {
		t.Fatal(partial)
	}
	write("host/inner.h", "#define VALUE 2\n")
	if !reflect.DeepEqual(remoteTree(t, root), before) {
		t.Fatal("rejected cache build changed output")
	}
	if err := filepath.WalkDir(cache, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		return os.WriteFile(path, []byte("corrupt"), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	repair := build(" --cache", 0)
	if repair.Compile.Calls != 3 || repair.Link.Calls == 0 || repair.Image != full.Image {
		t.Fatal(repair)
	}
	t.Setenv("CPATH", t.TempDir())
	bypass := build(" --cache", 0)
	if bypass.Cache.Status != "unsupported_toolchain" || bypass.Compile.Calls != 3 || bypass.Link.Calls != 1 {
		t.Fatal(bypass)
	}
}

func TestHostLibraryStrictABI(t *testing.T) {
	root := boundaryProject(t, "v4")
	putBoundary(t, root, "extern C offset(x: i32) -> i32\nexport answer(x: i32) -> i32 { return unsafe { offset(x) } }\n")
	if err := os.Mkdir(filepath.Join(root, "host"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("fairy.host.json", `{"schema":"fairyc.host-library/v1","profile":"cabi","sources":["host.c"],"headers":[],"imports":["offset"],"exports":["main::answer=fairy_answer"]}`)
	run := func(args string, expected int) string {
		t.Helper()
		code, out, msg := runForTest(strings.Fields(args), root)
		if code != expected {
			t.Fatal(args, code, out, msg)
		}
		return msg
	}
	const prepare = "prepare --host-library --strict-abi"
	const build = "build-lib --host-library --locked --output build/test.so"
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	write("host/host.c", "int offset(int x){return x;}")
	run(prepare+" --all --cache", 0)
	run(build+" --strict-abi --cache", 0)
	run(build+" --strict-abi --release", 0)
	run(build, ExitBuildFailure)
	for _, decl := range []string{"int offset(int64_t x)", "int offset(unsigned x)", "int offset(int x,int y)", "int64_t offset(int x)", "unsigned offset(int x)"} {
		write("host/host.c", decl+"{return x;}")
		before := remoteTree(t, root)
		msg := run(prepare+" --cache", ExitBuildFailure)
		if !strings.Contains(msg, "fairyc_imports.h") || !strings.Contains(msg, "unit1.o") || !reflect.DeepEqual(before, remoteTree(t, root)) {
			t.Fatal(decl, msg)
		}
	}
	write("host/host.c", "int other(void){return 1;}")
	if msg := run(prepare, ExitBuildFailure); !strings.Contains(msg, "unverified host definition") {
		t.Fatal(msg)
	}
	// A weak definition can satisfy the linker, but not the strict ABI contract.
	write("host/host.c", "__attribute__((weak)) int offset(int x){return x+1;}\n")
	run("prepare --host-library --all --cache", 0)
	run(build+" --cache", 0)
	beforeWeakRejection := remoteTree(t, root)
	for _, args := range []string{prepare + " --all --cache", build + " --strict-abi --cache"} {
		msg := run(args, ExitBuildFailure)
		if !strings.Contains(msg, `unverified host definition "offset"`) || !strings.Contains(msg, "strong C function") {
			t.Fatalf("%s: unexpected rejection: %s", args, msg)
		}
		if !reflect.DeepEqual(beforeWeakRejection, remoteTree(t, root)) {
			t.Fatalf("%s changed the lock or published output", args)
		}
	}
	run("prepare --strict-abi", ExitInvalidInvocation)
}
