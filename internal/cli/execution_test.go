package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func executionProject(t *testing.T, profile, source string) string {
	t.Helper()
	root := boundaryProject(t, "v4")
	putBoundary(t, root, source)
	if profile != "" {
		path := filepath.Join(root, "fairy.toml")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(data, []byte("\n[execution]\n\"main::tick\" = \""+profile+"\"\n")...), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestV4Execution(t *testing.T) {
	const chain = `@effects(alloc)
reserve() -> i32 { return 1 }
helper() -> i32 { return reserve() }
export tick() -> i32 { return helper() }
`
	const cleanup = `@effects(alloc)
release() { assert(true) }
@effects(alloc)
resource Token {
    id: i32
    drop { release() }
}
helper() -> i32 {
    t := Token { id: 7 }
    return t.id
}
export tick() -> i32 { return helper() }
`
	const device = `@effects(device)
export tick() -> i32 {
    var x: u32 = 0
    unsafe {
        p := edit x as *u32
        mem.volatile_write@[u32](p, 7)
    }
    return 1
}
`
	for _, tc := range []struct{ name, profile, src, forbidden, witness string }{
		{"pure", "frame.update", "export tick() -> i32 { return 1 }", "", ""},
		{"helper", "frame.update", chain, "alloc", "::reserve"},
		{"cleanup", "frame.update", cleanup, "alloc", "$drop$Token"},
		{"public", "", chain, "alloc", "::helper"},
		{"declared", "", strings.Replace(chain, "export tick", "@effects(alloc)\nexport tick", 1), "", ""},
		{"wait", "frame.update", strings.ReplaceAll(chain, "alloc", "wait"), "wait", "::helper"},
		{"ffi", "frame.update", "extern C other() -> i32\nexport tick() -> i32 {return unsafe {other()}}", "unknown", "::tick"},
		{"irq-cycle", "kernel.irq", "export tick() -> i32 { return tick() }", "recursion", "::tick"},
		{"irq-float", "kernel.irq", "export tick(x: f32) -> f32 { return x }", "fp-or-vector", "::tick"},
		{"irq-device", "kernel.irq", device, "", ""},
		{"update-device", "frame.update", strings.TrimPrefix(device, "@effects(device)\n"), "device", "::tick"},
		{"submit", "frame.submit", "@effects(submit)\nexport tick() -> i32 { return 0 }", "", ""},
		{"update-submit", "frame.update", "@effects(submit)\nexport tick() -> i32 { return 0 }", "submit", "::tick"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := executionProject(t, tc.profile, tc.src)
			code, out, msg := runForTest([]string{"effects", "--json"}, root)
			var r struct {
				Schema    string
				Accepted  bool
				Functions []mir.ExecutionSummary
			}
			if err := json.Unmarshal([]byte(out), &r); err != nil || r.Schema != "fairyc.execution/v1" || r.Accepted != (tc.forbidden == "") || (code == 0) != r.Accepted {
				t.Fatal(code, out, msg, err)
			}
			found := false
			for _, f := range r.Functions {
				if strings.HasSuffix(f.Function, "::tick") {
					found = true
					if string(f.Forbidden) != tc.forbidden || !strings.Contains(strings.Join(f.Path, " "), tc.witness) {
						t.Fatal(out)
					}
				}
			}
			if !found {
				t.Fatal(out)
			}
			if code, _, msg := runForTest([]string{"check"}, root); (code == 0) != r.Accepted || !strings.Contains(msg, tc.forbidden) {
				t.Fatal(code, msg)
			}
		})
	}
}

func TestV4ExecutionMIR(t *testing.T) {
	root := executionProject(t, "frame.update", "export tick(x: f32) -> f32 {return x}")
	w, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := workspacecompiler.Check(w)
	if err != nil || !r.Verified {
		t.Fatal(err, r.Semantic.Unsupported)
	}
	data, err := mircodec.Encode(r.MIR, 1<<20)
	if err != nil || !strings.Contains(string(data), "fairyc-mir-execution/1") {
		t.Fatal(err)
	}
	p, err := mircodec.Decode(data, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Functions) != 1 || p.Functions[0].Execution != "frame.update" {
		t.Fatal(p.Functions)
	}
	p.Functions[0].Execution = "kernel.irq"
	if failures := mir.Verify(p); len(failures) == 0 || failures[0].Code != mir.CodeEffectAuthority {
		t.Fatal(failures)
	}
}

func TestV4Migration(t *testing.T) {
	root := boundaryProject(t, "v3")
	src := "export answer() -> i32 { return 77 }\n"
	putBoundary(t, root, src)
	manifest := filepath.Join(root, "fairy.toml")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"migrate", "--from", "3", "--to", "4"}
	code, out, msg := runForTest(append(args, "--check", "--json"), root)
	var plan migrationPlan
	if code != ExitFormattingDifference || json.Unmarshal([]byte(out), &plan) != nil || !plan.Ready || plan.From != 3 || plan.To != 4 || plan.Status != "equal" {
		t.Fatal(code, out, msg)
	}
	if data, err := os.ReadFile(manifest); err != nil || string(data) != string(before) {
		t.Fatal("preview modified manifest", err)
	}
	if code, out, msg := runForTest(append(args, "--write"), root); code != 0 {
		t.Fatal(code, out, msg)
	}
	if data, err := os.ReadFile(filepath.Join(root, ".fairyc-v3-backup", "fairy.toml")); err != nil || string(data) != string(before) {
		t.Fatal("backup", err)
	}
	if code, out, msg := runForTest([]string{"check", "--locked", "--cache"}, root); code != 0 {
		t.Fatal(code, out, msg)
	}
}

