package training

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/cpu"
)

func TestTraining(t *testing.T) {
	compiler := os.Getenv("FAIRYC")
	if compiler == "" {
		compiler = filepath.Join(t.TempDir(), "fairyc")
		if out, e := exec.Command("go", "build", "-o", compiler, "../../../../cmd/fairyc").CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, out)
		}
	}
	root := t.TempDir()
	if e := os.CopyFS(root, os.DirFS("../../../../examples/native_backend")); e != nil {
		t.Fatal(e)
	}
	write := func(path, data string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(root, path), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	read := func(path string) string {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(root, path))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	run := func(want string, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, compiler, append([]string{"profile"}, args...)...)
		cmd.Dir = root
		b, e := cmd.CombinedOutput()
		if (e != nil) != (want != "") || !strings.Contains(string(b), want) {
			t.Fatalf("%v: %v %s", args, e, b)
		}
	}
	const plan = `{"program":"native-backend", "runs":[[]],"exitCodes":[42],"dependencies":["settings.txt"]}`
	write("settings.txt", "original")
	write("plan.json", plan)
	source := read("src/main.fy")
	write("src/main.fy", `
use std.process as process
use std.bytes as bytes

@effects(filesystem)
main() -> i32 {
    var path: [128]u8 = [0 repeat 128]
    n: usize = switch (process.arg(0, edit path)) {
        case .ok(n) : { n }
        case .err(_) : { return 2 }
    }
    name: view []u8 = view path
    if bytes.equal(name[..n], b"build/native-backend") { return 42 }
    return 17
}
`)
	run("", "train", "--plan", "plan.json")
	run("", "verify")
	var r struct{ EvaluationBaselineNs, EvaluationTrainedNs [][]int64 }
	if e := json.Unmarshal([]byte(read("build/fairyc-profile/report.json")), &r); e != nil || len(r.EvaluationBaselineNs) != 7 || len(r.EvaluationTrainedNs) != 7 {
		t.Fatalf("%v %+v", e, r)
	}
	write("src/main.fy", source)
	run("", "train", "--plan", "plan.json", "--output", "trial")
	verify := func(want string) { t.Helper(); run(want, "verify", "--plan", "plan.json", "--output", "trial") }
	verify("")
	for path, field := range map[string]string{"trial/train.profdata": "profileSHA256", "settings.txt": "sources"} {
		saved := read(path)
		write(path, saved+"changed")
		verify("training inputs changed: " + field)
		write(path, saved)
		verify("")
	}
	for _, path := range []string{"plan.json", "trial/plan.json"} {
		saved := read(path)
		write(path, strings.Replace(plan, "[[]]", `[["changed"]]`, 1))
		verify("training inputs changed: planSHA256")
		write(path, saved)
	}
	write("src/main.fy", source+"// changed input\n")
	verify("training inputs changed: sources")
	t.Run("variants", func(t *testing.T) {
		const key = "$p1::main::pick@avx2"
		write("src/main.fy", `use std.process as process

@cpu(auto)
pick(data: view []u8) -> i32 { return data[0] as i32 }

@effects(filesystem)
main() -> i32 {
    var buf: [128]u8 = [0 repeat 128]
    n: usize = switch (process.arg(1, edit buf)) {
        case .ok(n) : { n }
        case .err(_) : { return 2 }
    }
    data: view []u8 = view buf
    return pick(data[..n])
}
`)
		write("plan.json", `{"program":"native-backend","runs":[["Apple"]],"exitCodes":[65],"evaluationRuns":[["Cherry"]],"evaluationExitCodes":[67],"variantFloors":{"$p1::main::pick@avx2":[32,64]}}`)
		args := []string{"train", "--plan", "plan.json", "--output", "variants"}
		if !cpu.X86.HasAVX2 {
			run("training CPU does not support", args...)
			return
		}
		run("", args...)
		run("", "verify", "--output", "variants")
		var result struct {
			HeldOut                  bool
			VariantMediansNs         map[string]map[int]int64
			EvaluationGeomeanSpeedup float64
		}
		report := read("variants/report.json")
		if err := json.Unmarshal([]byte(report), &result); err != nil || !result.HeldOut || result.VariantMediansNs[key][32] <= 0 || result.VariantMediansNs[key][64] <= 0 || result.EvaluationGeomeanSpeedup <= 0 {
			t.Fatal(err, report)
		}
		var changed map[string]json.RawMessage
		if err := json.Unmarshal([]byte(report), &changed); err != nil {
			t.Fatal(err)
		}
		changed["variantFloors"] = json.RawMessage(`{"$p1::main::pick@avx2":999}`)
		invalid, err := json.Marshal(changed)
		if err != nil {
			t.Fatal(err)
		}
		write("variants/report.json", string(invalid))
		run("variant floor outside training plan", "verify", "--output", "variants")
	})
}
