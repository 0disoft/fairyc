package main

import (
	"bytes"
	"fmt"
	"github.com/0disoft/fairyc/internal/cli"
)

func lockProofWorkspace(root string) error {
	var out, diag bytes.Buffer
	if code := cli.Run([]string{"lock"}, root, &out, &diag); code != cli.ExitSuccess || diag.Len() != 0 || (out.String() != "lock updated\n" && out.String() != "lock unchanged\n") {
		return fmt.Errorf("lock proof workspace: code %d, stdout %q, stderr %q", code, out.String(), diag.String())
	}
	return nil
}
