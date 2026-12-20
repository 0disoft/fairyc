package cdriver

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFinalCacheToolchainLookup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	check := func(code string) {
		t.Helper()
		if issue := InspectFinalCacheToolchain(); issue == nil || issue.Code != code {
			t.Fatalf("expected %s, got %+v", code, issue)
		}
	}
	check("gcc_unavailable")
	if err := os.WriteFile(filepath.Join(dir, "gcc"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", ".")
	check("gcc_relative_path")
	t.Setenv("PATH", dir)
	t.Setenv("CPATH", "")
	check("gcc_environment")
}