func TestV4Guardrails(t *testing.T) {
	for _, tt := range []struct{ name, profile, text, want string }{
		{"entry typo", "frame.update", "export some() -> i32 {return 0}", "execution entry"},
		{"profile typo", "frame.udpate", "export tick() -> i32 {return 0}", "unknown execution profile"},
		{"private entry", "frame.update", "tick() -> i32 {return 0}", "execution entry"},
		{"v3 ownership", "", indirectFFI, "unchecked"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := executionProject(t, tt.profile, tt.text)
			code, out, msg := runForTest([]string{"check"}, root)
			if code == 0 || !strings.Contains(msg, tt.want) {
				t.Fatal(code, out, msg)
			}
		})
	}
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "@effects(alloc)\nexport tick() -> i32 {return 1}\n")
	if c, out, msg := runForTest([]string{"check"}, root); c == 0 || !strings.Contains(msg, "E7101") {
		t.Fatal(c, out, msg)
	}
}

func TestV4CostsAcrossCacheAndBackend(t *testing.T) {
	root := executionProject(t, "frame.update", "helper() -> i32 {return 1}\nexport tick() -> i32 {return helper()}\n")
	for _, cmd := range []string{"lock", "check --locked --cache", "check --target wasm32-unknown-emscripten"} {
		if code, out, msg := runForTest(strings.Fields(cmd), root); code != 0 {
			t.Fatal(cmd, code, out, msg)
		}
	}
	putBoundary(t, root, "@effects(wait)\nhelper() -> i32 {return 1}\nexport tick() -> i32 {return helper()}\n")
	if code, _, msg := runForTest([]string{"check", "--locked", "--cache"}, root); code != ExitPackageFailure || !strings.Contains(msg, "stale") {
		t.Fatal(code, msg)
	}
	if code, out, msg := runForTest([]string{"lock"}, root); code != 0 {
		t.Fatal(code, out, msg)
	}
	for _, cmd := range []string{"check --locked --cache", "check --target wasm32-unknown-emscripten", "check --json", "build"} {
		if code, out, msg := runForTest(strings.Fields(cmd), root); code == 0 || !strings.Contains(out+msg, "E7103") {
			t.Fatal(cmd, code, out, msg)
		}
	}
}

func TestV4SDKDropAndLegacyIsolation(t *testing.T) {
	const src = `use std.bytes as bytes
helper() -> usize {
    b := bytes.empty()
    return bytes.len(view b)
}
export tick() -> usize { return helper() }
`
	root := executionProject(t, "frame.update", src)
	code, out, msg := runForTest([]string{"check", "--json"}, root)
	if code != ExitSourceDiagnostics || !strings.Contains(out, `"code":"E7103"`) {
		t.Fatal(code, out, msg)
	}
	code, out, msg = runForTest([]string{"effects", "--json"}, root)
	if code != ExitSourceDiagnostics || !strings.Contains(out, `"forbidden":"alloc"`) || !strings.Contains(out, "$drop$Buffer") || !strings.Contains(out, "buffer_drop_raw") {
		t.Fatal(code, out, msg)
	}
	old := boundaryProject(t, "v3")
	putBoundary(t, old, src)
	if code, out, msg := runForTest([]string{"check"}, old); code != 0 {
		t.Fatal(code, out, msg)
	}
	original, err := os.ReadFile(filepath.Join(old, "fairy.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if code, out, msg := runForTest(strings.Fields("migrate --from 3 --to 4 --write"), old); code == 0 || !strings.Contains(msg, "E7103") {
		t.Fatal(code, out, msg)
	}
	data, err := os.ReadFile(filepath.Join(old, "fairy.toml"))
	if err != nil || string(data) != string(original) {
		t.Fatal("blocked migration changed manifest", err)
	}
}
