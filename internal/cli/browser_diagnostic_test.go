package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestV339BrowserDiagnostics(t *testing.T) {
	root := boundaryProject(t, "v3")
	t.Setenv("PATH", t.TempDir())
	putBoundary(t, root, `export step(x: i32, d: i32) -> i32 { return x + d }
export wide(x: i64, d: i32) -> i32 { return d }
export unary(x: i32) -> i32 { return x }
export result(x: i32, d: i32) -> i64 { return 1 }
`)
	const prefix = browserPlanCommand + "--frame-buffer-v2 --export "
	const good = "main::step=fairy_step"
	const opt = " --diagnostics-json"
	for _, tc := range []struct {
		args, code, actual, expected string
		exit                         int
	}{
		{"main::wide=fairy_step", "FRAME_SIGNATURE", "(i64, i32) -> i32", "(i32, i32) -> i32", 6},
		{"main::unary=fairy_step", "FRAME_SIGNATURE", "(i32) -> i32", "(i32, i32) -> i32", 6},
		{"main::result=fairy_step", "FRAME_SIGNATURE", "(i32, i32) -> i64", "(i32, i32) -> i32", 6},
		{"main::step=fairy_bad", "FRAME_EXPORT", "fairy_bad", "fairy_step", 6},
		{"main::step=bad", "FRAME_EXPORT", "bad", "fairy_step", 6},
		{"main::absent=fairy_step", "MISSING_EXPORT", "main::absent", "module::function", 6},
		{"main::step", "EXPORT_FORMAT", "main::step", "module::function=C_symbol", 2},
		{good + " --frame-buffer", "PROFILE_CONFLICT", "--frame-buffer --frame-buffer-v2", "one browser profile", 2},
		{good + " --json", "INVALID_INVOCATION", "", "", 2},
		{good + opt, "INVALID_INVOCATION", "", "", 2},
	} {
		args := prefix + tc.args
		status, out, msg := runForTest(strings.Fields(args+opt), root)
		var d browserDiagnostic
		if status != tc.exit || out != "" || json.Unmarshal([]byte(msg), &d) != nil || d.Schema != "fairyc.browser-diagnostic/v1" || d.ExitCode != tc.exit || d.Code != tc.code || (d.Actual != nil && *d.Actual != tc.actual) || (d.Actual == nil && tc.expected != "") || d.Expected != tc.expected || d.Hint == "" || d.Message == "" || strings.Contains(d.Message, "Usage:") || strings.Count(msg, "\n") != 1 {
			t.Errorf("%s: %d %q %.500s", args, status, out, msg)
		}
	}
	for _, extra := range []string{"", " --bindings --frame-contract"} {
		args := prefix + good + extra
		code, plain, err := runForTest(strings.Fields(args), root)
		status, report, msg := runForTest(strings.Fields(args+opt), root)
		if code != 0 || status != 0 || plain != report || err != "" || msg != "" || !json.Valid([]byte(report)) {
			t.Fatal(status, msg, err)
		}
	}
	args := strings.Replace(prefix, "--plan", "--output build/real.zip", 1) + good + opt
	code, out, msg := runForTest(strings.Fields(args), root)
	var d browserDiagnostic
	if code != ExitBuildFailure || out != "" || json.Unmarshal([]byte(msg), &d) != nil || d.Code != "BUILD_FAILURE" || !strings.Contains(d.Message, "emcc") {
		t.Fatal(code, out, msg)
	}
}
