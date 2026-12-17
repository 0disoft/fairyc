package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStableNativeBuildFailurePreservesImage(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "windows" && runtime.GOOS != "linux") {
		t.Skip("requires Windows MSVC or Linux GNU amd64")
	}
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	if code, _, diag := runForTest([]string{"lock"}, root); code != 0 {
		t.Fatal(diag)
	}

	if code, _, diag := runForTest([]string{"build"}, root); code != ExitSuccess {
		t.Fatalf("prepare valid image: %d %s", code, diag)
	}
	name := "app"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	assertStableInvalidBuildPreservesImage(t, root, filepath.Join(root, "build", name))
}

func TestStableNativeRunUsesCurrentLockedSourcesWithRetainedImage(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "windows" && runtime.GOOS != "linux") {
		t.Skip("requires Windows MSVC or Linux GNU amd64")
	}
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	if code, _, diag := runForTest([]string{"lock"}, root); code != 0 {
		t.Fatal(diag)
	}

	if code, _, stderr := runForTest([]string{"build"}, root); code != ExitSuccess || stderr != "" {
		t.Fatalf("prepare retained image: %d %q", code, stderr)
	}
	imageName := "app"
	if runtime.GOOS == "windows" {
		imageName += ".exe"
	}
	imagePath := filepath.Join(root, "build", imageName)
	image := readSourceFixture(t, root, "build/"+imageName)
	requirePublicCLIObservation(t, observePublicCLI(t, root, imagePath), publicCLIObservation{status: 42})
	lock := readSourceFixture(t, root, "fairy.lock")

	writeTestSource(t, root, "libs/answer/src/answer.fy", "module answer; pub fn i32 value() { return 43; }\n")
	run := []string{"run", "--locked"}
	if code, stdout, stderr := runForTest(run, root); code != ExitPackageFailure || stdout != "" || !strings.Contains(stderr, "lockfile is stale") {
		t.Fatalf("run with a stale lock and an existing executable: %d %q %q", code, stdout, stderr)
	}
	lockPath := filepath.Join(root, "fairy.lock")
	practicalFileEquals(t, lockPath, string(lock))
	practicalFileEquals(t, imagePath, string(image))

	refresh := []string{"lock", "--native"}
	if runtime.GOOS == "windows" {
		refresh = []string{"lock"}
	}
	if code, stdout, stderr := runForTest(refresh, root); code != ExitSuccess || !strings.HasSuffix(stdout, "lock updated\n") || stderr != "" {
		t.Fatalf("refresh lock: %d %q %q", code, stdout, stderr)
	}
	refreshedLock := readSourceFixture(t, root, "fairy.lock")
	run, _ = nativeProofCommand(t, root, "run")
	if code, stdout, stderr := runForTest(run, root); code != 43 || stdout != "" || stderr != "" {
		t.Fatalf("run after refreshing the lock: %d %q %q", code, stdout, stderr)
	}
	practicalFileEquals(t, lockPath, string(refreshedLock))
	practicalFileEquals(t, imagePath, string(image))
}

// Source digests are lock inputs: stale --locked fails before semantic analysis.
// Unlocked mode leaves the lock alone and reports the actual source diagnostic.
// Neither failure may replace an already valid executable.
func assertStableInvalidBuildPreservesImage(t *testing.T, root, image string) {
	t.Helper()
	before, err := os.ReadFile(image)
	if err != nil || len(before) == 0 {
		t.Fatalf("read valid image: %v", err)
	}
	lockPath := filepath.Join(root, "fairy.lock")
	lockBefore, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	writeTestSource(t, root, "src/main.fy", "module main;\nfn i32 main() { return missing; }\n")
	code, out, diag := runForTest([]string{"build", "--locked"}, root)
	if code != ExitPackageFailure || out != "" || !strings.Contains(diag, "lockfile is stale") {
		t.Fatalf("stale locked build: %d stdout=%q stderr=%q", code, out, diag)
	}
	practicalFileEquals(t, image, string(before))
	practicalFileEquals(t, lockPath, string(lockBefore))
	code, out, diag = runForTest([]string{"build"}, root)
	if code != ExitSourceDiagnostics || out != "" || !strings.Contains(diag, "E0101") {
		t.Fatalf("unlocked invalid source build: %d stdout=%q stderr=%q", code, out, diag)
	}
	practicalFileEquals(t, image, string(before))
}

func TestColdBuildHasPublicationTargetBeforeCompile(t *testing.T) {
	host, err := stableNativeTargetOptions(t.Context(), stableNativeOptions{})
	if err != nil {
		t.Skip(err)
	}
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	var diag strings.Builder
	plan, workspace, code := prepareWorkspaceNativeBuild(root, host, workspaceCompilePolicy{stableDiagnostics: true}, &diag)
	if code != 0 || diag.Len() != 0 || workspace.target.ID != host.targetID || workspace.target.ExecutableSuffix != plan.target.ExecutableSuffix {
		t.Fatalf("prepare: %d target=%q suffix=%q want %q %q: %s", code, workspace.target.ID, workspace.target.ExecutableSuffix, host.targetID, plan.target.ExecutableSuffix, diag.String())
	}
}
