package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV280Plan(t *testing.T) {
	root, _ := llvmProject(t)
	if s := llvmCLI(t, root, "build --plan --json"); !strings.Contains(s, `"backend":"native"`) {
		t.Fatal(s)
	}
	if _, err := os.Stat(filepath.Join(root, "build/native-backend")); !os.IsNotExist(err) {
		t.Fatal("dry run published artifact")
	}
}
