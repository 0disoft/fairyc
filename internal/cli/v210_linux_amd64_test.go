package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
	"github.com/0disoft/fairyc/internal/parallel"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

func TestV210ParallelProtocol(t *testing.T) {
	data, err := os.ReadFile("../../examples/parallel/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	_, w := sourceV25(t, string(data), target.X8664LinuxGNU)
	const limit = 4 << 20
	encoded, err := mircodec.Encode(w.program, limit)
	if err != nil || !bytes.Contains(encoded, []byte(mircodec.ParallelMIRVersion)) {
		t.Fatal(err)
	}
	if _, err := mircodec.Decode(bytes.Replace(encoded, []byte(mircodec.ParallelMIRVersion), []byte("fairyc-mir-parallel/1"), 1), limit); err == nil {
		t.Fatal("accepted old wire version")
	}
	p, err := mircodec.Decode(encoded, limit)
	if err != nil {
		t.Fatal(err)
	}
	var calls, atoms []*parallel.Job
	for _, f := range p.Functions {
		for _, b := range f.Blocks {
			if j := b.Terminator.Parallel; j != nil {
				calls = append(calls, j)
			}
			for _, op := range b.Operations {
				if j := op.Parallel; j != nil {
					atoms = append(atoms, j)
				}
			}
		}
	}
	if len(calls) != 6 || len(atoms) != 2 {
		t.Fatal(len(calls), len(atoms))
	}
	mutate := func(j *parallel.Job, fn func(*parallel.Job)) {
		t.Helper()
		old := *j
		fn(j)
		if len(mir.Verify(p)) == 0 {
			t.Fatalf("accepted invalid job %+v", j)
		}
		*j = old
	}
	mutate(calls[0], func(j *parallel.Job) { j.Position.Begin = false })
	mutate(calls[1], func(j *parallel.Job) { j.Position.Scope++ })
	mutate(calls[2], func(j *parallel.Job) { j.Capture = parallel.View })
	mutate(calls[5], func(j *parallel.Job) { j.Position.Join = false })
	mutate(atoms[0], func(j *parallel.Job) { j.Position.Scope = calls[0].Position.Scope })
	mutate(atoms[1], func(j *parallel.Job) { j.Position.Join = false })
}

func TestV210Capabilities(t *testing.T) {
	root := "../../examples/parallel"
	for _, id := range []string{"x86_64-linux-gnu", "riscv64-linux-gnu", "riscv64-none-elf", "x86_64-none-elf", "x86_64-windows-msvc"} {
		var report struct {
			SchemaVersion string
			Targets       []struct {
				ID       target.ID
				Features map[backend.Kind]map[backend.Feature]backend.Support
			}
		}
		out := llvmCLI(t, root, "capabilities --target "+id)
		if json.Unmarshal([]byte(out), &report) != nil || report.SchemaVersion != "fairyc.capabilities/v2" || len(report.Targets) != 1 || string(report.Targets[0].ID) != id {
			t.Fatal(out)
		}
		row := report.Targets[0]
		resources := row.Features[backend.Native][backend.Resources]
		if row.ID == target.RISCV64NoneELF && resources != (backend.Support{Status: "partial", Reason: "single-usize-board-handle"}) {
			t.Fatal(out)
		}
		if row.Features[backend.C][backend.Parallel].Available() != strings.Contains(id, "linux") || resources.Available() != (strings.Contains(id, "linux") || row.ID == target.RISCV64NoneELF) || row.Features[backend.Native][backend.Enums].Available() != strings.Contains(id, "linux") || row.Features[backend.Interpreter][backend.Atomic].Available() {
			t.Fatal(out)
		}
	}
	for _, k := range []string{"native", "interpreter", "c"} {
		args := []string{"check", "--backend", k}
		before, _, _ := runForTest(args, root)
		code, out, diag := runForTest(append(args, "--report"), root)
		var report struct{ Status, Detail string }
		if code != before || diag != "" || json.Unmarshal([]byte(out), &report) != nil || (report.Status == "ok") != (k == "c") || k != "c" && !strings.Contains(report.Detail, "parallel") {
			t.Fatal(code, out, diag)
		}
	}
	for _, bad := range []string{"capabilities --target missing", "capabilities --json --json", "check --backend c --report --report", "fix --preview --all --all"} {
		if code, _, _ := runForTest(strings.Fields(bad), root); code != ExitInvalidInvocation {
			t.Fatal(bad, code)
		}
	}
}

func TestV210IndependentPreview(t *testing.T) {
	root, _ := llvmProject(t)
	body := "read(n: view i32) {}\nmain() -> i32 {\n n := 1\n read(n)\n read(n)\n return 0\n}\n"
	writeV26(t, root, "src/main.fy", body)
	out := llvmCLI(t, root, "fix --preview --all")
	var r struct {
		SchemaVersion string
		Edits         []previewEdit
	}
	if json.Unmarshal([]byte(out), &r) != nil || r.SchemaVersion != "fairyc.fix-preview/v2" || len(r.Edits) != 2 {
		t.Fatal(out)
	}
	after, err := os.ReadFile(filepath.Join(root, "src/main.fy"))
	if err != nil || string(after) != body {
		t.Fatal("wrote source")
	}
	last := len(body)
	for _, e := range r.Edits {
		at := e.Location.StartByte
		if at >= last || e.Location.EndByte != at || e.Insert != "view " || e.Code != "E1006" || e.SHA256 != fmt.Sprintf("%x", sha256.Sum256(after)) {
			t.Fatal(out)
		}
		body = body[:at] + e.Insert + body[at:]
		last = at
	}
	writeV26(t, root, "src/main.fy", body)
	llvmCLI(t, root, "check")
}

func TestV210ParallelCache(t *testing.T) {
	root, _ := llvmProject(t)
	data, err := os.ReadFile("../../examples/parallel/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	writeV26(t, root, "src/main.fy", string(data))
	llvmCLI(t, root, "lock")
	llvmCLI(t, root, "check --locked --cache")
	w, _, err := loadWorkspaceWithLock(root, true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := workspacecompiler.Prepare(w)
	if err != nil {
		t.Fatal(err)
	}
	r, ok := checkWorkspaceFromCache(p)
	if !ok || !r.Compiler.Verified || r.Cache.Hits != 1 {
		t.Fatalf("expected verified cache hit: %+v", r.Cache)
	}
	jobs := 0
	for _, f := range r.Compiler.MIR.Functions {
		for _, b := range f.Blocks {
			if b.Terminator.Parallel != nil {
				jobs++
			}
			for _, op := range b.Operations {
				if mir.IsAtomicJob(op) {
					jobs++
				}
			}
		}
	}
	if jobs != 8 {
		t.Fatal("lost jobs in cached program", jobs)
	}
}
