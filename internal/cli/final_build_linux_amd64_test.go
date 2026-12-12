package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFinalBuildReuse(t *testing.T) {
	root := t.TempDir()
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	writeNativeWorkspace(t, root, true)
	build := func(want string, flags ...string) string {
		t.Helper()
		code, out, diag := runForTest(append([]string{"build", "--timings"}, flags...), root)
		var r nativeBuildTimingsReport
		if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || r.Build == nil {
			t.Fatalf("%d %s %s", code, out, diag)
		}
		if r.Build.Artifact == "toolchain_bypass" && want == "no_record" {
			t.Skip("requires supported GNU toolchain")
		}
		if r.Build.Artifact != want {
			t.Fatalf("want %s: %s", want, diag)
		}
		if want == "hit" {
			if len(r.Steps) != 0 || r.Build.Frontend != 0 || r.Build.Emission != 0 {
				t.Fatal(diag)
			}
		} else if len(r.Steps) == 0 {
			t.Fatal(diag)
		}
		return out
	}
	build("no_record")
	image := filepath.Join(root, "build/app")
	first, err := os.Stat(image)
	if err != nil {
		t.Fatal(err)
	}
	build("hit")
	next, err := os.Stat(image)
	if err != nil || !os.SameFile(first, next) {
		t.Fatal("republished unchanged executable")
	}
	prepareNativeProfile(t, root)
	receipt := build("no_record", "--locked", "--json")
	if got := build("hit", "--locked", "--json"); got != receipt {
		t.Fatalf("receipt mismatch: %s vs %s", got, receipt)
	}
	if err := os.WriteFile(image, []byte("tampered"), 0700); err != nil {
		t.Fatal(err)
	}
	build("output_changed", "--locked")
	build("hit", "--locked")
	if err := os.Chmod(image, 0600); err != nil {
		t.Fatal(err)
	}
	build("output_changed", "--locked")
	if err := os.Remove(image); err != nil {
		t.Fatal(err)
	}
	build("output_changed", "--locked")
	writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", "module answer;\n\npub fn i32 value() { return 43; }\n")
	if code, _, _ := runForTest([]string{"build", "--locked"}, root); code == 0 {
		t.Fatal("accepted stale lock")
	}
	build("no_record")
	build("hit")
	cmd := exec.Command(image)
	_ = cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 43 {
		t.Fatalf("stale result: %v", cmd.ProcessState)
	}
	build("ineligible", "--debug")
	build("output_changed")
	build("hit")
	records, err := filepath.Glob(filepath.Join(cache, "fairyc/native-final-v1/v1/*/*.json"))
	if err != nil || len(records) == 0 {
		t.Fatalf("cache records: %v %v", records, err)
	}
	for _, path := range records {
		if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	build("no_record")
	build("hit")
	manifest := readSourceFixture(t, root, "fairy.toml")
	writeWorkspaceFile(t, root, "fairy.toml", string(manifest)+"\n")
	build("no_record")
	build("hit")
	if err := os.Remove(filepath.Join(root, "fairy.lock")); err != nil {
		t.Fatal(err)
	}
	build("hit") // Unlocked builds no longer write fairy.lock.
	if _, err := os.Stat(filepath.Join(root, "fairy.lock")); !os.IsNotExist(err) {
		t.Fatal("unexpected lock write")
	}
	build("hit")
	t.Setenv("CPATH", root)
	build("toolchain_bypass")
}

func TestFinalBuildProjectHeader(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := writeWorkspaceSessionFixture(t, `module main;
unsafe extern C fn i32 probe();
fn i32 main(){return unsafe{probe()};}`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/probe.c"]}`)
	writeWorkspaceFile(t, root, "native/probe.c", "#include <stdint.h>\n#include \"local.h\"\nint32_t probe(void){return VALUE;}\n")
	writeWorkspaceFile(t, root, "native/local.h", "#include \"value.h\"\n")
	for _, want := range []int{41, 42} {
		writeWorkspaceFile(t, root, "native/value.h", fmt.Sprintf("#define VALUE %d\n", want))
		code, _, diag := runForTest([]string{"build", "--timings"}, root)
		var r nativeBuildTimingsReport
		if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || r.Build == nil || r.Build.Artifact != "ineligible" {
			t.Fatal(diag)
		}
		cmd := exec.Command(filepath.Join(root, "build/app"))
		_ = cmd.Run()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
			t.Fatalf("stale header: %v", cmd.ProcessState)
		}
	}
	if err := os.RemoveAll(filepath.Join(root, "build")); err != nil {
		t.Fatal(err)
	}
	prepareNativeProfile(t, root)
	var first string
	for i := 0; i < 2; i++ {
		code, out, diag := runForTest([]string{"build", "--locked", "--json", "--timings"}, root)
		var r nativeBuildTimingsReport
		if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || r.Build == nil {
			t.Fatal(diag)
		}
		if r.Build.Artifact == "toolchain_bypass" {
			t.Skip("unsupported GCC")
		}
		if i == 1 && (r.Build.Artifact != "hit" || len(r.Steps) != 0 || first != out) {
			t.Fatalf("%s %s %s", diag, first, out)
		}
		first = out
	}
	if code, _, _ := runForTest([]string{"build", "--locked", "--release"}, root); code == 0 {
		t.Fatal("accepted missing release profile")
	}
	// Both profiles publish to build/app. Make a profile mix-up observable
	// even when the cache metadata claims the right profile.
	writeWorkspaceFile(t, root, "native/probe.c", `#include <stdint.h>
#include "local.h"
int32_t probe(void) {
#ifdef __OPTIMIZE__
    return VALUE + 10;
#else
    return VALUE;
#endif
}
`)
	if code, _, diag := runForTest([]string{"prepare", "--all"}, root); code != 0 {
		t.Fatal(diag)
	}
	checkProfile := func(want string, flags ...string) {
		t.Helper()
		code, _, diag := runForTest(append([]string{"build", "--timings"}, flags...), root)
		var r nativeBuildTimingsReport
		if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || r.Build == nil || r.Build.Artifact != want || (len(r.Steps) == 0) != (want == "hit") {
			t.Fatalf("expected %s for %v: %s", want, flags, diag)
		}
	}
	checkProfile("ineligible", "--release")
	checkProfile("no_record", "--locked")
	checkProfile("no_record", "--locked", "--release")
	checkProfile("hit", "--locked", "--release")
	if err := os.WriteFile(filepath.Join(root, "build/app"), []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	checkProfile("output_changed", "--locked", "--release")
	checkProfile("hit", "--locked", "--release")
	verifyHit := func(profile string, want int, flags ...string) []byte {
		t.Helper()
		code, out, diag := runForTest(append([]string{"build", "--locked", "--json", "--explain-cache"}, flags...), root)
		var cache cacheExplanation
		if code != ExitSuccess || json.Unmarshal([]byte(diag), &cache) != nil || cache.Image != "hit" || cache.Reason != "verified_image" || len(cache.Calls) != 0 {
			t.Fatalf("%s expected verified image without native calls: %d %s", profile, code, diag)
		}
		image := readSourceFixture(t, root, "build/app")
		var receipt workspaceBuildReceipt
		if json.Unmarshal([]byte(out), &receipt) != nil || receipt.Profile != profile || receipt.Artifact.Path != "build/app" || receipt.Artifact.SHA256 != fmt.Sprintf("%x", sha256.Sum256(image)) {
			t.Fatalf("receipt differs from published %s image: %s", profile, out)
		}
		cmd := exec.CommandContext(t.Context(), filepath.Join(root, "build/app"))
		if output, err := cmd.CombinedOutput(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want || len(output) != 0 {
			t.Fatalf("%s want exit %d: %v %s", profile, want, err, output)
		}
		return image
	}
	verifyHit("release", 52, "--release")
	checkProfile("output_changed", "--locked")
	verifyHit("development", 42)
	checkProfile("output_changed", "--locked", "--release")
	release := verifyHit("release", 52, "--release")
	writeWorkspaceFile(t, root, "native/value.h", "#define VALUE 43\n")
	if code, out, diag := runForTest([]string{"build", "--locked", "--release", "--json"}, root); code != ExitBuildFailure || out != "" || diag == "" {
		t.Fatalf("stale release lock: %d %s %s", code, out, diag)
	}
	if !bytes.Equal(release, readSourceFixture(t, root, "build/app")) {
		t.Fatal("rejected header update replaced the released executable")
	}
	if code, _, diag := runForTest([]string{"prepare", "--all"}, root); code != ExitSuccess {
		t.Fatal(diag)
	}
	checkProfile("no_record", "--locked", "--release")
	verifyHit("release", 53, "--release")
	source := string(readSourceFixture(t, root, "native/probe.c"))
	writeWorkspaceFile(t, root, "native/probe.c", source+"\n")
	if code, _, _ := runForTest([]string{"build", "--locked"}, root); code == 0 {
		t.Fatal("accepted changed C input")
	}
	writeWorkspaceFile(t, root, "native/probe.c", source)
	writeWorkspaceFile(t, root, "native/value.h", "#define VALUE 44\n")
	if code, _, _ := runForTest([]string{"build", "--locked"}, root); code == 0 {
		t.Fatal("accepted changed header")
	}
	if code, _, _ := runForTest([]string{"build", "--locked", "--release"}, root); code == 0 {
		t.Fatal("reused release after nested header changed")
	}
}

func TestSmallBuildCachePolicy(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "fairy.toml", workspaceSessionMemberManifest)
	writeWorkspaceFile(t, root, "src/main.fy", "module main; fn i32 main(){return 0;}")
	writeWorkspaceFile(t, root, "src/other.fy", "module other; pub fn i32 value(){return 1;}")
	w, _, err := loadWorkspaceWithLock(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if !preferDirectCheck(w) {
		t.Fatal("unexpected persistent cache setup for a tiny root")
	}
	if err := os.MkdirAll(filepath.Join(root, checkCachePath), 0700); err != nil {
		t.Fatal(err)
	}
	if preferDirectCheck(w) {
		t.Fatal("existing check cache ignored")
	}
	multi := t.TempDir()
	writeNativeWorkspace(t, multi, true)
	w, _, err = loadWorkspaceWithLock(multi, false)
	if err != nil || preferDirectCheck(w) {
		t.Fatalf("multi-package workspace should keep MIR reuse: %v", err)
	}
}

func TestLockedPartitionReuse(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := writeWorkspaceSessionFixture(t, `module main;
unsafe extern C fn i32 probe();
fn i32 main(){return unsafe{probe()};}`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["a.c","b.c"]}`)
	writeWorkspaceFile(t, root, "a.c", "#include \"nested.h\"\nint probe(void){return VALUE;}\n")
	writeWorkspaceFile(t, root, "nested.h", "#include \"value.h\"\n")
	writeWorkspaceFile(t, root, "value.h", "#define VALUE 42\n")
	writeWorkspaceFile(t, root, "b.c", "int unrelated(void){return 7;}\n")
	prepareNativeProfile(t, root)
	check := func(wantCode, compiled, hits int) {
		t.Helper()
		code, _, diag := runForTest([]string{"build", "--locked", "--explain-cache"}, root)
		lines := strings.Split(strings.TrimSpace(diag), "\n")
		var r cacheExplanation
		if code != wantCode || json.Unmarshal([]byte(lines[len(lines)-1]), &r) != nil {
			t.Fatalf("%d %s", code, diag)
		}
		if r.Reason == "toolchain_bypass" {
			t.Skip("unsupported GCC environment")
		}
		if r.Calls["compile"] != compiled || r.Objects["application"]["hit"] != hits || r.Objects["runtime"]["hit"] != 1 || r.Calls["link"] != 1 {
			t.Fatal(diag)
		}
	}
	check(0, 0, 2)
	before := string(readSourceFixture(t, root, "build/app"))
	writeWorkspaceFile(t, root, "value.h", "#define VALUE 43\n")
	check(ExitBuildFailure, 1, 1)
	if string(readSourceFixture(t, root, "build/app")) != before {
		t.Fatal("published stale input")
	}
	prepareNativeProfile(t, root)
	check(0, 0, 2)
	cmd := exec.Command(filepath.Join(root, "build/app"))
	_ = cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 43 {
		t.Fatal("wrong rebuilt value")
	}
	writeWorkspaceFile(t, root, "b.c", "int unrelated(void){return 8;}\n")
	check(ExitBuildFailure, 1, 1)
}
