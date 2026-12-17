package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cli"
)

func TestProofWorkspaceLocks(t *testing.T) {
	for _, name := range []string{"workspace_quickstart", "std_io_quickstart", "native_test_output_quickstart", "native_test_args_quickstart", "native_test_stdin_quickstart"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(filepath.Join("../../../examples", name))); err != nil {
				t.Fatal(err)
			}
			if err := lockProofWorkspace(root); err != nil {
				t.Fatal(err)
			}
			if name != "workspace_quickstart" {
				return
			}
			if err := os.WriteFile(filepath.Join(root, "src", "main.fy"), []byte("module main;\nfn i32 broken( { return 0; }\n"), 0600); err != nil {
				t.Fatal(err)
			}
			var out, diag bytes.Buffer
			if code := cli.Run([]string{"build", "--locked"}, root, &out, &diag); code != cli.ExitSourceDiagnostics || out.Len() != 0 || !strings.Contains(diag.String(), "E0007") {
				t.Fatal(code, out.String(), diag.String())
			}
		})
	}
}
