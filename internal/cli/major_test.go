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
