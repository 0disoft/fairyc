package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectUnreviewedEngine(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"fairy.toml", "src/main.fy"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("unreviewed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := generate(root, out); err == nil || !strings.Contains(err.Error(), "unreviewed Brownie engine snapshot") {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(out); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
