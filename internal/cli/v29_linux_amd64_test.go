package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV29Parallel(t *testing.T) {
	root, _ := llvmProject(t)
	data, err := os.ReadFile("../../examples/parallel/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	writeV26(t, root, "src/main.fy", body)
	llvmCLI(t, root, "check --backend c")
	for _, id := range targetsV25() {
		llvmCLI(t, root, "build --backend c --release --target "+string(id))
		runNativeV26(t, root, id, 0)
	}
	for _, backend := range []string{"native", "interpreter"} {
		if c, _, msg := runForTest([]string{"check", "--backend", backend}, root); c == 0 || !strings.Contains(msg, "parallel") {
			t.Fatal(backend, c, msg)
		}
	}
	for from, to := range map[string]string{"edit right": "edit left", "move packet": "packet", "spawn verify(view right)": "spawn increment(edit left)", "assert(left == 42)": "process(move packet)", "spawn increment(edit right)": "return 0"} {
		writeV26(t, root, "src/main.fy", strings.Replace(body, from, to, 1))
		if c, _, msg := runForTest([]string{"check"}, root); c == 0 || c == ExitInternalFailure {
			t.Fatal(from, c, msg)
		}
	}
}

func TestV29Assistance(t *testing.T) {
	parent := t.TempDir()
	llvmCLI(t, parent, "new demo --uid example.demo")
	root := filepath.Join(parent, "demo")
	m, err := os.ReadFile(filepath.Join(root, "fairy.toml"))
	if err != nil || !strings.Contains(string(m), "fairyc-language/23") {
		t.Fatal(err, string(m))
	}
	caps := llvmCLI(t, parent, "capabilities --json")
	if !json.Valid([]byte(caps)) || !strings.Contains(caps, `"parallelC":true`) || !strings.Contains(caps, "riscv64-linux-gnu") {
		t.Fatal(caps)
	}
	root, _ = llvmProject(t)
	for call, want := range map[string]string{"verify(left)": "view ", "verify(view left": ")", "verify(other)": ""} {
		body := "verify(value: view i32) {}\nmain() -> i32 {\n var left := 1\n " + call + "\n return 0\n}\n"
		writeV26(t, root, "src/main.fy", body)
		report := llvmCLI(t, root, "fix --preview")
		var r struct {
			Edits []struct {
				Location checkJSONLocation
				Insert   string
			}
		}
		if err := json.Unmarshal([]byte(report), &r); err != nil {
			t.Fatal(err)
		}
		after, err := os.ReadFile(filepath.Join(root, "src/main.fy"))
		if err != nil || string(after) != body {
			t.Fatal("preview changed source")
		}
		if want == "" {
			if len(r.Edits) != 0 {
				t.Fatal(report)
			}
			continue
		}
		if len(r.Edits) != 1 || r.Edits[0].Insert != want {
			t.Fatal(report)
		}
		e := r.Edits[0]
		at := e.Location.StartByte
		if e.Location.Path != "src/main.fy" || e.Location.EndByte != at {
			t.Fatal(report)
		}
		writeV26(t, root, e.Location.Path, body[:at]+e.Insert+body[at:])
		llvmCLI(t, root, "check")
	}
}

func TestV29JobLimit(t *testing.T) {
	root, _ := llvmProject(t)
	for _, jobs := range []int{0, 64, 65} {
		body := "read(n: view i32) {}\nmain() -> i32 {\n n := 1\n parallel {\n" + strings.Repeat(" spawn read(view n)\n", jobs) + " }\n return 0\n}\n"
		writeV26(t, root, "src/main.fy", body)
		code, _, msg := runForTest([]string{"check"}, root)
		if jobs == 64 && code != ExitSuccess || jobs != 64 && code != ExitSourceDiagnostics {
			t.Fatal(jobs, code, msg)
		}
	}
}

func TestV29Examples(t *testing.T) {
	for _, name := range []string{"sqlite_resource", "sqlite_index", "file_search"} {
		root := filepath.Join("..", "..", "examples", name, "language22")
		llvmCLI(t, root, "check --locked")
		llvmCLI(t, root, "fmt --check --workspace")
	}
}

func TestV29LanguageGuide(t *testing.T) {
	for _, name := range []string{"rv64_memory", "hardware", "native_backend"} {
		root := filepath.Join("..", "..", "examples", name)
		llvmCLI(t, root, "check")
		llvmCLI(t, root, "fmt --check --workspace")
	}
	data, err := os.ReadFile("../../docs/language/0019-parallel.md")
	if err != nil {
		t.Fatal(err)
	}
	snippets := strings.Split(string(data), "```fairyc\n")
	if len(snippets) == 1 {
		t.Fatal("missing language example")
	}
	root, _ := llvmProject(t)
	for _, snippet := range snippets[1:] {
		body, _, ok := strings.Cut(snippet, "\n```")
		if !ok {
			t.Fatal("missing closing fence")
		}
		writeV26(t, root, "src/main.fy", body+"\n")
		llvmCLI(t, root, "build --backend c")
		runV25(t, 0, filepath.Join(root, "build/native-backend"))
	}
}

func TestV29OwnershipReport(t *testing.T) {
	root, _ := llvmProject(t)
	data, err := os.ReadFile("../../examples/parallel/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	writeV26(t, root, "src/main.fy", strings.Replace(string(data), "assert(left == 42)", "process(move packet)", 1))
	code, out, diag := runForTest([]string{"check", "--json"}, root)
	var report checkJSONReport
	if code != ExitSourceDiagnostics || json.Unmarshal([]byte(out), &report) != nil || len(report.Diagnostics) != 1 {
		t.Fatal(code, out, diag)
	}
	d := report.Diagnostics[0]
	if d.Code != "E1101" || d.Location == nil || len(d.Related) != 2 || d.Related[0].Role != "declaration" || d.Related[1].Role != "move" || d.Related[1].Location == nil || d.Related[1].Location.StartByte >= d.Location.StartByte {
		t.Fatal(out)
	}
	if preview := llvmCLI(t, root, "fix --preview"); !strings.Contains(preview, `"edits":[]`) {
		t.Fatal(preview)
	}
}
