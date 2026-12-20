package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestV35BrowserDiscovery(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	id := string(target.Wasm32Emscripten)
	code, out, msg := runForTest([]string{"experimental", "target-spec", id}, root)
	var s target.Spec
	if code != 0 || msg != "" || json.Unmarshal([]byte(out), &s) != nil || s.ID != target.Wasm32Emscripten || target.Validate(s) != nil {
		t.Fatal(code, out, msg)
	}
	for _, cmd := range []string{"targets", "capabilities --json", "capabilities --features --json"} {
		if c, result, msg := runForTest(strings.Fields(cmd), root); c != 0 || strings.Contains(result, id) {
			t.Fatal(cmd, c, msg)
		}
	}
	code, out, msg = runForTest([]string{"capabilities", "--target", id, "--json"}, root)
	var r struct {
		Targets []struct {
			ID                                string
			C, Native, Interpreter, ParallelC bool
			Admission                         target.Admission
			Features                          map[backend.Kind]map[backend.Feature]backend.Support
		}
	}
	if code != 0 || msg != "" || json.Unmarshal([]byte(out), &r) != nil || len(r.Targets) != 1 {
		t.Fatal(code, out, msg)
	}
	row := r.Targets[0]
	if row.ID != id || row.C || row.Native || row.Interpreter || row.ParallelC || !row.Admission.LinkLibrary || row.Admission.Tool != "emcc" || row.Admission != target.Operations(s.ID, target.Host{}) || len(row.Features) != 3 {
		t.Fatal(row)
	}
	for _, features := range row.Features {
		for _, f := range features {
			if f.Available() {
				t.Fatal(f)
			}
		}
	}
	for _, k := range []backend.Kind{backend.C, backend.Native, backend.Interpreter} {
		if backend.Supports(k, s.ID) || backend.Check(mir.Program{}, k, s.ID) == nil {
			t.Fatal("backend admitted", k)
		}
	}
	if _, ok := cdriver.CABIArchiveName(s.ID, "app"); ok {
		t.Fatal("library admitted")
	}
}

func TestV35BrowserBackendsBlockedBeforeWorkspace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	id := string(target.Wasm32Emscripten)
	for _, cmd := range []string{"build", "build --plan", "build --backend c", "build --backend native", "build --backend auto", "check --json", "check --backend c", "check --backend interpreter", "run", "emit --ir", "inspect", "doctor", "experimental build-workspace", "experimental run-workspace", "experimental build-target", "experimental check-workspace-cache", "experimental run-target"} {
		args := append(strings.Fields(cmd), "--target", id)
		code, out, msg := runForTest(args, root)
		if code != ExitInvalidInvocation || out != "" || !strings.Contains(msg, "standalone emission") || !strings.Contains(msg, "emcc") || !strings.Contains(msg, id) {
			t.Fatal(cmd, code, out, msg)
		}
	}
	if targetRestriction([]string{"run", "--", "--target", id}) != "" {
		t.Fatal("intercepted application argument")
	}
	w, err := workspaceloader.Load(boundaryProject(t, "v3"))
	if err != nil {
		t.Fatal(err)
	}
	if result, err := workspacecompiler.CheckForTarget(w, target.Wasm32Emscripten); err != nil || !result.Verified || result.MIR.USize().Bits != 32 {
		t.Fatal(err)
	}
}
