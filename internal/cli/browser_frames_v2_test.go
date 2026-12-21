package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestV331FramePlan(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "export step(x: i32, d: i32) -> i32 { return x + d }\nexport other(x: i32, d: i32) -> i32 { return x - d }\n")
	t.Setenv("PATH", t.TempDir())
	const cmd = browserPlanCommand + "--frame-buffer-v2 --export main::step=fairy_step"
	for _, flags := range []string{"", " --release --bindings --output build/frames.zip"} {
		code, out, msg := runForTest(strings.Fields(cmd+flags), root)
		var p cdriver.BrowserPlan
		if code != ExitSuccess || msg != "" || json.Unmarshal([]byte(out), &p) != nil || p.Schema != "fairyc.browser-plan/v2" || p.Profile != "frames-v2" || p.Loader != p.Profile || p.RecordSchema != "fairyc.browser-frames/v2" || strings.Contains(out, `"planOnly"`) {
			t.Fatal(code, out, msg)
		}
		want := cdriver.FrameLayout{ByteOrder: "little", Scalar: "i32", RecordBytes: 16, RecordFields: [4]string{"x", "y", "width", "height"}, InputBytesPerRecord: 8, DeltaFields: [2]string{"dx", "dy"}, AbsoluteFields: [2]string{"x", "y"}, MaxRecords: 65536, BufferBytes: 2621440}
		if p.FrameLayout == nil || *p.FrameLayout != want || p.MemoryBytes != 16<<20 || p.MaximumMemoryBytes != 32<<20 || p.StackBytes != 1<<20 {
			t.Fatal(out)
		}
		if !slices.Contains(p.Exports, "fairy_frame_tick_batch") || !slices.Contains(p.Exports, "fairy_frame_apply_positions") || slices.Contains(p.Exports, "fairy_frame_tick") || !slices.Contains(p.Arguments, "-sEXPORTED_FUNCTIONS=_"+strings.Join(p.Exports, ",_")) || slices.Contains(p.Files, "bindings.json") != (flags != "") {
			t.Fatal(out)
		}
	}
	for _, flags := range []string{"--bindings", "--cache", "--bindings --cache"} {
		args := strings.Replace(cmd, "--plan", flags+" --output build/test.zip", 1)
		if code, out, msg := runForTest(strings.Fields(args), root); code != ExitBuildFailure || out != "" || !strings.Contains(msg, "emcc") {
			t.Fatal(flags, code, out, msg)
		}
	}
	for _, flag := range []string{"--frame-buffer", "--abi5-cells", "--abi5-runtime", "--f32-bits", "--cache", "--abi-records"} {
		if code, out, msg := runForTest(strings.Fields(cmd+" "+flag), root); code != ExitInvalidInvocation || out != "" || msg == "" {
			t.Fatal(flag, code, out, msg)
		}
	}
	for _, tc := range []struct{ args, want string }{
		{strings.Replace(cmd, "fairy_step", "fairy_wrong", 1), "requires one wasm32 export named fairy_step"},
		{cmd + " --export main::other=fairy_other", "requires one wasm32 export named fairy_step"},
	} {
		if code, out, msg := runForTest(strings.Fields(tc.args), root); code == 0 || out != "" || !strings.Contains(msg, tc.want) {
			t.Fatal(tc.args, code, out, msg)
		}
	}
	putBoundary(t, root, "export step(x: i64, d: i64) -> i64 { return x + d }\nexport other(x: i32, d: i32) -> i32 { return x - d }\n")
	if code, out, msg := runForTest(strings.Fields(cmd), root); code != ExitBuildFailure || out != "" || !strings.Contains(msg, "(i32, i32) -> i32") {
		t.Fatal(code, out, msg)
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatal("plan wrote build output", err)
	}
}
