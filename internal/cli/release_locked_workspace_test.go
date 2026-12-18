package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestReleaseInstalledLockedWorkspace(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted release compiler")
	}
	if !filepath.IsAbs(compiler) {
		t.Fatal("FAIRYC_RELEASE_COMPILER must be an absolute executable path")
	}
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	native, _ := cdriver.LookupNativeTarget(host)
	artifact := "build/file-search" + native.ExecutableSuffix
	fixture := preview6FileSearch()
	for _, sdk := range []struct {
		name string
		lock []byte
	}{
		{"stage0.87", retainedFileSearchLock(t)},
		{"stage0.88", nil},
		{"stage0.89", fileSearchLock(t, "stage0.89")},
		{"stage0.90", fileSearchLock(t, "stage0.90")},
		{"sdk-0.1.0", fileSearchLock(t, "sdk-0.1.0")},
		{"sdk-0.2.0", fileSearchLock(t, "sdk-0.2.0")},
		{"sdk-0.3.0", fileSearchLock(t, "sdk-0.3.0")},
		{"sdk-0.4.0", fileSearchLock(t, "sdk-0.4.0")},
		{"sdk-0.5.0", fileSearchLock(t, "sdk-0.5.0")},
		{"sdk-0.6.0", fileSearchLock(t, "sdk-0.6.0")},
		{"sdk-0.7.0", fileSearchLock(t, "sdk-0.7.0")},
		{"sdk-0.8.0", fileSearchLock(t, "sdk-0.8.0")},
	} {
		t.Run(sdk.name, func(t *testing.T) {
			original := copyLockedFileSearch(t, fixture, sdk.lock)
			root := migrateInstalledCopy(t, original, compiler)
			if runtime.GOOS != "windows" {
				requireUpgradeSuccess(t, root, compiler, "prepare", "--all")
			}
			prepared := readSourceFixture(t, root, "fairy.lock")
			check := observePublicCLI(t, root, compiler, "check", "--locked")
			if check.status != 0 || check.stderr != "" || !strings.HasSuffix(check.stdout, "lock verified\n") {
				t.Fatalf("locked check: %+v", check)
			}
			semantic := observePublicCLI(t, root, compiler, "test", "--locked")
			if semantic.status != 0 || semantic.stderr != "" || !strings.HasSuffix(semantic.stdout, "test result: ok. 3 passed; 0 failed; lock verified\n") {
				t.Fatalf("locked test: %+v", semantic)
			}
			for _, profile := range []string{"development", "release"} {
				t.Run(profile, func(t *testing.T) {
					var flags []string
					if profile == "release" {
						flags = append(flags, "--release")
					}
					args, state := installedNativeArgs(t, root, compiler, "build", flags...)
					build := publicCLIObservation{stdout: fmt.Sprintf("built: %s (%s, %s, lock %s)\n", artifact, host, profile, state)}
					requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, args...), build)
					want := publicCLIObservation{stdout: "lines=4 matches=2\n"}
					product := filepath.Join(root, filepath.FromSlash(artifact))
					requirePublicCLIObservation(t, observePublicCLI(t, root, product, "sample.txt"), want)
					run, _ := installedNativeArgs(t, root, compiler, "run", flags...)
					input := filepath.Join(root, "sample.txt")
					requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, append(run, "--", input)...), want)
				})
			}
			if !bytes.Equal(prepared, readSourceFixture(t, root, "fairy.lock")) {
				t.Fatal("locked workflow changed the prepared lock")
			}
			verifyMigratedSources(t, root, fixture)
			rollbackInstalledCopy(t, original, root, compiler)
			requireFileSearchSourcesUnchanged(t, root, fixture)
		})
	}
}

// Keep the historical input immutable, including its timestamp. Test the
// installed compiler's entire transition on an independent working copy.
func migrateInstalledCopy(t *testing.T, original, compiler string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(original)); err != nil {
		t.Fatal(err)
	}
	if got := observePublicCLI(t, root, compiler, "check", "--locked"); got.status != ExitPackageFailure {
		t.Fatalf("unmigrated lock accepted: %+v", got)
	}
	plan := requireUpgradeSuccess(t, root, compiler, "migrate", "--plan")
	if !strings.Contains(plan, "update fairy.toml") || !strings.Contains(plan, "update fairy.lock") {
		t.Fatalf("incomplete plan: %s", plan)
	}
	requireOriginalInputs(t, original, root)
	requireUpgradeSuccess(t, root, compiler, "migrate", "--apply")
	requireUpgradeSuccess(t, root, compiler, "migrate", "--check")
	return root
}

func requireOriginalInputs(t *testing.T, original, root string) {
	t.Helper()
	for _, name := range []string{"fairy.toml", "fairy.lock"} {
		if !bytes.Equal(readSourceFixture(t, original, name), readSourceFixture(t, root, name)) {
			t.Fatalf("historical %s differs", name)
		}
	}
	if _, err := os.Stat(filepath.Join(root, migrationBackup)); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup: %v", err)
	}
}

func rollbackInstalledCopy(t *testing.T, original, root, compiler string) {
	t.Helper()
	requireUpgradeSuccess(t, root, compiler, "migrate", "--rollback")
	requireOriginalInputs(t, original, root)
}

// ADR 0577 keeps MSVC source verification separate from native evidence.
func releaseNativeArgs(t *testing.T, run func(string, ...string) publicCLIObservation, root, command string, flags ...string) ([]string, string) {
	t.Helper()
	locked := append([]string{command, "--locked"}, flags...)
	if runtime.GOOS != "windows" {
		return locked, "verified"
	}
	if got := run(root, "check", "--locked"); got.status != ExitSuccess || got.stderr != "" || !strings.HasSuffix(got.stdout, "lock verified\n") {
		t.Fatalf("source verification: %+v", got)
	}
	if got := run(root, locked...); got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, "missing supported native lock for x86_64-windows-msvc/") {
		t.Fatalf("expected MSVC native lock refusal for %v: %+v", locked, got)
	}
	return append([]string{command}, flags...), "unlocked"
}

func installedNativeArgs(t *testing.T, root, compiler, command string, flags ...string) ([]string, string) {
	t.Helper()
	return releaseNativeArgs(t, func(dir string, args ...string) publicCLIObservation {
		return observePublicCLI(t, dir, compiler, args...)
	}, root, command, flags...)
}
