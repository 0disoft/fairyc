package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type lifetimeCase struct {
	Name, Source, Trace, Problem string
	Value, Trap                  int
	Rejected                     bool
}

func save(path string, v any) {
	b, e := json.MarshalIndent(v, "", "  ")
	check(e)
	check(os.WriteFile(path, append(b, '\n'), 0644))
}
func read(path string) []byte { b, e := os.ReadFile(path); check(e); return b }
func observed(code string) string {
	const signature = "void fy_fn_1(int32_t fy_l_1){\n"
	require(strings.Count(code, signature) == 1, "expected one mark function")
	return "#define FY_CANDIDATE_NO_MAIN\n#include <stdio.h>\n#include <inttypes.h>\n" + strings.Replace(code, signature, signature+"    (void)fputc((unsigned char)fy_l_1,stdout);(void)fflush(stdout);\n", 1) + `int main(void){int32_t (*volatile entry)(void)=fy_candidate_entry;int32_t result=entry();fprintf(stderr,"fairyc-candidate-result/v1:%" PRId32 "\n",result);return 0;}
`
}
func lifetime(root, dest, runner string, images []string, binaries, sources []object, data []byte, unit int) {
	var cases []lifetimeCase
	check(json.Unmarshal(data, &cases))
	dir := filepath.Dir(dest)
	if unit == 151 {
		dir = filepath.Join(root, "../../.cache/candidate-result-pairs")
		check(os.MkdirAll(dir, 0755))
	}
	path := func(name string) string { return filepath.Join(dir, name) }
	rows, fixtures, jobs, units := []object{}, []object{}, []object{}, []object{}
	native := []object{}
	passed := false
	var lock struct{ Packages json.RawMessage }
	lockFile := filepath.Join(root, "fairy.lock")
	check(json.Unmarshal(read(lockFile), &lock))
	for _, item := range sources {
		item["path"] = filepath.Join("examples/lexer_candidate", item["path"].(string))
	}
	exe, e := os.Executable()
	check(e)
	defer func() {
		save(dest, object{"schema": "fairyc.resource-lifetime-native/v1", "unit": unit, "passed": passed, "images": binaries, "nativeRunner": object{"path": runner, "sha256": hash(runner)}, "fixtures": fixtures, "units": units, "cli": rows, "native": native, "sources": sources, "observer": object{"path": exe, "sha256": hash(exe)}, "lock": object{"sha256": hash(lockFile), "packages": lock.Packages}})
	}()
	run := func(args []string, code, timeout int) (string, string) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = root
		var diag bytes.Buffer
		cmd.Stderr = &diag
		b, err := cmd.Output()
		if cmd.ProcessState == nil {
			check(err)
		}
		out, stderr := strings.ReplaceAll(string(b), "\r\n", "\n"), strings.ReplaceAll(diag.String(), "\r\n", "\n")
		row := object{"argv": args, "cwd": root, "exit": cmd.ProcessState.ExitCode(), "stdout": out, "stderr": stderr}
		rows = append(rows, row)
		save(path("raw.json"), rows)
		require(row["exit"] == code, row)
		return out, stderr
	}
	expected := map[string]lifetimeCase{}
	for _, tc := range cases {
		file := path(tc.Name + ".fy")
		source := []byte("module main;fn void mark(i32 n){}" + tc.Source)
		check(os.WriteFile(file, source, 0600))
		digest := hash(file)
		fixture := object{"name": tc.Name, "inputHex": fmt.Sprintf("%x", source), "sha256": digest}
		fixtures = append(fixtures, fixture)
		if tc.Rejected {
			fixture["rejectedAt"] = "MIR/C"
			for _, image := range images {
				for _, mode := range []string{"--mir-file", "--c-file"} {
					out, err := run([]string{image, mode, file}, 2, 120)
					require(out == "" && err != "" && strings.Contains(err, tc.Problem), tc.Name)
				}
			}
			continue
		}
		expected[tc.Name] = tc
		fixture["expectedTrace"] = tc.Trace
		fixture["expectedValue"] = tc.Value
		fixture["expectedTrap"] = tc.Trap
		var code string
		for _, image := range images {
			for _, mode := range []string{"--check-types-file", "--hir-file", "--mir-file", "--c-file"} {
				out, err := run([]string{image, mode, file}, 0, 120)
				require(out != "" && err == "", tc.Name)
				if mode == "--c-file" {
					require(code == "" || out == code, tc.Name)
					code = out
				}
			}
			require(hash(file) == digest, file)
		}
		plain, probe := path(tc.Name+".c"), path(tc.Name+".observed.c")
		check(os.WriteFile(plain, []byte(code), 0600))
		check(os.WriteFile(probe, []byte(observed(code)), 0600))
		jobs = append(jobs, object{"name": tc.Name, "source": probe, "observe": tc.Trap == 0})
		units = append(units, object{"name": tc.Name, "emittedSHA256": hash(plain), "observedSHA256": hash(probe)})
	}
	request, report := path("native-request.json"), path("native.json")
	save(request, object{"schema": "fairyc.candidate-c-native-request/v1", "output": path("native"), "jobs": jobs})
	run([]string{runner, request, report}, 0, 300)
	check(json.Unmarshal(read(report), &native))
	require(len(native) == 2*len(jobs), "incomplete observations")
	seen := map[string]int{}
	for _, row := range native {
		name := row["name"].(string)
		tc, ok := expected[name]
		seen[name]++
		require(ok && seen[name] <= 2 && (row["error"] == nil || row["error"] == "") && row["trap"] == float64(tc.Trap) && row["stdout"] == tc.Trace, row)
		if tc.Trap == 0 {
			require(row["exit"] == float64(0) && row["value"] == float64(tc.Value), row)
		}
	}
	passed = true
	fmt.Printf("PASS unit %d: %d fixtures, %d native runs\n", unit, len(fixtures), len(native))
}
