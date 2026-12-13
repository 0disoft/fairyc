package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStableBuildTimingsStream(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native lock requires Linux AMD64 GCC")
	}
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	prepareNativeProfile(t, root, "--release")
	args := []string{"build", "--release", "--locked", "--json"}
	code, plainOut, diag := runForTest(args, root)
	if code != ExitSuccess || diag != "" {
		t.Fatalf("build: %d %s", code, diag)
	}
	// Exercise the tool timings on a real relink, even with a warm final cache.
	if err := os.Remove(filepath.Join(root, "build", "app")); err != nil {
		t.Fatal(err)
	}
	code, timedOut, diag := runForTest(append(args, "--timings"), root)
	var report nativeBuildTimingsReport
	if code != ExitSuccess || json.Unmarshal([]byte(diag), &report) != nil ||
		report.Schema != "fairyc.native-build-timings/v1" || report.ElapsedNS <= 0 || report.Failure != nil ||
		(report.Steps["compile"].Calls == 0 && report.Objects["partition"]["hit"] == 0) || report.Steps["link"].Calls+report.Steps["compile/link"].Calls == 0 {
		t.Fatalf("timed build: %d, output %q, report %q", code, timedOut, diag)
	}
	const receipt = "fairyc.workspace-build-receipt/v2"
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
