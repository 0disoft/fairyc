//go:build linux || windows

package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegistryReviewWorkspacePromotionIsExclusive(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"stage", "claimed"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "stage", "marker"), []byte("reviewed"), 0o600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	if err := renameReviewWorkspace(directory, "stage", "claimed"); err == nil {
		t.Fatal("publication replaced an existing empty output directory")
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "claimed")); err != nil || len(entries) != 0 {
		t.Fatalf("publication touched existing output: %v, %v", entries, err)
	}
	if err := renameReviewWorkspace(directory, "stage", "free"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "free", "marker")); err != nil || string(data) != "reviewed" {
		t.Fatalf("candidate was not published: %q, %v", data, err)
	}
}
