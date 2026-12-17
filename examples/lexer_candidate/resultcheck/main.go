// Command resultcheck verifies candidate type, HIR, MIR and native tagged-value behavior.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"github.com/0disoft/fairyc/examples/lexer_candidate/internal/nativechecks"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed cases/*.json
var suites embed.FS

type object = map[string]any
type fixture struct {
	Name, Source, Kind string
	Expected           any
}
type config struct {
	Unit   int
	Traces map[string][]int
	Cases  []fixture
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, v any) {
	if !ok {
		panic(fmt.Sprint(v))
	}
}
func read(p string) []byte { b, e := os.ReadFile(p); check(e); return b }
func sha(p string) string  { return fmt.Sprintf("%x", sha256.Sum256(read(p))) }
func abs(p string) string  { a, e := filepath.Abs(p); check(e); return a }
func save(p string, v any) {
	b, e := json.MarshalIndent(v, "", "  ")
	check(e)
	check(os.WriteFile(p, append(b, '\n'), 0644))
}
func identity(p string) object { return object{"path": p, "sha256": sha(p)} }
func load(name string) config {
	b, e := suites.ReadFile("cases/" + name + ".json")
	check(e)
	var c config
	check(json.Unmarshal(b, &c))
	return c
}
func main() {
	require(len(os.Args) > 1, "expected suite --images FILE... --receipt FILE [--native-runner FILE]")
	name := os.Args[1]
	key := name
	switch name {
	case "hir":
		key = "patterns"
	case "array-hir", "array-hir-only":
		key = "tagged-arrays"
	case "option-mir":
		key = "options"
	}
	c := load(key)
	types := key == "types" || key == "patterns" || key == "propagation-types"
	arrayHIR := name == "array-hir" || name == "array-hir-only"
	options := key == "options"
	nativeMode := !types && !arrayHIR && name != "option-mir"
	var images []string
	var receipt, runner string
	for a := os.Args[2:]; len(a) > 0; {
		switch a[0] {
		case "--images":
			a = a[1:]
			for len(a) > 0 && !strings.HasPrefix(a[0], "--") {
				images = append(images, abs(a[0]))
				a = a[1:]
			}
		case "--receipt":
			receipt = abs(a[1])
			a = a[2:]
		case "--native-runner":
			runner = abs(a[1])
			a = a[2:]
		default:
			panic(a[0])
		}
	}
	require(len(images) > 0 && receipt != "" && (!nativeMode || runner != ""), "missing arguments")
	dir := filepath.Dir(receipt)
	check(os.MkdirAll(dir, 0755))
	root := abs("examples/lexer_candidate")
	paths, e := filepath.Glob(filepath.Join(root, "src/*.fy"))
	check(e)
	require(len(paths) > 0, "run from repository root")
	var binaries, sources []object
	for _, image := range images {
		binaries = append(binaries, identity(image))
	}
	for _, p := range paths {
		sources = append(sources, object{"path": filepath.Join("src", filepath.Base(p)), "sha256": sha(p)})
	}
	report := object{"passed": false, "images": binaries, "sources": sources}
	rows, fixtures, jobs := []object{}, []object{}, []object{}
	if types {
		report["schema"] = "fairyc.result-candidate-verification/v1"
		report["phase"] = name
	} else if arrayHIR {
		report["schema"] = "fairyc.tagged-array-hir/v1"
		report["unit"] = 14
		report["part"] = "array-types-hir"
		report["source"] = sources
		delete(report, "sources")
		report["historicalHIRGate"] = name == "array-hir-only"
		report["skipped"] = []string{"Generated composite-array native execution (separate execution runner)", "Linux consolidated batch", "performance", "stage1/stage2", "full repository suite"}
	} else if options {
		report["schema"] = "fairyc.option-candidate-verification/v1"
		report["phase"] = "mir"
		if nativeMode {
			report["phase"] = "native"
		}
		report["native"] = []object{}
	} else {
		report["schema"] = "fairyc.result-candidate-execution/v1"
		report["unit"] = c.Unit
		report["part"] = nil
		report["nativeRunner"] = identity(runner)
		report["native"] = []object{}
		if name == "tagged-fields" {
			report["part"] = "fields"
		} else if name == "tagged-arrays" {
			report["part"] = "arrays-native"
		}
		report["faultInjection"] = nil
		if name == "result" {
			report["faultInjection"] = object{"kind": "test-only C tag and branch corruption in both alternatives", "validFairySource": false, "expectedTrap": 7}
		}
		report["cleanupObservation"] = object{"kind": "test-only observation of actual generated-C mark calls", "expectedTraces": c.Traces}
	}
	defer func() { report["cli"] = rows; report["fixtures"] = fixtures; save(receipt, report) }()
	run := func(args []string, status, seconds int) (string, string) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = root
		var diag bytes.Buffer
		cmd.Stderr = &diag
		raw, e := cmd.Output()
		if cmd.ProcessState == nil {
			check(e)
		}
		out, err := strings.ReplaceAll(string(raw), "\r\n", "\n"), strings.ReplaceAll(diag.String(), "\r\n", "\n")
		row := object{"argv": args, "cwd": root, "exit": cmd.ProcessState.ExitCode(), "stdout": out, "stderr": err}
		rows = append(rows, row)
		require(row["exit"] == status, row)
		return out, err
	}
	wants := map[string]fixture{}
	job := func(tc fixture, code string) {
		p := filepath.Join(dir, tc.Name+".c")
		check(os.WriteFile(p, []byte(code), 0600))
		wants[tc.Name] = tc
		jobs = append(jobs, object{"name": tc.Name, "source": p, "observe": tc.Kind != "trap"})
	}
	for _, tc := range c.Cases {
		path := filepath.Join(dir, tc.Name+".fy")
		source := "module main;" + tc.Source
		check(os.WriteFile(path, []byte(source), 0600))
		digest := sha(path)
		rejected := tc.Kind == "reject"
		status := 0
		if rejected {
			status = 2
		}
		f := object{"name": tc.Name, "sha256": digest, "inputHex": fmt.Sprintf("%x", source)}
		switch {
		case types:
			f["exit"] = status
		case arrayHIR:
			delete(f, "inputHex")
			f["source"] = source
			f["rejected"] = rejected
		case options:
			f["expected"] = tc.Expected
		default:
			f["expected"] = tc.Expected
			f["rejected"] = rejected
		}
		if !options || !rejected {
			fixtures = append(fixtures, f)
		}
		modes := []string{"--check-types-file", "--hir-file", "--mir-file", "--c-file"}
		timeout := 120
		if types {
			timeout = 30
			modes = modes[:1]
			if name == "hir" {
				modes = modes[:2]
			}
		} else if arrayHIR && rejected {
			modes = modes[:2]
		} else if name == "option-mir" {
			modes = modes[:3]
		}
		outputs := map[string]string{}
		for _, image := range images {
			for i, mode := range modes {
				closed := name == "array-hir-only" && i > 1
				want := status
				if closed {
					want = 2
				}
				out, err := run([]string{image, mode, path}, want, timeout)
				if rejected || closed {
					require(out == "" && err != "", tc.Name)
					if rejected && tc.Expected != nil {
						require(strings.Contains(err, tc.Expected.(string)), err)
					}
				} else {
					require(out != "" && err == "", tc.Name)
					if types && i == 0 {
						require(out == "types ok\n", out)
					}
					if types && i == 1 {
						require(strings.HasPrefix(out, "fairyc.enum-payload-hir/v1\n") && strings.Contains(out, "result:"), out)
					}
				}
				if types {
					out += "\x00" + err
				}
				if prior, ok := outputs[mode]; ok {
					require(prior == out, tc.Name+" "+mode)
				}
				outputs[mode] = out
				require(sha(path) == digest, path)
			}
		}
		if rejected || types || arrayHIR {
			continue
		}
		hir, mir, code := outputs["--hir-file"], outputs["--mir-file"], outputs["--c-file"]
		if options {
			require(strings.Contains(mir, "\t1966") && strings.Contains(hir, "option:"), tc.Name)
		} else {
			valid := strings.HasPrefix(mir, "fairyc.enum-payload-mir/v1\n")
			if c.Unit == 14 {
				valid = valid || strings.HasPrefix(mir, "fairyc.enum-mir/v1\n")
			}
			if name == "tagged-arrays" {
				valid = valid || strings.HasPrefix(mir, "fairyc.nominal-mir/v1\n") || strings.HasPrefix(mir, "fairyc.array-mir/v1\n")
			}
			require(valid, tc.Name)
			if c.Unit < 12 {
				require(strings.Contains(mir, "\t2621") && strings.Contains(hir, "result:") && strings.HasPrefix(code, "/* fairyc.candidate-result-c/v1") && strings.Contains(code, "struct fy_r_"), tc.Name)
				if name == "propagation" {
					require(strings.Contains(hir, "\tpropagate\t"), tc.Name)
				}
			} else {
				require(strings.HasPrefix(code, "/* fairyc.candidate-") && (strings.Contains(code, "struct fy_r_") || strings.Contains(code, "struct fy_o_") || name == "tagged-fields" && strings.Contains(code, "struct fy_s_") || name == "tagged-arrays" && strings.Contains(code, "struct fy_a_")), tc.Name)
			}
		}
		if !nativeMode {
			continue
		}
		original := code
		if tc.Kind != "trap" {
			code = wrap(code, c.Traces[tc.Name])
		}
		job(tc, code)
		if options && tc.Name == "some" || !options && (tc.Name == "ok" || tc.Name == "err") {
			key := tc.Name + "-inactive"
			if options {
				key = "none-as-some"
			}
			job(fixture{Name: key, Kind: "trap", Expected: float64(7)}, inactive(original, tc.Name))
		}
	}
	if nativeMode {
		request, results := filepath.Join(dir, "native-request.json"), filepath.Join(dir, "native.json")
		save(request, object{"schema": "fairyc.candidate-c-native-request/v1", "output": filepath.Join(dir, "native"), "jobs": jobs})
		run([]string{runner, request, results}, 0, 300)
		var native []object
		check(json.Unmarshal(read(results), &native))
		report["native"] = native
		check(nativechecks.Matrix(jobs, native))
		for _, r := range native {
			tc := wants[r["name"].(string)]
			require(r["stdout"] == "", r)
			if tc.Kind == "trap" {
				require(r["trap"] == tc.Expected && r["exit"] != float64(0) && r["stderr"] == "", r)
			} else {
				require(r["trap"] == float64(0) && r["exit"] == float64(0) && r["value"] == tc.Expected, r)
				require(strings.ReplaceAll(r["stderr"].(string), "\r\n", "\n") == fmt.Sprintf("fairyc-candidate-result/v1:%.0f\n", tc.Expected), r)
			}
			for _, k := range []string{"image", "source"} {
				require(sha(r[k].(string)) == r[k+"SHA256"], r)
			}
		}
	}
	report["passed"] = true
	fmt.Printf("PASS %s: %d CLI observations\n", name, len(rows))
}
func wrap(code string, trace []int) string {
	header := "#define FY_CANDIDATE_NO_MAIN\n#include <inttypes.h>\n#include <stdio.h>\n"
	main := `int main(void){int32_t (*volatile entry)(void)=fy_candidate_entry;int32_t result=entry();fprintf(stderr,"fairyc-candidate-result/v1:%" PRId32 "\n",result);return 0;}
`
	if trace != nil {
		const signature = "void fy_fn_1(int32_t fy_l_1){"
		require(strings.Count(code, signature) == 1, "missing mark")
		code = strings.Replace(code, signature, signature+"\n    if(fy_trace_count>=8) abort();fy_trace[fy_trace_count++]=fy_l_1;\n", 1)
		header += "#include <stdlib.h>\nstatic int32_t fy_trace[8];static int32_t fy_trace_count;\n"
		checks := fmt.Sprintf("if(fy_trace_count!=%d) return 90;", len(trace))
		for i, n := range trace {
			checks += fmt.Sprintf("if(fy_trace[%d]!=%d) return 91;", i, n)
		}
		main = strings.Replace(main, "fprintf(stderr,", checks+"fprintf(stderr,", 1)
	}
	return header + code + main
}
func inactive(code, name string) string {
	from, to := "0", "1"
	if name == "err" {
		from, to = to, from
	}
	prefix := ".fy_tag="
	if name == "some" {
		prefix = "="
	}
	for _, p := range []string{prefix, ".fy_tag == "} {
		old := p + "UINT32_C(" + from + ")"
		require(strings.Count(code, old) == 1, "tag count")
		code = strings.Replace(code, old, p+"UINT32_C("+to+")", 1)
	}
	return code
}
