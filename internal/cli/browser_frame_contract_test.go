package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestV338BrowserFrameContract(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	run := func(root, args string) string {
		t.Helper()
		code, out, msg := runForTest(strings.Fields(args), root)
		if code != ExitSuccess || msg != "" {
			t.Fatal(args, code, out, msg)
		}
		return out
	}
	empty := t.TempDir()
	const query = "capabilities --frame-contract --json"
	data := run(empty, query)
	if run(empty, query+" --target wasm32-unknown-emscripten") != data {
		t.Fatal("target-filter drift")
	}
	var caps struct {
		Schema, Target string
		Profiles       map[string]cdriver.FrameContract
	}
	if err := json.Unmarshal([]byte(data), &caps); err != nil || caps.Schema != "fairyc.frame-capabilities/v1" || caps.Target != "wasm32-unknown-emscripten" || len(caps.Profiles) != 2 {
		t.Fatal(data, err)
	}
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "export step(x: i32, d: i32) -> i32 { return x + d }\n")
	const export = " --export main::step=fairy_step"
	for _, name := range []string{"frames", "frames-v2"} {
		c := caps.Profiles[name]
		if c.MaxRecords != 65536 || c.MinRecords != 1 || c.RecordBytes != 16 || !c.Atomic || len(c.Fields) != 4 || c.RetryFailedTick {
			t.Fatal(c)
		}
		for i, field := range c.Fields {
			if field.Name != []string{"x", "y", "width", "height"}[i] || field.Type != "i32" || field.Offset != 4*i {
				t.Fatal(field)
			}
		}
		for _, extra := range []string{"", " --bindings --release"} {
			args := browserPlanCommand + c.Flag + export + extra
			plain := run(root, args)
			var result struct {
				Schema        string
				Build         json.RawMessage
				FrameContract cdriver.FrameContract
			}
			if err := json.Unmarshal([]byte(run(root, args+" --frame-contract")), &result); err != nil || result.Schema != "fairyc.browser-plan/v3" || string(result.Build) != strings.TrimSpace(plain) || !reflect.DeepEqual(c, result.FrameContract) {
				t.Fatal(args, result, err)
			}
		}
	}
	for _, args := range []string{"capabilities --frame-contract", query + " --matrix", query + " --features", query + " --frame-contract", query + " --target x86_64-linux-gnu", browserPlanCommand + "--frame-contract" + export, browserPlanCommand + "--frame-contract --frame-buffer-v2 --json" + export, strings.Replace(browserPlanCommand, "--plan", "--output build/a.zip", 1) + "--frame-buffer --frame-contract" + export} {
		if code, out, msg := runForTest(strings.Fields(args), root); code != ExitInvalidInvocation || out != "" || msg == "" {
			t.Fatal(args, code, out, msg)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatal("planning wrote output", err)
	}
}
