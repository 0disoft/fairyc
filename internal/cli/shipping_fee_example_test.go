package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestShippingFeeExampleCLI(t *testing.T) {
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Skip(err)
	}
	native, _ := cdriver.LookupNativeTarget(id)

	example := filepath.Join("..", "..", "examples", "shipping_fee_cli")
	data, err := os.ReadFile(filepath.Join(example, "tests", "cli-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name           string
		Args           []string
		Stdout, Stderr string
		ExitCode       int
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 5 {
		t.Fatalf("CLI cases = %d, want 5", len(cases))
	}

	root := t.TempDir()
	for _, name := range []string{"fairy.toml", "fairy.lock"} {
		contents, err := os.ReadFile(filepath.Join(example, name))
		if err != nil {
			t.Fatal(err)
		}
		writeWorkspaceFile(t, root, name, string(contents))
	}
	if err := os.CopyFS(filepath.Join(root, "src"), os.DirFS(filepath.Join(example, "src"))); err != nil {
		t.Fatal(err)
	}
	prepareLockedBuildFixture(t, root)
	args, _ := nativeProofCommand(t, root, "build")
	code, stdout, stderr := runForTest(args, root)
	if code != ExitSuccess || stderr != "" {
		t.Fatalf("build: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	t.Logf("built once for %s", id)
	executable := filepath.Join(root, "build", "shipping-fee"+native.ExecutableSuffix)
	for _, test := range cases {
		t.Run(test.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, executable, test.Args...)
			cmd.Dir = root
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			if ctx.Err() != nil {
				t.Fatal(ctx.Err())
			}
			var exitErr *exec.ExitError
			if err != nil && !errors.As(err, &exitErr) {
				t.Fatal(err)
			}
			code := cmd.ProcessState.ExitCode()
			if code != test.ExitCode || stdout.String() != test.Stdout || stderr.String() != test.Stderr {
				t.Fatalf("args=%q: exit=%d stdout=%q stderr=%q; want exit=%d stdout=%q stderr=%q",
					test.Args, code, &stdout, &stderr, test.ExitCode, test.Stdout, test.Stderr)
			}
			t.Logf("exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
		})
	}
}
