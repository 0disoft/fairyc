package main

import (
	"bytes"
	"github.com/0disoft/fairyc/internal/cli"
	"github.com/0disoft/fairyc/internal/windowsunwindprobe"
	"os"
	"strings"
	"testing"
)

func TestMixedStackInput(t *testing.T) {
	for _, value := range []string{"40", "13"} {
		unit, err := mixedStackUnit(strings.ReplaceAll(windowsunwindprobe.MixedFairySource, "INPUT_VALUE", value))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"fairyc_fixture_mixed_outer", "fairyc_fixture_mixed_inspect", "fairyc_fixture_mixed_observe"} {
			if strings.Count(unit.Source, name) < 2 {
				t.Errorf("missing declaration or call for %s", name)
			}
		}
	}
}

func TestTimeoutProofSourceLock(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../../examples/native_test_timeout_quickstart")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := lockProofWorkspace(root); err != nil {
			t.Fatal(err)
		}
		var out, diag bytes.Buffer
		if code := cli.Run([]string{"test", "--list", "--locked"}, root, &out, &diag); code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "tests::timeout::hangs") {
			t.Fatal(code, out.String(), diag.String())
		}
	}
}
