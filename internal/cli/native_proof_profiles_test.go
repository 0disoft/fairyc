package cli

import (
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

// ADR 0577 distinguishes a verified source lock from a native lock. The
// Windows probe compiler accepts a source lock. Stable Windows build/run
// require independent MSVC evidence for each profile.
func checkProofSources(t *testing.T, root string) {
	t.Helper()
	if code, out, diag := runForTest([]string{"check", "--locked"}, root); code != ExitSuccess || diag != "" || !strings.HasSuffix(out, "lock verified\n") {
		t.Fatalf("verify proof sources: %d %q %s", code, out, diag)
	}
}

func proofRuns(t *testing.T, root string, args ...string) [][]string {
	t.Helper()
	release := []string{"run", "--release"}
	if runtime.GOOS == "windows" {
		lockTestWorkspace(t, root)
		checkProofSources(t, root)
	} else {
		release = append(release, "--locked")
	}
	return [][]string{append([]string{"run"}, args...), append(release, args...)}
}

func TestWindowsSourceLockCannotAuthorizeNativeBuild(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	lockTestWorkspace(t, root)
	checkProofSources(t, root)
	for _, profile := range []cdriver.Profile{cdriver.LowProfile, cdriver.OptimizedProfile} {
		for _, run := range []bool{false, true} {
			opt := workspaceTargetOptions{targetID: target.X8664WindowsMSVC, profile: profile}
			policy := workspaceCompilePolicy{stableDiagnostics: true, runTrapReceipt: run}
			_, _, digest, code := loadForLowering(root, true, policy, &strings.Builder{})
			if code != ExitSuccess {
				t.Fatal(code)
			}
			err := bindNativeLock(root, &opt, policy, digest)
			if err != nil && (strings.Contains(err.Error(), "fairyc check --locked") || !strings.Contains(err.Error(), "fairyc lock --native") || strings.Contains(err.Error(), "--release") != (profile == cdriver.OptimizedProfile)) {
				t.Fatalf("invalid Windows recovery: %v", err)
			}
			if err == nil || !strings.Contains(err.Error(), "missing supported native lock for "+nativeKey(opt, policy)) || opt.control.Lock != nil {
				t.Fatal(err)
			}
		}
	}
}

// nativeProofCommand uses an existing source lock. Never refresh migrated
// fixtures here: a stale source must fail the check.
func nativeProofCommand(t *testing.T, root, command string, flags ...string) ([]string, string) {
	t.Helper()
	locked := append([]string{command, "--locked"}, flags...)
	if runtime.GOOS != "windows" {
		return locked, "verified"
	}
	checkProofSources(t, root)
	if code, out, diag := runForTest(locked, root); code != ExitPackageFailure || out != "" || !strings.Contains(diag, "missing supported native lock for x86_64-windows-msvc/") {
		t.Fatalf("expected missing MSVC lock for %v: %d %q %q", locked, code, out, diag)
	}
	return append([]string{command}, flags...), "unlocked"
}
