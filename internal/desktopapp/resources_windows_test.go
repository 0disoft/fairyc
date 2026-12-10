package desktopapp

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestPortablePublicationSerializesSameProject(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	first, err := lockPortablePublication(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := lockPortablePublication(root)
	if second != nil {
		second.Close()
	}
	if closeErr := first.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		t.Fatalf("concurrent publication got %v, want a lock conflict", err)
	}
	next, err := lockPortablePublication(root)
	if err != nil {
		t.Fatalf("closed publication prevented a retry: %v", err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
}
