package cli

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestStableNativeRuntimeCache(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "windows" && runtime.GOOS != "linux") {
		t.Skip("requires Windows or Linux amd64 native toolchain")
	}
	if runtime.GOOS == "windows" {
		t.Setenv("LocalAppData", t.TempDir())
	} else {
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
	}
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	writeTestSource(t, root, "src/main.fy", linuxStableStreams)
	if code, _, diag := runForTest([]string{"check"}, root); code != 0 {
		t.Fatalf("check: %d %s", code, diag)
	}
	for _, profile := range []cdriver.Profile{cdriver.LowProfile, cdriver.OptimizedProfile} {
		if profile == cdriver.OptimizedProfile {
			prepareLockedBuildFixture(t, root, "--release")
		} else {
			prepareLockedBuildFixture(t, root)
		}
		// Lock preparation can populate the object cache. Measure from an empty cache.
		if runtime.GOOS == "linux" {
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
		}
		for _, want := range []cdriver.RuntimeObjectCacheStatus{cdriver.RuntimeCacheMiss, cdriver.RuntimeCacheHit} {
			var diag strings.Builder
			// Linux locked builds partition the runtime. Exercise standalone runtime
			// reuse here and the locked CLI with the same program below.
			options := workspaceTargetOptions{profile: profile}
			policy := workspaceCompilePolicy{stableDiagnostics: true, runTrapReceipt: true, overlapRuntimePreprocessing: true}
			options.targetID = nativeWorkspaceTarget()
			compiled, code := compileWorkspace(root, options, policy, &diag)
			if code != 0 {
				t.Fatalf("compile: %d %s", code, diag.String())
			}
			status := compiled.artifact.RuntimeCache
			outcome, err := compiled.toolchain.Execute(compiled.artifact, cdriver.NativeExecutionOptions{Input: strings.NewReader("A"), Timeout: time.Minute})
			if err != nil {
				t.Fatal(err)
			}
			exit, stdout, stderr := outcome.ExitCode, outcome.Stdout, outcome.Stderr

			if status != want || exit != 131 || stdout != "한글\n" || stderr != "diagnostic\n" {
				t.Fatalf("%s %s: cache=%s exit=%d stdout=%q stderr=%q", profile.Name, want, status, exit, stdout, stderr)
			}
		}
		var flags []string
		if profile == cdriver.OptimizedProfile {
			flags = append(flags, "--release")
		}
		args, _ := nativeProofCommand(t, root, "run", flags...)
		var out, diag strings.Builder
		code := RunWithInput(args, root, strings.NewReader("B"), &out, &diag)
		if code != ExitProgramTrap || out.String() != "" || diag.String() != "trap: assertion-failed\n  at src/main.fy:6:5\n" {
			t.Fatalf("warm CLI trap: %d %q %q", code, out.String(), diag.String())
		}
	}
}

// Stable Linux builds pin native inputs per profile. Other hosts use a source lock.
func prepareLockedBuildFixture(t *testing.T, root string, flags ...string) {
	t.Helper()
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		prepareNativeProfile(t, root, flags...)
	} else {
		lockTestWorkspace(t, root)
	}
}
