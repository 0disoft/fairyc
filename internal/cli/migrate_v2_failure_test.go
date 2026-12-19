package cli

import (
	"errors"
	"os"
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
