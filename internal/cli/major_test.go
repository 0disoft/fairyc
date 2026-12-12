package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestMajorMigration(t *testing.T) {
	root := t.TempDir()
	old := strings.Replace(string(readSourceFixture(t, filepath.Join("..", "..", "examples", "sqlite_resource"), "fairy.toml")), "language/21", "language/20", 1)
	writeWorkspaceFile(t, root, "fairy.toml", old)
	writeWorkspaceFile(t, root, "src/main.fy", "module main;fn i32 main(){return 0;}")
	run := func(want int, args ...string) {
		t.Helper()
		if code, out, diag := runForTest(args, root); code != want {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
	run(1, "migrate", "--check")
	run(0, "migrate", "--plan")
	if string(readSourceFixture(t, root, "fairy.toml")) != old {
		t.Fatal("plan changed manifest")
	}
	run(0, "migrate", "--apply")
	run(0, "migrate", "--check")
	run(0, "check", "--locked")
	run(ExitPackageFailure, "build", "--locked")
	data := readSourceFixture(t, root, "fairy.lock")
	writeWorkspaceFile(t, root, "fairy.lock", "other")
	run(0, "check")
	run(ExitPackageFailure, "migrate", "--rollback")
	if !bytes.Equal(readSourceFixture(t, root, "fairy.lock"), []byte("other")) {
		t.Fatal("conflict overwritten")
	}
	writeWorkspaceFile(t, root, "fairy.lock", string(data))
	run(0, "migrate", "--rollback")
	if string(readSourceFixture(t, root, "fairy.toml")) != old {
		t.Fatal("rollback failed")
	}
	if _, err := os.Stat(filepath.Join(root, "fairy.lock")); !os.IsNotExist(err) {
		t.Fatal("lock left behind")
	}
}

func TestMigrationBackupPartialWriteAndRetry(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	interrupted := errors.New("interrupted backup")
	input := io.MultiReader(strings.NewReader("[{"), iotest.ErrReader(interrupted))
	if err := writeMigrationFile(root, migrationBackup, input, root.Link); !errors.Is(err, interrupted) {
		t.Fatalf("write failure: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("partial backup or staging file retained: %v %v", entries, err)
	}
	if err := writeMigrationFile(root, migrationBackup, strings.NewReader("[]"), root.Link); err != nil {
		t.Fatal(err)
	}
	if err := writeMigrationFile(root, migrationBackup, strings.NewReader("[{}]"), root.Link); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected conflict: %v", err)
	}
	if got, err := root.ReadFile(migrationBackup); err != nil || string(got) != "[]" {
		t.Fatalf("backup overwritten: %s %v", got, err)
	}
}

type migrationOutputFailure struct{ prefix string }

func (w migrationOutputFailure) Write(p []byte) (int, error) {
	if bytes.HasPrefix(p, []byte(w.prefix)) {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestMigrationOutputFailure(t *testing.T) {
	root := t.TempDir()
	old := strings.Replace(workspaceSessionMemberManifest, "language/21", "language/20", 1)
	writeWorkspaceFile(t, root, "fairy.toml", old)
	writeWorkspaceFile(t, root, "src/main.fy", "module main;fn i32 main(){return 0;}")
	fail := func(mode, prefix, state string) {
		t.Helper()
		var diag bytes.Buffer
		code := Run([]string{"migrate", mode}, root, migrationOutputFailure{prefix}, &diag)
		if code != ExitInternalFailure || !strings.Contains(diag.String(), state) || !strings.Contains(diag.String(), io.ErrClosedPipe.Error()) {
			t.Fatalf("%s returned %d: %s", mode, code, diag.String())
		}
	}
	unchanged := func() {
		t.Helper()
		if string(readSourceFixture(t, root, "fairy.toml")) != old {
			t.Fatal("manifest changed")
		}
		for _, name := range []string{"fairy.lock", migrationBackup} {
			if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
				t.Fatalf("unexpected %s: %v", name, err)
			}
		}
	}
	for _, mode := range []string{"--check", "--plan", "--apply"} {
		fail(mode, "update", "no files changed")
		unchanged()
	}
	fail("--apply", "applied", "backup retained")
	if code, _, diag := runForTest([]string{"check", "--locked"}, root); code != ExitSuccess {
		t.Fatal(diag)
	}
	fail("--check", "already current", "already current")
	fail("--rollback", "restored", "rollback completed")
	unchanged()
}

func TestMigrationRollbackPreflightsAllPackages(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	manifests := map[string]string{
		"fairy.toml":             workspaceSessionRootManifest,
		"libs/answer/fairy.toml": workspaceSessionMemberManifest,
	}
	old := func(text string) string { return strings.Replace(text, "language/21", "language/20", 1) }
	for file, current := range manifests {
		writeWorkspaceFile(t, root, file, old(current))
	}
	if code, _, diag := runForTest([]string{"migrate", "--apply"}, root); code != ExitSuccess || diag != "" {
		t.Fatal(code, diag)
	}
	backup := readSourceFixture(t, root, migrationBackup)
	lock := readSourceFixture(t, root, "fairy.lock")
	assertFile := func(name, want string) {
		t.Helper()
		if got := string(readSourceFixture(t, root, name)); got != want {
			t.Fatalf("%s: got %q, want %q", name, got, want)
		}
	}
	for file, current := range manifests {
		assertFile(file, current)
	}
	// The lock is the last edit. A conflict here must leave BOTH manifests
	// in their migrated state and retain the original recovery data.
	const conflict = "another writer's lock"
	writeWorkspaceFile(t, root, "fairy.lock", conflict)
	if code, out, diag := runForTest([]string{"migrate", "--rollback"}, root); code != ExitPackageFailure || out != "" || !strings.Contains(diag, "migration conflict at fairy.lock") {
		t.Fatal(code, out, diag)
	}
	for file, current := range manifests {
		assertFile(file, current)
	}
	assertFile("fairy.lock", conflict)
	assertFile(migrationBackup, string(backup))

	// A truncated lock is also a conflict when the original lock was absent.
	writeWorkspaceFile(t, root, "fairy.lock", "")
	if code, out, diag := runForTest([]string{"migrate", "--rollback"}, root); code != ExitPackageFailure || out != "" || !strings.Contains(diag, "migration conflict at fairy.lock") {
		t.Fatal(code, out, diag)
	}
	for file, current := range manifests {
		assertFile(file, current)
	}
	assertFile("fairy.lock", "")
	assertFile(migrationBackup, string(backup))

	// Recreate an interrupted rollback with one manifest already restored.
	writeWorkspaceFile(t, root, "fairy.lock", string(lock))
	writeWorkspaceFile(t, root, "fairy.toml", old(manifests["fairy.toml"]))
	if code, _, diag := runForTest([]string{"migrate", "--rollback"}, root); code != ExitSuccess || diag != "" {
		t.Fatal(code, diag)
	}
	for file, current := range manifests {
		assertFile(file, old(current))
	}
	for _, file := range []string{"fairy.lock", migrationBackup} {
		if _, err := os.Stat(filepath.Join(root, file)); !os.IsNotExist(err) {
			t.Fatalf("%s after rollback: %v", file, err)
		}
	}
}
