//go:build linux || windows

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func TestRegistryReviewWorkspaceCleanupReportsRemainingStage(t *testing.T) {
	for _, name := range []string{"removed", "inspection failure"} {
		t.Run(name, func(t *testing.T) {
			directory := t.TempDir()
			const stage = "stage"
			stagePath := filepath.Join(directory, stage)
			if err := os.Mkdir(stagePath, 0o700); err != nil {
				t.Fatal(err)
			}
			parent, err := os.OpenRoot(directory)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = parent.Close() })
			info, err := parent.Lstat(stage)
			if err != nil {
				t.Fatal(err)
			}
			publication := registryReviewWorkspacePublication{parent: parent, output: "build/candidate", stageName: stage, stageInfo: info}
			if name == "inspection failure" {
				if err := parent.Close(); err != nil {
					t.Fatal(err)
				}
				err := publication.close()
				if !errors.Is(err, os.ErrClosed) || !strings.Contains(err.Error(), `unpublished review workspace "build/stage"`) {
					t.Fatalf("cleanup lost the location or filesystem error: %v", err)
				}
				if _, err := os.Stat(stagePath); err != nil {
					t.Fatalf("expected the reported staging directory to remain: %v", err)
				}
				return
			}
			if err := publication.close(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(stagePath); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("cleanup did not remove the stage: %v", err)
			}
		})
	}
}
