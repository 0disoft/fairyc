package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestV412Trace(t *testing.T) {
	source := "use worker as w\n/* 🧭 */ export tick() -> i32 { return w.dispatch() }\n"
	root := executionProject(t, "frame.update", source)
	writeWorkspaceFile(t, root, "src/worker.fy", "@effects(wait)\nexport dispatch() -> i32 { return 42 }\n")
	query := func(cmd string) map[string]any {
		code, out, msg := runForTest(strings.Fields(cmd), root)
		var r map[string]any
		if code != ExitSourceDiagnostics || json.Unmarshal([]byte(out), &r) != nil {
			t.Fatal(cmd, code, out, msg)
		}
		return r
	}
	old := query("effects --json")
	full := query("effects --json --trace")
	if old["schema"] != "fairyc.execution/v1" || old["diagnostics"] != nil || full["schema"] != "fairyc.execution/v2" || !reflect.DeepEqual(old["functions"], full["functions"]) {
		t.Fatal(old, full)
	}
	diag := full["diagnostics"].([]any)[0].(map[string]any)
	if diag["message"] != "execution contract frame.update: wait via $p1::main::tick -> $p1::worker::dispatch" {
		t.Fatal(diag)
	}
	delete(diag, "message")
	if !reflect.DeepEqual(full["diagnostics"], query("check --json")["diagnostics"]) {
		t.Fatal(full)
	}
	related := diag["related"].([]any)
	if len(related) != 2 || related[0].(map[string]any)["role"] != "execution-call" || related[1].(map[string]any)["location"].(map[string]any)["path"] != "src/worker.fy" {
		t.Fatal(related)
	}
	for _, cmd := range []string{"fix --preview", "fix --preview --all"} {
		code, out, msg := runForTest(strings.Fields(cmd), root)
		var result struct {
			Code  string
			Edits []previewEdit
		}
		if code != ExitSuccess || json.Unmarshal([]byte(out), &result) != nil || result.Code != "E7103" || result.Edits == nil || len(result.Edits) != 0 {
			t.Fatal(code, out, msg)
		}
	}
	for _, cmd := range []string{"effects --trace", "effects --json --trace --trace"} {
		if code, _, _ := runForTest(strings.Fields(cmd), root); code != ExitInvalidInvocation {
			t.Fatal(cmd, code)
		}
	}
}
