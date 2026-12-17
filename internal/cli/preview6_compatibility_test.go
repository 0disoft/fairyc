package cli

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
)

func TestPreview6LockedWorkspaceCompatibility(t *testing.T) {
	testLockedFileSearchCompatibility(t, preview6FileSearch(), nil)
}

func TestRetainedSDKLockedWorkspaceCompatibility(t *testing.T) {
	for _, stage := range []string{"stage0.87", "stage0.89", "stage0.90", "sdk-0.1.0", "sdk-0.2.0", "sdk-0.3.0", "sdk-0.4.0", "sdk-0.5.0", "sdk-0.6.0", "sdk-0.7.0", "sdk-0.8.0"} {
		t.Run(stage, func(t *testing.T) {
			testLockedFileSearchCompatibility(t, preview6FileSearch(), fileSearchLock(t, stage))
		})
	}
}

func TestStage090LockedVectorWorkspaceCompatibility(t *testing.T) {
	testLockedVectorWorkspaceCompatibility(t, nil)
}

func TestRetainedSDKLockedVectorWorkspaceCompatibility(t *testing.T) {
	for _, version := range []string{"0.3.0", "0.4.0", "0.5.0", "0.6.0", "0.7.0", "0.8.0"} {
		t.Run(version, func(t *testing.T) {
			lock, err := os.ReadFile("testdata/compatibility/sdk-" + version + "-vector.lock")
			if err != nil {
				t.Fatal(err)
			}
			testLockedVectorWorkspaceCompatibility(t, lock)
		})
	}
}

func testLockedVectorWorkspaceCompatibility(t *testing.T, pinnedLock []byte) {
	t.Helper()
	fixture := os.DirFS("testdata/compatibility/stage0.90-vector")
	testLockedWorkspaceCompatibility(t, fixture, pinnedLock, lockedWorkspaceExpectations{
		name: "std-vec-quickstart", tests: 1, nativeTest: true, stdout: "42",
	})
}

func preview6FileSearch() fs.FS {
	return os.DirFS("testdata/compatibility/preview-6-file-search")
}

func testLockedFileSearchCompatibility(t *testing.T, fixture fs.FS, pinnedLock []byte) {
	t.Helper()
	testLockedWorkspaceCompatibility(t, fixture, pinnedLock, lockedWorkspaceExpectations{
		name: "file-search", tests: 3, stdout: "lines=4 matches=2\n", args: []string{"sample.txt"},
	})
}

type lockedWorkspaceExpectations struct {
	name       string
	tests      int
	nativeTest bool
	stdout     string
	args       []string
}

