package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLockedOfflineFetch(t *testing.T) {
	proveLockedOfflineFetch(t, "")
}

func TestReleaseInstalledLockedOfflineFetch(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted release compiler")
	}
	proveLockedOfflineFetch(t, compiler)
}

func proveLockedOfflineFetch(t *testing.T, compiler string) {
	t.Helper()
	root := remoteCLIWorkspace(t)
	memberPath := filepath.Join(root, "vendor", "math")
	lockPath := filepath.Join(root, "fairy.lock")
	fetch := []string{"fetch", "--locked", "--offline"}
	run := func(args ...string) publicCLIObservation {
		if compiler != "" {
			return observePublicCLI(t, root, compiler, args...)
		}
		code, stdout, stderr := runForTest(args, root)
		return publicCLIObservation{status: code, stdout: stdout, stderr: stderr}
	}
	requireFetchFailure := func(args []string, status int, message string) {
		t.Helper()
		if got := run(args...); got.status != status || got.stdout != "" || !strings.Contains(got.stderr, message) {
			t.Fatalf("%v: %+v", args, got)
		}
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	rename := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	requireUninstalled := func() {
		t.Helper()
		if _, err := os.Stat(memberPath); !os.IsNotExist(err) {
			t.Fatalf("failed fetch changed the destination: %v", err)
		}
	}
	for _, args := range [][]string{{"fetch"}, {"fetch", "--offline"}, {"fetch", "--locked"}, {"fetch", "--locked", "--offline", "--offline"}} {
		requireFetchFailure(args, ExitInvalidInvocation, "command")
	}
	requireFetchFailure(fetch, ExitPackageFailure, "requires a valid fairy.lock")
	requireUninstalled()

	for _, args := range [][]string{{"experimental", "fetch-packages", "--offline"}, {"check"}, {"lock"}} {
		if got := run(args...); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("prepare locked cache %v: %+v", args, got)
		}
	}
	approved := read(lockPath)
	plan := filepath.Join(root, "fairy.sources.json")
	planBefore := read(plan)
	manifest := filepath.Join(root, "fairy.toml")
	manifestBefore := read(manifest)

	writeWorkspaceFile(t, root, "vendor/math/src/math.fy", "module math;pub fn i32 value(){return 41;}\n")
	if got := run("check"); got.status != ExitSuccess {
		t.Fatalf("prepare a different valid lock: %+v", got)
	}
	requirePublicCLIObservation(t, run("lock"), publicCLIObservation{stdout: "lock updated\n"})
	mismatch := read(lockPath)
	if bytes.Equal(approved, mismatch) {
		t.Fatal("fixture did not produce a different lock")
	}
	rename(memberPath, filepath.Join(root, "old-member"))
	requireFetchFailure(fetch, ExitPackageFailure, "source digest differs from fairy.lock")
	requireUninstalled()
	if !bytes.Equal(read(lockPath), mismatch) {
		t.Fatal("failed fetch changed the lock")
	}

	writeWorkspaceFile(t, root, "fairy.lock", string(approved))
	cache := filepath.Join(root, "build", "package-sources")
	rename(cache, filepath.Join(root, "old-cache"))
	requireFetchFailure(fetch, ExitPackageFailure, "offline source cache miss")
	requireUninstalled()
	rename(filepath.Join(root, "old-cache"), cache)
	requirePublicCLIObservation(t, run(fetch...), publicCLIObservation{
		stdout: "packages fetched: 1 package(s), 0 downloaded, 1 cache hit(s), 1 installed, 0 reused\n",
	})
	requirePublicCLIObservation(t, run("fetch", "--offline", "--locked"), publicCLIObservation{
		stdout: "packages fetched: 1 package(s), 0 downloaded, 1 cache hit(s), 0 installed, 1 reused\n",
	})
	if got := run("check", "--locked"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("restored package does not match the lock: %+v", got)
	}
	if !bytes.Equal(read(lockPath), approved) || !bytes.Equal(read(plan), planBefore) || !bytes.Equal(read(manifest), manifestBefore) {
		t.Fatal("fetch changed workspace inputs")
	}
}

