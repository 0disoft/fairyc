package cli

import (
	"strings"
	"testing"
)

func TestLockReportFailureAfterPublication(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, "module main; fn i32 main(){return 0;}")
	var previous string
	for _, state := range []string{"updated", "unchanged"} {
		var diag strings.Builder
		code := Run([]string{"lock"}, root, failingWriter{}, &diag)
		if code != ExitInternalFailure || !strings.Contains(diag.String(), "fairy.lock "+state) || !strings.Contains(diag.String(), ": write failed") {
			t.Fatalf("%s: %d %s", state, code, diag.String())
		}
		current := string(readSourceFixture(t, root, "fairy.lock"))
		if current == "" || previous != "" && previous != current {
			t.Fatalf("unexpected lock after %s", state)
		}
		previous = current
	}
	if code, _, diag := runForTest([]string{"check", "--locked"}, root); code != ExitSuccess {
		t.Fatal(diag)
	}
}
