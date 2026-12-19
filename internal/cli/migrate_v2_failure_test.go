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
