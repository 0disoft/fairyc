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

	for _, args := range [][]string{{"experimental", "fetch-packages", "--offline"}, {"check"}} {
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
