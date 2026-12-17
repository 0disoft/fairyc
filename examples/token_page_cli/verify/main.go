// Command verify checks the public CLI against a recursive expression evaluator.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed cases.json
var cases []byte

type object = map[string]any
type example struct {
	Name, File string
	Args       []string
	Data       []byte
	Want       []any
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
func abs(p string) string  { path, e := filepath.Abs(p); check(e); return path }
func save(path string, v any) {
	b, e := json.MarshalIndent(v, "", "  ")
	check(e)
	check(os.WriteFile(path, append(b, '\n'), 0644))
}
func fixtures() []example {
	var tests []example
	check(json.Unmarshal(cases, &tests))
	for _, tc := range tests {
		label := ""
		if tc.File != "" {
			label = "@FILE@"
		}
		got := oracle(tc.Args, label, string(tc.Data))
		require(got == (result{int(tc.Want[0].(float64)), tc.Want[1].(string), tc.Want[2].(string)}), tc.Name+" oracle mismatch")
	}
	return tests
}
func main() {
	compiler := flag.String("compiler", "", "compiler path")
	receipt := flag.String("receipt", "", "evidence file")
	flag.Parse()
	require(*compiler != "", "need --compiler")
	*compiler = abs(*compiler)
	root := abs(".")
	build := abs("build")
	check(os.MkdirAll(build, 0755))
	dir, e := os.MkdirTemp(build, "file-input-")
	check(e)
	defer os.RemoveAll(dir)
	var rows []object
	run := func(name string, args ...string) result {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, e := cmd.Output()
		if cmd.ProcessState == nil {
			check(e)
		}
		require(utf8.Valid(b) && utf8.Valid(stderr.Bytes()), name)
		r := result{cmd.ProcessState.ExitCode(), strings.ReplaceAll(string(b), "\r\n", "\n"), strings.ReplaceAll(stderr.String(), "\r\n", "\n")}
		rows = append(rows, object{"case": name, "argv": args, "cwd": root, "exit": r.code, "stdout": r.out, "stderr": r.err})
		return r
	}
	cli := func(name string, args ...string) {
		r := run(name, append([]string{*compiler}, args...)...)
		require(r.code == 0, r)
		if args[0] == "test" {
			var report struct{ Count, Passed, Failed int }
			check(json.Unmarshal([]byte(r.out), &report))
			require(report.Count == 4 && report.Passed == 4 && report.Failed == 0, r)
		}
	}
	for _, a := range [][]string{{"--version"}, {"check"}, {"check", "--locked"}, {"test", "--json", "--locked"}} {
		cli("compiler "+strings.Join(a, " "), a...)
	}
	common := rows
	var profiles []object
	tests := fixtures()
	fileCount := 0
	for i, tc := range tests {
		if tc.File != "" {
			fileCount++
			p := filepath.Join(dir, tc.File)
			check(os.WriteFile(p, tc.Data, 0600))
			arg := p
			if tc.File == "한글 계산.calc" {
				arg, e = filepath.Rel(root, p)
				check(e)
			}
			tests[i].File = p
			tests[i].Args = []string{"--eval-file", arg}
		}
	}
	sample := "samples/program.calc"
	tests = append(tests, example{Name: "file-sample", File: abs(sample), Args: []string{"--eval-file", sample}, Data: read(sample)})
	for _, v := range [][2]string{{"file-not-found", filepath.Join(dir, "missing.calc")}, {"file-directory", dir}, {"file-empty-path", ""}, {"file-path-overflow", strings.Repeat("a", 4096)}} {
		tests = append(tests, example{Name: v[0], Args: []string{"--eval-file", v[1]}})
	}
	fileCount += 5
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	for _, profile := range []string{"dev", "release"} {
		rows = nil
		var flags []string
		if profile == "release" {
			flags = []string{"--release"}
		}
		cli("build", append(append([]string{"build"}, flags...), "--locked")...)
		cli("native source tests", append(append([]string{"test", "--json", "--native"}, flags...), "--locked")...)
		image := filepath.Join(build, "token-page-cli"+ext)
		digest := sha(image)
		for _, tc := range tests {
			var want result
			var before string
			if tc.File != "" {
				before = sha(tc.File)
				want = oracle(tc.Args, tc.Args[1], string(tc.Data))
			} else if len(tc.Args) == 2 && tc.Args[0] == "--eval-file" {
				want = result{2, "", "error: input file read failed\n"}
				if len(tc.Args[1]) > 4095 {
					want.err = "error: file path limit (4095 UTF-8 bytes)\n"
				}
			} else {
				want = oracle(tc.Args, "", "")
			}
			got := run(tc.Name, append([]string{image}, tc.Args...)...)
			require(got == want, fmt.Sprintf("%s %s: got %v want %v", profile, tc.Name, got, want))
			if tc.File != "" {
				after := sha(tc.File)
				require(before == after, tc.Name)
				rows[len(rows)-1]["input"] = object{"path": tc.File, "bytes": len(tc.Data), "beforeSHA256": before, "afterSHA256": after}
			}
		}
		record := object{"profile": profile, "imageSHA256": digest, "cases": len(tests), "fileCases": fileCount, "passed": true}
		if *receipt != "" {
			dest := filepath.Dir(abs(*receipt))
			check(os.MkdirAll(dest, 0755))
			saved := filepath.Join(dest, profile+ext)
			check(os.WriteFile(saved, read(image), 0755))
			check(os.Chmod(saved, 0755))
			log := strings.TrimSuffix(abs(*receipt), filepath.Ext(*receipt)) + "." + profile + ".json"
			save(log, object{"profile": profile, "runs": rows})
			record["raw"] = log
			record["rawSHA256"] = sha(log)
			record["imagePath"] = saved
		}
		profiles = append(profiles, record)
	}
	if *receipt != "" {
		paths := []string{"fairy.toml", "fairy.lock", "verify/cases.json", "verify/main.go", "verify/oracle.go"}
		for _, pat := range []string{"src/*.fy", "tests/*.fy", "samples/*.calc"} {
			list, e := filepath.Glob(pat)
			check(e)
			paths = append(paths, list...)
		}
		var sources []object
		for _, p := range paths {
			sources = append(sources, object{"path": p, "sha256": sha(p)})
		}
		save(*receipt, object{"schema": "fairyc.token-page-cli-verification/v1", "cwd": root, "compiler": object{"path": *compiler, "sha256": sha(*compiler)}, "common": common, "profiles": profiles, "sources": sources, "executions": 2 * len(tests)})
	}
	fmt.Printf("PASS: %d cases per profile; %d native executions\n", len(tests), 2*len(tests))
}
