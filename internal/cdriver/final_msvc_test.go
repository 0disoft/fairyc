package cdriver

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestMSVCFinalInputs(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"link.exe", "c1.dll", "stdio.h", "runtime.lib"} {
		name := filepath.Join(dir, file)
		paths := []string{name, dir}
		write := func(s string) {
			t.Helper()
			if err := os.WriteFile(name, []byte(s), 0600); err != nil {
				t.Fatal(err)
			}
			stamp := time.Unix(1200, 0)
			if err := os.Chtimes(name, stamp, stamp); err != nil {
				t.Fatal(err)
			}
		}
		write("a")
		snapshot := map[string][32]byte{name: sha256.Sum256([]byte("a"))}
		old, ok := msvcSignature(paths, snapshot)
		if !ok {
			t.Fatal(file)
		}
		if current, ok := msvcSignature(paths, nil); !ok || current != old {
			t.Fatal("inconsistent capture", name)
		}
		write("b")
		if current, ok := msvcSignature(paths, nil); !ok || current == old {
			t.Fatal("missed replacement", name)
		}
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
		if _, ok := msvcSignature(paths, nil); ok {
			t.Fatal("missing input accepted")
		}
	}
	if validMSVCImage([]byte("truncated"), 3) {
		t.Fatal("invalid PE accepted")
	}
}

func TestSharedPreprocessingSnapshot(t *testing.T) {
	name := filepath.Join(t.TempDir(), "value.h")
	write := func(value string) {
		if err := os.WriteFile(name, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	l := &NativeLock{observed: new(sync.Map)}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if got, err := l.headerSnapshot(name); err != nil || got != sha256.Sum256([]byte("first")) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	write("other")
	old, err := l.headerSnapshot(name)
	current, check := nativeFileHash(name)
	if err != nil || check != nil || old == current {
		t.Fatal("lost earlier snapshot")
	}
}

func TestMSVCNestedShadowDirectory(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "include")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	var paths []string
	if !trackMSVCIncludeDirs(map[string]bool{root: true}, map[string]bool{filepath.Join(t.TempDir(), "include", "nested"): true}, &paths) || len(paths) != 1 || paths[0] != parent {
		t.Fatal(paths)
	}
}
