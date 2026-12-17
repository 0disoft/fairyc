// Command genericoracle executes the real Go planner tests through an isolated overlay.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type spec struct{ file, env, test string }

var specs = map[string]spec{
	"concrete-types":      {"concrete_type", "CONCRETE_TYPE", "ConcreteType"},
	"source-dependencies": {"source_dependency", "SOURCE_DEPENDENCY", "SourceDependency"},
	"source-requests":     {"source_root", "SOURCE_ROOT", "SourceRoot"},
	"source-plan":         {"source_plan", "SOURCE_PLAN", "SourcePlan"},
	"source-plan-input":   {"source_plan_input", "SOURCE_PLAN_INPUT", "SourcePlanInput"},
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func digest(b []byte) string  { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func read(path string) []byte { b, e := os.ReadFile(path); check(e); return b }
func main() {
	if len(os.Args) != 2 {
		panic("expected concrete-types, source-dependencies, source-requests, source-plan or source-plan-input")
	}
	name := os.Args[1]
	s, ok := specs[name]
	if !ok {
		panic("unknown generic oracle")
	}
	root, e := os.Getwd()
	check(e)
	dir := filepath.Join(root, ".cache", "generic-"+name+"-20261013")
	check(os.MkdirAll(dir, 0755))
	write := func(leaf string, b []byte) string {
		path := filepath.Join(dir, leaf)
		check(os.WriteFile(path, b, 0644))
		return path
	}
	data := read("tools/verify-candidate-generic-" + name + ".go")
	source, ok := bytes.CutPrefix(data, []byte("//go:build ignore\n\n"))
	if !ok {
		panic("invalid oracle build constraint")
	}
	target := filepath.Join(root, "internal/genericsource/candidate_"+s.file+"_oracle_test.go")
	overlay, e := json.Marshal(map[string]any{"Replace": map[string]string{target: write("oracle_test.go", source)}})
	check(e)
	args := []string{"go", "test", "-overlay", write("overlay.json", overlay), "./internal/genericsource", "-run", "^TestCandidate" + s.test + "Oracle$", "-count=1", "-v"}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	prefix := "FAIRYC_" + s.env
	outKey, digestKey := "_OUTPUT", "toolSHA256"
	if name == "source-dependencies" {
		outKey = "_ORACLE_ROOT"
		digestKey = "oracleSHA256"
	}
	cmd.Env = append(os.Environ(), prefix+"_REPO="+root, prefix+outKey+"="+dir)
	var out, diag bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &diag
	err := cmd.Run()
	write("go.stdout", out.Bytes())
	write("go.stderr", diag.Bytes())
	if err != nil || !strings.Contains(out.String(), "--- PASS: TestCandidate"+s.test+"Oracle ") {
		panic(fmt.Sprintf("%v %s %s", err, out.String(), diag.String()))
	}
	var report map[string]any
	check(json.Unmarshal(read(filepath.Join(dir, "oracle.json")), &report))
	report["command"] = args
	report["exit"] = 0
	report[digestKey] = digest(data)
	report["fixtureSHA256"] = digest(read(filepath.Join(dir, "oracle.bin")))
	b, e := json.MarshalIndent(report, "", "  ")
	check(e)
	write("oracle.json", append(b, '\n'))
	fmt.Println(string(b))
}
