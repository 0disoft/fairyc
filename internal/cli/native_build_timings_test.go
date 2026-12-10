package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestStableBuildTimingsStream(t *testing.T) {
	if _, err := cdriver.HostNativeTarget(); err != nil {
		t.Skip(err)
	}
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	if code, _, diag := runForTest([]string{"check"}, root); code != ExitSuccess {
		t.Fatalf("check: %d %s", code, diag)
	}
	args := []string{"build", "--release", "--locked", "--json"}
	code, plainOut, diag := runForTest(args, root)
	if code != ExitSuccess || diag != "" {
		t.Fatalf("build: %d %s", code, diag)
	}
	code, timedOut, diag := runForTest(append(args, "--timings"), root)
	var report struct {
		Schema    string `json:"schema"`
		ElapsedNS int64  `json:"elapsed_ns"`
		cdriver.NativeBuildObservations
	}
	if code != ExitSuccess || json.Unmarshal([]byte(diag), &report) != nil ||
		report.Schema != "fairyc.native-build-timings/v1" || report.ElapsedNS <= 0 ||
		report.Steps["preprocess"].Calls == 0 || report.Steps["link"].Calls+report.Steps["compile/link"].Calls == 0 ||
		len(report.Objects["runtime"]) == 0 || len(report.Objects["unit"]) == 0 {
		t.Fatalf("timed build: %d, output %q, report %q", code, timedOut, diag)
	}
	const receipt = "fairyc.workspace-build-receipt/v1"
	for _, output := range []string{plainOut, timedOut} {
		var header struct{ Schema string }
		if err := json.Unmarshal([]byte(output), &header); err != nil || header.Schema != receipt {
			t.Fatalf("receipt stdout changed: %s", output)
		}
	}
	if code, _, diag := runForTest([]string{"run", "--timings"}, root); code != ExitInvalidInvocation ||
		strings.Contains(diag, `"`+report.Schema+`"`) {
		t.Fatalf("run --timings: %d %s", code, diag)
	}
}