func TestLockedOfflineFetchPlan(t *testing.T) {
	root, plan := twoPackageWorkspace(t)
	run := func(want int, args ...string) string {
		t.Helper()
		code, out, stderr := runForTest(args, root)
		if code != want || (want == 0 && stderr != "") || (want != 0 && (out != "" || stderr == "")) {
			t.Fatalf("%v: %d %q %q", args, code, out, stderr)
		}
		if want != 0 {
			return stderr
		}
		return out
	}
	run(0, "experimental", "fetch-packages", "--offline")
	run(0, "check")
	run(0, "lock")
	lock := readSourceFixture(t, root, "fairy.lock")
	missing := filepath.Join(root, "vendor", "math")
	if err := os.Rename(missing, filepath.Join(root, "backup")); err != nil {
		t.Fatal(err)
	}
	absent := func() {
		t.Helper()
		if _, err := os.Lstat(missing); !os.IsNotExist(err) {
			t.Fatalf("unexpected installation: %v", err)
		}
	}
	run(ExitInvalidInvocation, "fetch", "--dry-run", "--offline")
	run(ExitInvalidInvocation, "fetch", "--locked", "--offline", "--dry-run", "--dry-run")
	run(ExitInvalidInvocation, "fetch", "--locked", "--offline", "--json", "--json")
	preview := run(0, "fetch", "--dry-run", "--offline", "--locked")
	if preview != "install vendor/math (example.math 1.0.0)\nreuse vendor/offset (example.offset 1.0.0)\npackage plan: 2 package(s), 1 to install, 1 to reuse\n" {
		t.Fatal(preview)
	}
	absent()
	report := run(0, "fetch", "--locked", "--offline", "--json", "--dry-run")
	want := `{"schema":"fairyc.fetch/v1","dryRun":true,"packages":2,"cacheHits":2,"install":1,"reuse":1,"actions":[{"path":"vendor/math","packageUid":"example.math","version":"1.0.0","sha256":"` + plan.Packages[0].SHA256 + `","action":"install"},{"path":"vendor/offset","packageUid":"example.offset","version":"1.0.0","sha256":"` + plan.Packages[1].SHA256 + `","action":"reuse"}]}` + "\n"
	if report != want {
		t.Fatal(report)
	}
	absent()
	writeWorkspaceFile(t, root, "vendor/offset/extra.txt", "keep")
	for _, flags := range [][]string{{"--dry-run"}, nil} {
		msg := run(ExitPackageFailure, append([]string{"fetch", "--locked", "--offline", "--json"}, flags...)...)
		if !strings.Contains(msg, "vendor/offset") || strings.Contains(msg, "installed before failure") {
			t.Fatal(msg)
		}
		absent()
	}
	if err := os.Remove(filepath.Join(root, "vendor", "offset", "extra.txt")); err != nil {
		t.Fatal(err)
	}
	actual := run(0, "fetch", "--json", "--offline", "--locked")
	if actual != strings.Replace(want, "true", "false", 1) {
		t.Fatal(actual)
	}
	run(0, "check", "--locked")
	if !bytes.Equal(lock, readSourceFixture(t, root, "fairy.lock")) {
		t.Fatal("changed lock")
	}
}

func TestLockedOfflineFetchPreviewReadOnly(t *testing.T) {
	root := remoteCLIWorkspace(t)
	for _, args := range [][]string{{"experimental", "fetch-packages", "--offline"}, {"check"}, {"lock"}} {
		if code, _, err := runForTest(args, root); code != 0 {
			t.Fatal(err)
		}
	}
	vendor := filepath.Join(root, "vendor")
	if err := os.Rename(vendor, filepath.Join(root, "saved")); err != nil {
		t.Fatal(err)
	}
	preview := func(reason string) {
		t.Helper()
		code, out, msg := runForTest([]string{"fetch", "--locked", "--offline", "--dry-run", "--json"}, root)
		if reason == "" {
			if code != ExitSuccess || msg != "" || !strings.Contains(out, `"install":1`) {
				t.Fatalf("%d %q %q", code, out, msg)
			}
		} else if code != ExitPackageFailure || out != "" || !strings.Contains(msg, reason) {
			t.Fatalf("%d %q %q", code, out, msg)
		}
		if _, err := os.Lstat(vendor); !os.IsNotExist(err) {
			t.Fatalf("preview created vendor: %v", err)
		}
	}
	preview("")
	lock := filepath.Join(root, ".fairyc-fetch.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		t.Fatal(err)
	}
	preview("exclusive package fetch lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "build", "package-sources"), filepath.Join(root, "old-cache")); err != nil {
		t.Fatal(err)
	}
	preview("offline source cache miss")
}
