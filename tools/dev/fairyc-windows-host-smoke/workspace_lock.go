package main

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/cli"
)

func lockProofWorkspace(root string) error {
	var out, diag bytes.Buffer
	if code := cli.Run([]string{"lock"}, root, &out, &diag); code != cli.ExitSuccess || diag.Len() != 0 || (out.String() != "lock updated\n" && out.String() != "lock unchanged\n") {
		return fmt.Errorf("lock proof workspace: code %d, stdout %q, stderr %q", code, out.String(), diag.String())
	}
	return checkProofWorkspace(root)
}

// MSVC has no stable native lock. Verify sources separately before ordinary builds.
func checkProofWorkspace(root string) error {
	var out, diag bytes.Buffer
	if code := cli.Run([]string{"check", "--locked"}, root, &out, &diag); code != cli.ExitSuccess || diag.Len() != 0 || !strings.HasSuffix(out.String(), "lock verified\n") {
		return fmt.Errorf("check proof workspace: code %d, stdout %q, stderr %q", code, out.String(), diag.String())
	}
	return nil
}
