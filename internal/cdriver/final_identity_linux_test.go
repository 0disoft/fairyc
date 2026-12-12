package cdriver

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFinalSignature(t *testing.T) {
	root := t.TempDir()
	header := filepath.Join(root, "nested.h")
	shadow := filepath.Join(root, "absent")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(header, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		fixed := time.Unix(100000, 0)
		if err := os.Chtimes(header, fixed, fixed); err != nil {
			t.Fatal(err)
		}
	}
	signature := func() [32]byte {
		t.Helper()
		value, ok := finalSignature([]string{header, shadow})
		if !ok {
			t.Fatal("missing signature")
		}
		return value
	}
	write("#define VALUE 1")
	first := signature()
	write("#define VALUE 2")
	second := signature()
	if first == second {
		t.Fatal("same size and mtime concealed header edit")
	}
	if err := os.Mkdir(shadow, 0700); err != nil {
		t.Fatal(err)
	}
	if signature() == second {
		t.Fatal("new include root not detected")
	}
	if _, ok := finalSignature([]string{"bad.h"}); ok {
		t.Fatal("accepted relative input")
	}
}
