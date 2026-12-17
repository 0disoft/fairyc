// Command sdkcheck exercises candidate compilers and the native observation runner.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/0disoft/fairyc/examples/lexer_candidate/internal/nativechecks"
	"github.com/0disoft/fairyc/internal/cdriver"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type object = map[string]any
type fixture struct {
	Name, Body, Diagnostic string
	Trap, Value            int
	Streams                [3]string
}
type config struct {
	Suite, SDK, Preamble, Prefix, Suffix string
	Dependencies, Runtime                []string
	Includes                             bool
	Cases                                []fixture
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
func read(path string) []byte { b, e := os.ReadFile(path); check(e); return b }
func save(path string, v any) {
	b, e := json.MarshalIndent(v, "", "  ")
	check(e)
	check(os.WriteFile(path, append(b, '\n'), 0644))
}
func absolute(s string) string { p, e := filepath.Abs(s); check(e); return p }
func relative(s string) string {
	p, e := filepath.Rel(absolute("."), s)
	check(e)
	return filepath.ToSlash(p)
}
func identity(p string) object {
	return object{"path": absolute(p), "sha256": fmt.Sprintf("%x", sha256.Sum256(read(p)))}
}
func identities(paths []string) []object {
	out := []object{}
	for _, p := range paths {
		out = append(out, identity(p))
	}
	return out
}

type session struct {
	dir, runner    string
	images, inputs []string
	rows, jobs     []object
	expected       map[string]fixture
	capacity       bool
}

func (s *session) write(name, body string) string {
	p := filepath.Join(s.dir, name)
	check(os.WriteFile(p, []byte(body), 0644))
	s.inputs = append(s.inputs, p)
	return p
}
func invoke(limit int, args ...string) object {
	return invokeEnv(limit, nil, args...)
}
func invokeEnv(limit int, env []string, args ...string) object {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(limit)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = append(os.Environ(), env...)
	cdriver.ConfigureCommandCancellation(cmd)
	var diag bytes.Buffer
	cmd.Stderr = &diag
	out, err := cmd.Output()
	if cmd.ProcessState == nil {
		check(err)
	}
	row := object{"argv": args, "cwd": absolute("."), "exit": cmd.ProcessState.ExitCode(), "stdout": strings.ReplaceAll(string(out), "\r\n", "\n"), "stderr": strings.ReplaceAll(diag.String(), "\r\n", "\n")}
	row["seconds"] = time.Since(start).Seconds()
	if ctx.Err() != nil {
		row["timedOut"] = true
		row["timeoutSeconds"] = limit
	}
	return row
}
func (s *session) run(args ...string) object {
	r := invoke(240, args...)
	s.rows = append(s.rows, r)
	require(r["timedOut"] == nil, r)
	return r
}
func (s *session) reject(image, mode, input, diagnostic string) {
	r := s.run(image, mode, input)
	require(r["exit"] == 2 && r["stdout"] == "" && strings.Contains(r["stderr"].(string), diagnostic), r)
}
func (s *session) emit(image, manifest, name, foreign string, tc fixture) {
	r := s.run(image, "--c-modules-file", manifest)
	require(r["exit"] == 0 && r["stdout"] != "" && r["stderr"] == "", r)
	body := r["stdout"].(string)
	file := s.write(name+".c", body)
	r["generatedC"] = identity(file)
	r["stdoutBytes"] = len(body)
	r["stdout"] = ""
	s.jobs = append(s.jobs, object{"name": name, "source": file, "observe": false, "foreignSource": foreign, "stdin": tc.Streams[0], "expectedStderr": tc.Streams[2]})
	s.expected[name] = tc
}
func (s *session) native() []object {
	request := filepath.Join(s.dir, "native-request.json")
	report := filepath.Join(s.dir, "native.json")
	save(request, object{"schema": "fairyc.candidate-c-native-request/v1", "output": filepath.Join(s.dir, "native"), "jobs": s.jobs})
	s.inputs = append(s.inputs, request)
	r := s.run(s.runner, request, report)
	require(r["exit"] == 0 && r["stderr"] == "", r)
	var rows []object
	check(json.Unmarshal(read(report), &rows))
	check(nativechecks.Matrix(s.jobs, rows))
	for _, row := range rows {
		name := row["name"].(string)
		tc, ok := s.expected[name]
		require(ok && (row["error"] == nil || row["error"] == "") && row["trap"] == float64(tc.Trap) && (tc.Trap != 0 || row["value"] == float64(tc.Value)) && row["stdout"] == tc.Streams[1] && row["stderr"] == tc.Streams[2], row)
	}
	return rows
}
func (s *session) files(c *config, details object) {
	require(!strings.ContainsAny(filepath.ToSlash(s.dir), "\"\r\n"), "unsupported path")
	s.write("overflow.fy", strings.Repeat("A", 65537))
	_, err := os.Stat(filepath.Join(s.dir, "missing.fy"))
	require(os.IsNotExist(err), "stale missing input")
	if c.Suite == "file-source" {
		s.write("정상.fy", "module main;\nfn i32 main(){return 7;}\n")
		s.write("empty.fy", "")
		s.write("boundary.fy", "A"+strings.Repeat("Z", 65535))
		return
	}
	s.write("정상.fy", "module main;\r\n/// doc\r\nfn i32 main(){let ref str s=\"한\\n\";return 7;}\n")
	s.write("malformed.fy", `module main;"unterminated`)
	ref := absolute(".cache/candidate-fs/candidate-loader-dev.exe")
	details["reference"] = identity(ref)
	var refs []object
	tc := fixture{Name: "token-file-cases", Body: "@effects(filesystem,console) fn i32 main(){", Value: 7}
	for _, key := range []string{"valid", "malformed", "overflow", "missing"} {
		name := key
		if key == "valid" {
			name = "정상"
		}
		file := filepath.Join(s.dir, name+".fy")
		p := filepath.ToSlash(file)
		row := invoke(30, ref, "--tokens-file", p)
		require(row["timedOut"] == nil, row)
		refs = append(refs, object{"name": key, "path": file, "exit": row["exit"], "stdout": row["stdout"], "stderr": row["stderr"]})
		tc.Body += fmt.Sprintf(`assert(tokens::run(b"%s")==%d);`, p, row["exit"])
		tc.Streams[1] += row["stdout"].(string)
		tc.Streams[2] += row["stderr"].(string)
	}
	tc.Body += "return 7;}"
	details["referenceCases"] = refs
	c.Cases = []fixture{tc, {Name: "unused-invalid-user", Body: tc.Body + "fn i32 unused_invalid(){return true;}", Diagnostic: "phase 5 code 1"}, {Name: "private-sdk-target", Body: "import std::bytes as b;fn i32 main(){return b::signed_decimal_digit(1) as i32;}", Diagnostic: "phase 3 code 6"}, {Name: "missing-file-effect", Body: `fn i32 main(){return tokens::run(b"` + filepath.ToSlash(filepath.Join(s.dir, "정상.fy")) + `");}`, Diagnostic: "code 7102"}}
}
func (s *session) sdk(c config, report object) {
	details := object{}
	report["caseContext"] = details
	if c.Suite == "file-tokens" || c.Suite == "file-source" {
		s.files(&c, details)
	}
	var parts []string
	paths := []string{}
	for _, name := range c.Runtime {
		p := absolute("internal/cstdlib/" + name)
		paths = append(paths, p)
		part := strings.ReplaceAll(string(read(p)), "\r\n", "\n")
		if c.Includes {
			part = fmt.Sprintf("// SHA256 %s\n#include \"%s\"", identity(p)["sha256"], filepath.ToSlash(p))
		}
		parts = append(parts, part)
	}
	report["runtime"] = identities(paths)
	report["sdk"] = identity(c.SDK)
	report["dependencies"] = identities(c.Dependencies)
	foreign := s.write("runtime.c", c.Prefix+strings.Join(parts, "\n")+c.Suffix)
	for _, tc := range c.Cases {
		source := s.write(tc.Name+".fy", c.Preamble+strings.ReplaceAll(tc.Body, "@ROOT@", filepath.ToSlash(absolute("."))))
		paths := append([]string{relative(source), c.SDK}, c.Dependencies...)
		if tc.Name == "provider-first-fields" {
			slices.Reverse(paths)
		}
		manifest := s.write(tc.Name+".txt", strings.Join(paths, "\n")+"\n")
		for i, image := range s.images {
			if tc.Diagnostic != "" {
				s.reject(image, "--c-modules-file", manifest, tc.Diagnostic)
			} else {
				s.emit(image, manifest, fmt.Sprintf("%s-%d", tc.Name, i), foreign, tc)
			}
		}
	}
}
func main() {
	require(len(os.Args) > 1 && filepath.Base(os.Args[1]) == os.Args[1], "expected suite name")
	s := session{capacity: os.Args[1] == "program_capacity", expected: map[string]fixture{}, rows: []object{}}
	var receipt string
	for a := os.Args[2:]; len(a) > 0; {
		switch a[0] {
		case "--images":
			a = a[1:]
			for len(a) > 0 && !strings.HasPrefix(a[0], "--") {
				s.images = append(s.images, absolute(a[0]))
				a = a[1:]
			}
		case "--native-runner":
			s.runner = absolute(a[1])
			a = a[2:]
		case "--receipt":
			receipt = absolute(a[1])
			a = a[2:]
		default:
			panic(a[0])
		}
	}
	if os.Args[1] == "scanner_corpus" {
		require(len(s.images) > 0 && receipt != "", "expected --images FILE... --receipt FILE")
		s.scannerCorpus(receipt)
		return
	}
	require(len(s.images) > 0 && receipt != "" && s.runner != "", "expected --images FILE... --native-runner FILE --receipt FILE")
	check(os.MkdirAll(filepath.Dir(receipt), 0755))
	const base = "examples/lexer_candidate/"
	sources, e := filepath.Glob(base + "src/*.fy")
	check(e)
	require(len(sources) > 0, "run from repository root")
	report := object{"schema": "fairyc.candidate-sdk-vector-native/v1", "passed": false, "images": identities(s.images), "runner": identity(s.runner), "observer": identity(base + "sdkcheck/main.go"), "sources": identities(sources), "lock": identity(base + "fairy.lock"), "native": []object{}, "linuxValidated": false}
	defer func() {
		report["executions"] = s.rows
		if s.capacity {
			report["inputs"] = identities(s.inputs)
		}
		save(receipt, report)
	}()
	if s.capacity {
		report["schema"] = "fairyc.candidate-program-capacity/v1"
		report["observer"] = identity(base + "sdkcheck/capacity.go")
		s.dir = absolute(".cache/candidate-scanner/capacity")
		check(os.MkdirAll(s.dir, 0755))
		s.wide()
	} else {
		path := base + "sdkcheck/cases/" + os.Args[1] + ".json"
		report["caseObserver"] = identity(path)
		var c config
		check(json.Unmarshal(read(path), &c))
		require(filepath.IsLocal(c.Suite) && filepath.Base(c.Suite) == c.Suite, "invalid suite")
		s.dir = absolute(".cache/candidate-tagged/" + c.Suite)
		check(os.MkdirAll(s.dir, 0755))
		s.sdk(c, report)
	}
	native := s.native()
	report["native"] = native
	report["passed"] = true
	fmt.Printf("PASS %s: %d native runs\n", os.Args[1], len(native))
}
