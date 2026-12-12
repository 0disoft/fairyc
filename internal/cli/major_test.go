package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
