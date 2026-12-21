package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRollbackV2EditReportsIncompleteRecovery(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	edit := migrationEdit{"main.fy", []byte("original"), []byte("new")}
	if err := rollbackV2Edit(root, edit); !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), edit.Path) {
		t.Fatalf("missing original: %v", err)
	}
	for _, value := range []string{"other", "original", "new"} {
		if err := root.WriteFile(edit.Path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		err := rollbackV2Edit(root, edit)
		want := "original"
		if value == "other" {
			want = value
			if err == nil || !strings.Contains(err.Error(), "rollback conflict at main.fy") {
				t.Fatalf("missing conflict: %v", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		if data, err := root.ReadFile(edit.Path); err != nil || string(data) != want {
			t.Fatalf("rollback of %q: %q, %v", value, data, err)
		}
	}
}

func TestPublishV2PartialBackupRetry(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	edit := migrationEdit{"main.fy", []byte("old"), []byte("new")}
	if err := root.WriteFile(edit.Path, edit.Before, 0600); err != nil {
		t.Fatal(err)
	}
	// Fail the second backup after the first has been linked.
	invalid := migrationEdit{"src/" + strings.Repeat("x", 300), []byte("old"), []byte("new")}
	if err := publishV2(t.Context(), root, []migrationEdit{edit, invalid}); err == nil {
		t.Fatal("expected backup write failure")
	}
	if _, err := root.Stat(".fairyc-v1-backup"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial backup remains: %v", err)
	}
	if err := publishV2(t.Context(), root, []migrationEdit{edit}); err != nil {
		t.Fatal(err)
	}
	if err := publishV2(t.Context(), root, []migrationEdit{edit}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected existing backup refusal: %v", err)
	}
	for path, want := range map[string]string{"main.fy": "new", ".fairyc-v1-backup/main.fy": "old"} {
		if data, err := root.ReadFile(path); err != nil || string(data) != want {
			t.Fatalf("%s: %q, %v", path, data, err)
		}
	}
}

func TestV2MigrationOutputFailure(t *testing.T) {
	parent := t.TempDir()
	if code, _, diag := runForTest([]string{"new", "demo", "--uid", "example.demo", "--template", "v1"}, parent); code != ExitSuccess {
		t.Fatal(diag)
	}
	root := filepath.Join(parent, "demo")
	original := string(readSourceFixture(t, root, "src/main.fy"))
	fail := func(prefix, state string) {
		t.Helper()
		var diag strings.Builder
		code := Run(strings.Fields("migrate --from 1 --to 2 --write"), root, migrationOutputFailure{prefix}, &diag)
		if code != ExitInternalFailure || !strings.Contains(diag.String(), state) || !strings.Contains(diag.String(), io.ErrClosedPipe.Error()) {
			t.Fatalf("%s returned %d: %s", prefix, code, diag.String())
		}
	}
	fail("update", "no files changed")
	if string(readSourceFixture(t, root, "src/main.fy")) != original {
		t.Fatal("source changed before publication")
	}
	if _, err := os.Stat(filepath.Join(root, ".fairyc-v1-backup")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected backup: %v", err)
	}
	fail("converted", "migration applied, backup retained at .fairyc-v1-backup")
	if string(readSourceFixture(t, root, ".fairyc-v1-backup/src/main.fy")) != original ||
		!strings.Contains(string(readSourceFixture(t, root, "src/main.fy")), "export answer() -> i32") ||
		!strings.Contains(string(readSourceFixture(t, root, "fairy.lock")), "fairyc-language/22") {
		t.Fatal("missing backup or incomplete conversion after reporting failure")
	}
}

type cancelMigrationOnUpdate struct{ cancel context.CancelFunc }

func (w cancelMigrationOnUpdate) Write(p []byte) (int, error) {
	if strings.HasPrefix(string(p), "update ") {
		w.cancel()
	}
	return len(p), nil
}

func TestV2MigrationCanceledBeforeBackupCanRetry(t *testing.T) {
	parent := t.TempDir()
	if code, _, diag := runForTest([]string{"new", "demo", "--uid", "example.demo", "--template", "v1"}, parent); code != ExitSuccess {
		t.Fatal(diag)
	}
	root := filepath.Join(parent, "demo")
	original := string(readSourceFixture(t, root, "src/main.fy"))
	args := strings.Fields("migrate --from 1 --to 2 --write")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var diag strings.Builder
	code := RunWithContext(ctx, args, root, strings.NewReader(""), cancelMigrationOnUpdate{cancel}, &diag)
	if code != ExitPackageFailure || !strings.Contains(diag.String(), context.Canceled.Error()) {
		t.Fatalf("cancellation: %d %s", code, diag.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".fairyc-v1-backup")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected backup after cancellation: %v", err)
	}
	if string(readSourceFixture(t, root, "src/main.fy")) != original {
		t.Fatal("canceled migration changed source")
	}
	if code, _, err := runForTest(args, root); code != ExitSuccess {
		t.Fatalf("retry: %d %s", code, err)
	}
}

// Change the lock after migrateV2 snapshots it, before publication starts.
type migrationLockChange struct {
	path, replacement string
}

func (w migrationLockChange) Write(p []byte) (int, error) {
	if strings.HasPrefix(string(p), "update fairy.lock") {
		if err := os.WriteFile(w.path, []byte(w.replacement), 0600); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func TestV2MigrationRollsBackFilesOnFinalLockConflict(t *testing.T) {
	parent := t.TempDir()
	if code, _, diag := runForTest([]string{"new", "demo", "--uid", "example.demo", "--template", "v1"}, parent); code != ExitSuccess {
		t.Fatal(diag)
	}
	root := filepath.Join(parent, "demo")
	lockTestWorkspace(t, root)
	before := map[string]string{}
	for _, path := range []string{"fairy.toml", "src/main.fy", "fairy.lock"} {
		before[path] = string(readSourceFixture(t, root, path))
	}
	winner := strings.Replace(before["fairy.lock"], "language/21", "language/22", 1)
	if winner == before["fairy.lock"] {
		t.Fatal("expected a language 21 lock")
	}
	var diag strings.Builder
	out := migrationLockChange{filepath.Join(root, "fairy.lock"), winner}
	code := Run(strings.Fields("migrate --from 1 --to 2 --write"), root, out, &diag)
	if code != ExitPackageFailure || !strings.Contains(diag.String(), "migration conflict at fairy.lock") ||
		!strings.Contains(diag.String(), "originals retained in .fairyc-v1-backup") {
		t.Fatalf("late conflict: %d %s", code, diag.String())
	}
	for path, original := range before {
		if string(readSourceFixture(t, root, ".fairyc-v1-backup/"+path)) != original {
			t.Errorf("lost backup of %s", path)
		}
		want := original
		if path == "fairy.lock" {
			want = winner
		}
		if string(readSourceFixture(t, root, path)) != want {
			t.Errorf("unexpected contents after rollback: %s", path)
		}
	}
}

func TestV3MigrationLateConflict(t *testing.T) {
	for _, path := range []string{"src/main.fy", "fairy.lock"} {
		t.Run(path, func(t *testing.T) {
			root := boundaryProject(t, "v2")
			lockTestWorkspace(t, root)
			before := remoteTree(t, root)
			winner := strings.Repeat("x", len(readSourceFixture(t, root, path)))
			var diag strings.Builder
			code := Run(strings.Fields("migrate --from 2 --to 3 --write"), root, migrationLockChange{filepath.Join(root, path), winner}, &diag)
			if code != ExitPackageFailure || !strings.Contains(diag.String(), "migration conflict at "+filepath.FromSlash(path)) || !strings.Contains(diag.String(), "originals retained in .fairyc-v2-backup") {
				t.Fatal(code, diag.String())
			}
			after := remoteTree(t, root)
			for file, original := range before {
				backup, saved := after[".fairyc-v2-backup/"+file]
				if file == "README.md" || file == ".gitignore" {
					if saved {
						t.Errorf("unrelated file backed up: %s", file)
					}
				} else if !saved || backup != original {
					t.Errorf("backup differs: %s", file)
				}
				if file != path && after[file] != original {
					t.Errorf("rollback failed: %s", file)
				}
			}
			if string(readSourceFixture(t, root, path)) != winner {
				t.Fatal("concurrent edit lost")
			}
		})
	}
}
