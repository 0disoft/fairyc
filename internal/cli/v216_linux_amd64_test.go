package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV216Inspect(t *testing.T) {
	root, _ := llvmProject(t)
	for _, id := range targetsV25() {
		var rows []struct {
			Symbol, Assembly, Target                  string
			Registers                                 []string
			FunctionLine, InstructionCount, CodeBytes int
			StackBytes                                *int
			Release                                   bool
		}
		out := llvmCLI(t, root, "inspect src/main.fy --function fib --asm --registers --release --cost --vectorization --target "+string(id))
		if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 {
			t.Fatal(err, out)
		}
		r := rows[0]
		if !strings.HasPrefix(r.Assembly, r.Symbol+":") || strings.Contains(r.Assembly, "main:") || !strings.Contains(r.Assembly, ".size") || r.Target != string(id) || !r.Release || r.FunctionLine != 11 || len(r.Registers) == 0 || r.InstructionCount <= 0 || r.CodeBytes == 0 || r.StackBytes == nil {
			t.Fatal(out)
		}
	}
	for _, cmd := range []string{"inspect --registers", "inspect --asm", "inspect --cost", "inspect --vectorization"} {
		out := llvmCLI(t, root, cmd)
		for _, name := range []string{"registers", "assembly", "vectorizationDetails"} {
			flag := map[string]string{"registers": "--registers", "assembly": "--asm", "vectorizationDetails": "--vectorization"}[name]
			if strings.Contains(out, "\""+name+"\"") != strings.HasSuffix(cmd, flag) {
				t.Fatal(cmd, out)
			}
		}
	}
	for _, bad := range []string{"inspect --asm --asm", "inspect --asm --ir", "emit --asm --registers", "build --backend native --registers", "inspect --registers --function absent"} {
		if code, out, _ := runForTest(strings.Fields(bad), root); code != ExitInvalidInvocation || out != "" {
			t.Fatal(bad, code, out)
		}
	}
}

func TestV216Benchmark(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"fairy.toml", "fairy.linux.json", "measure.c", "src/main.fy"} {
		data, err := os.ReadFile(filepath.Join("../../tools/benchmarks/native", file))
		if err != nil {
			t.Fatal(err)
		}
		writeWorkspaceFile(t, root, file, string(data))
	}
	llvmCLI(t, root, "fmt --check --workspace")
	for _, backend := range []string{"c", "native"} {
		llvmCLI(t, root, "build --release --backend "+backend)
		out, err := exec.CommandContext(t.Context(), filepath.Join(root, "build/native-bench")).CombinedOutput()
		if err != nil {
			t.Fatal(backend, err, string(out))
		}
		rows := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(rows) != 7 {
			t.Fatal(rows)
		}
		for i, line := range rows {
			var id, n, ns int
			if _, err := fmt.Sscan(line, &id, &n, &ns); err != nil || id != i || n != 262144 || ns <= 0 {
				t.Fatal(line, err)
			}
		}
	}
}
