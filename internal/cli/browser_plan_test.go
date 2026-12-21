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

const browserPlanCommand = "experimental build-lib --target wasm32-unknown-emscripten --cc emcc --plan "

func TestV320BrowserPlan(t *testing.T) {
	for _, tc := range []struct{ profile, example, flag, fn, loader, schema string }{
		{"scalar", "browser_scalar", "", "add", "scalar", "fairyc.browser-library/v1"},
		{"frames", "browser_frames", "--frame-buffer", "step", "frames", "fairyc.browser-frames/v1"},
		{"cells", "brownie_cells", "--abi5-cells", "add_bits", "scalar+cells", "fairyc.browser-library/v1"},
		{"runtime", "brownie_runtime", "--abi5-runtime", "width", "scalar+cells", "fairyc.browser-abi5-runtime/v1"},
		{"f32-bits", "f32_storage", "--f32-bits", "sample", "scalar", "fairyc.browser-library/v1"},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			root := boundaryProject(t, "v3")
			src, err := os.ReadFile(filepath.Join("../../examples", tc.example, "src/main.fy"))
			if err != nil {
				t.Fatal(err)
			}
			putBoundary(t, root, string(src))
			t.Setenv("PATH", t.TempDir())
			symbol := "fairy_" + tc.fn
			args := strings.Fields(browserPlanCommand + tc.flag + " --export main::" + tc.fn + "=" + symbol)
			for _, release := range []bool{false, true} {
				opt := "-O1"
				if release {
					opt = "-O2"
					args = append(args, "--release", "--output", "build/test.zip")
				}
				code, out, msg := runForTest(args, root)
				if code != ExitSuccess || msg != "" {
					t.Fatal(code, out, msg)
				}
				var p cdriver.BrowserPlan
				if err := json.Unmarshal([]byte(out), &p); err != nil {
					t.Fatal(err)
				}
				if p.Schema != "fairyc.browser-plan/v1" || p.Profile != tc.profile || p.RecordSchema != tc.schema || p.Loader != tc.loader || p.Target != "wasm32-unknown-emscripten" || p.Compiler != "emcc" || p.Emcc != "3.1.69" || p.Verifier != "node" {
					t.Fatal(out)
				}
				files := []string{"fairyc_exports.h", "fairyc.wasm", "exports.c", "fairyc.mjs", "build.json"}
				if tc.profile == "runtime" {
					files = append(files, "abi5_runtime.c")
				}
				limit, growth := 16<<20, "0"
				exports := []string{symbol}
				if tc.profile == "frames" {
					limit, growth = 32<<20, "1"
					for _, name := range []string{"version", "capacity", "init", "offset", "bytes", "generation", "tick", "shutdown"} {
						exports = append(exports, "fairy_frame_"+name)
					}
				}
				if p.MemoryBytes != 16<<20 || p.StackBytes != 1<<20 || p.MaximumMemoryBytes != limit || !slices.Equal(p.Files, files) || !slices.Equal(p.Exports, exports) {
					t.Fatal(out)
				}
				if !slices.Contains(p.Arguments, opt) || !slices.Contains(p.Arguments, "-sALLOW_MEMORY_GROWTH="+growth) || !slices.Contains(p.Arguments, "-sEXPORTED_FUNCTIONS=_"+strings.Join(exports, ",_")) || slices.Contains(p.Arguments, "abi5_runtime.c") != (tc.profile == "runtime") {
					t.Fatal(out)
				}
				if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
					t.Fatalf("plan touched build directory: %v", err)
				}
			}
		})
	}
}

func TestV320PlanRejectsInvalidBuilds(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "export size() -> usize { return 1 }\n")
	t.Setenv("PATH", t.TempDir())
	const export = " --export main::size=fairy_size"
	for _, tc := range []struct {
		args   string
		code   int
		reason string
	}{
		{browserPlanCommand + export, ExitBuildFailure, "fixed-width"},
		{browserPlanCommand + export + " --frame-buffer", ExitBuildFailure, "fairy_step"},
		{browserPlanCommand + export + " --abi5-runtime --frame-buffer", ExitInvalidInvocation, "cannot combine"},
		{browserPlanCommand + export + " --abi-records", ExitInvalidInvocation, "scalar"},
		{browserPlanCommand + export + " --plan", ExitInvalidInvocation, "more than once"},
		{browserPlanCommand + export + " --output ../bad.zip", ExitInvalidInvocation, "portable"},
		{"build-lib --plan" + export, ExitInvalidInvocation, "--plan"},
		{"experimental build-lib --target aarch64-linux-gnu --cc gcc --plan" + export, ExitInvalidInvocation, "wasm32"},
		{strings.Replace(browserPlanCommand, "--plan", "", 1) + export, ExitInvalidInvocation, "--output"},
	} {
		if code, out, msg := runForTest(strings.Fields(tc.args), root); code != tc.code || out != "" || !strings.Contains(msg, tc.reason) {
			t.Errorf("%s: %d %q %q", tc.args, code, out, msg)
		}
	}
}

func TestV327CacheRequiresBrowserBuild(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	for _, command := range []string{browserPlanCommand, "experimental build-lib --target aarch64-linux-gnu --cc gcc ", "build-lib "} {
		code, out, diag := runForTest(strings.Fields(command+"--cache --output build/lib.zip --export main::add=fairy_add"), root)
		if code != ExitInvalidInvocation || out != "" || !strings.Contains(diag, "--cache") {
			t.Error(command, code, out, diag)
		}
	}
}