func testLockedWorkspaceCompatibility(t *testing.T, fixture fs.FS, pinnedLock []byte, expected lockedWorkspaceExpectations) {
	t.Helper()
	t.Run("check", func(t *testing.T) {
		root := migratedWorkspace(t, fixture, pinnedLock)
		code, stdout, stderr := runForTest([]string{"check", "--locked"}, root)
		if code != ExitSuccess || !strings.HasSuffix(stdout, "lock verified\n") || stderr != "" {
			t.Fatalf("locked check: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		testArgs := []string{"test", "--locked"}
		if expected.nativeTest {
			if _, err := cdriver.HostNativeTarget(); err != nil {
				t.Skip(err)
			}
			testArgs = append(testArgs, "--native")
		}
		code, stdout, stderr = runForTest(testArgs, root)
		want := fmt.Sprintf("test result: ok. %d passed; 0 failed; lock verified\n", expected.tests)
		if code != ExitSuccess || !strings.HasSuffix(stdout, want) || stderr != "" {
			t.Fatalf("locked test: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		verifyMigratedSources(t, root, fixture)
	})

	t.Run("native", func(t *testing.T) {
		id, err := cdriver.HostNativeTarget()
		if err != nil {
			t.Skip(err)
		}
		native, _ := cdriver.LookupNativeTarget(id)
		output := path.Join("build", expected.name+native.ExecutableSuffix)
		for _, profile := range []string{"development", "release"} {
			t.Run(profile, func(t *testing.T) {
				root := migratedWorkspace(t, fixture, pinnedLock)
				var flags []string
				if profile == "release" {
					flags = append(flags, "--release")

				}
				if runtime.GOOS != "windows" {
					prepareNativeProfile(t, root, flags...)
				}
				args, state := nativeProofCommand(t, root, "build", flags...)
				code, stdout, stderr := runForTest(args, root)
				want := fmt.Sprintf("built: %s (%s, %s, lock %s)\n", output, id, profile, state)
				if code != ExitSuccess || stdout != want || stderr != "" {
					t.Fatalf("locked build: exit=%d stdout=%q stderr=%q; want stdout=%q", code, stdout, stderr, want)
				}

				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				command := exec.CommandContext(ctx, filepath.Join(root, filepath.FromSlash(output)), expected.args...)
				command.Dir = root
				var programOutput, programError bytes.Buffer
				command.Stdout, command.Stderr = &programOutput, &programError
				if err := command.Run(); err != nil || programOutput.String() != expected.stdout || programError.Len() != 0 {
					t.Fatalf("built executable: err=%v stdout=%q stderr=%q", err, &programOutput, &programError)
				}
				verifyMigratedSources(t, root, fixture)
			})
		}

		t.Run("stale-source", func(t *testing.T) {
			root := migratedWorkspace(t, fixture, pinnedLock)
			// A valid source edit must still invalidate the historical lock.
			source := "src/main.fy"
			original, err := fs.ReadFile(fixture, source)
			if err != nil {
				t.Fatal(err)
			}
			writeTestSource(t, root, source, string(original)+"\n// Lock mismatch control.\n")
			code, stdout, stderr := runForTest([]string{"build", "--locked"}, root)
			if code != ExitPackageFailure || stdout != "" || !strings.Contains(stderr, "lockfile is stale") {
				t.Fatalf("stale lock: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(output))); !os.IsNotExist(err) {
				t.Fatalf("stale build must leave no executable, stat error=%v", err)
			}
		})
	})
}

func prepareNativeProfile(t *testing.T, root string, flags ...string) {
	t.Helper()
	if code, _, diag := runForTest(append([]string{"lock", "--native"}, flags...), root); code != 0 {
		t.Fatal(diag)
	}
}

func migratedWorkspace(t *testing.T, fixture fs.FS, pin []byte) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, fixture); err != nil {
		t.Fatal(err)
	}
	if pin != nil {
		writeTestSource(t, root, lockfile.FileName, string(pin))
	}
	before := readSourceFixture(t, root, lockfile.FileName)
	if code, _, _ := runForTest([]string{"check", "--locked"}, root); code != ExitPackageFailure {
		t.Fatal("old lock admitted")
	}
	if code, _, diag := runForTest([]string{"migrate", "--apply"}, root); code != 0 {
		t.Fatal(diag)
	}
	t.Cleanup(func() {
		if code, _, diag := runForTest([]string{"migrate", "--rollback"}, root); code != 0 {
			t.Error(diag)
		}
		if !bytes.Equal(before, readSourceFixture(t, root, lockfile.FileName)) {
			t.Error("rollback lost historical SDK lock")
		}
	})
	return root
}

func verifyMigratedSources(t *testing.T, root string, fixture fs.FS) {
	t.Helper()
	if code, _, diag := runForTest([]string{"check", "--locked"}, root); code != 0 {
		t.Fatal(diag)
	}
	if err := fs.WalkDir(fixture, ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || name == lockfile.FileName {
			return err
		}
		want, err := fs.ReadFile(fixture, name)
		if err != nil {
			return err
		}
		if name == "fairy.toml" {
			want = bytes.ReplaceAll(want, []byte("fairyc-language/20"), []byte("fairyc-language/21"))
		}
		if !bytes.Equal(want, readSourceFixture(t, root, name)) {
			return fmt.Errorf("changed %s", name)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func copyLockedFileSearch(t *testing.T, fixture fs.FS, pinnedLock []byte) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, fixture); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(root, lockfile.FileName)
	if pinnedLock != nil {
		if err := os.WriteFile(lockPath, pinnedLock, 0600); err != nil {
			t.Fatal(err)
		}
	}
	frozenLock, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	// Detect a rewrite even if it produced the same bytes.
	timestamp := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(lockPath, timestamp, timestamp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		lock, err := os.ReadFile(lockPath)
		if err != nil {
			t.Error(err)
			return
		}
		info, err := os.Stat(lockPath)
		if err != nil {
			t.Error(err)
			return
		}
		if !bytes.Equal(lock, frozenLock) || !info.ModTime().Equal(timestamp) {
			t.Errorf("fairy.lock changed: bytesEqual=%t modTime=%s", bytes.Equal(lock, frozenLock), info.ModTime())
		}
	})
	return root
}

func requireFileSearchSourcesUnchanged(t *testing.T, root string, fixture fs.FS) {
	t.Helper()
	err := fs.WalkDir(fixture, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || name == lockfile.FileName {
			return err
		}
		want, err := fs.ReadFile(fixture, name)
		if err != nil {
			return err
		}
		actual, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		if !bytes.Equal(actual, want) {
			return fmt.Errorf("release fixture input %q changed", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
