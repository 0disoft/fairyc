package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/0disoft/fairyc/internal/nativechecks"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

const probeTool = "tools/candidatecheck/probes.go"

func init() {
	actions["sdk"] = sdkTests
	actions["sdk-module-driver"] = probeBuild
	actions["joined-storage"] = probeBuild
	actions["dispatcher-admission"] = dispatcher
	actions["cli-source-dedup"] = dedup
	actions["type-source-split"] = split
	actions["hir-lower-source-split"] = split
	actions["source-limits"] = limits
	actions["large-arrays"] = limits
}
func glob(pattern string) []string { pp, e := filepath.Glob(pattern); check(e); return pp }
func ids(paths []string) []M {
	r := []M{}
	for _, p := range paths {
		r = append(r, id(abs(p)))
	}
	return r
}
func (o options) targets() []string {
	if len(o.profiles) > 0 {
		return o.profiles
	}
	return profiles()
}
func builtImage(dir string) string {
	p := join(dir, "build/lexer-candidate")
	if _, e := os.Stat(p); e != nil {
		p += ".exe"
	}
	return p
}
func sdkTests(o options) {
	must(len(o.exact) > 0 && o.receipt != "", "expected --exact and --receipt")
	if o.sdkSource == "" {
		o.sdkSource = sdk + "/optional/std/vec.fy"
	}
	if o.input != "" {
		o.inputs = append([]string{o.input}, o.inputs...)
	}
	inputs := ids(o.inputs)
	compiler := abs(o.compiler)
	r := M{"schema": "fairyc.candidate-sdk-native/v1", "passed": false, "compiler": id(compiler), "sdk": id(abs(o.sdkSource)), "inputs": inputs, "sources": ids(glob(project + "/src/*.fy")), "tests": ids(glob(project + "/tests/*.fy")), "lock": id(abs(lock)), "observer": id(abs(probeTool)), "linuxValidated": false}
	tail := []string{abs(o.sdkSource)}
	for _, m := range inputs {
		tail = append(tail, path(m))
	}
	var calls []M
	if o.appendPrior {
		old := load(o.receipt)
		for _, k := range []string{"compiler", "sdk", "inputs", "sources", "tests", "lock"} {
			if old["sdk"] == nil && (k == "sdk" || k == "inputs") {
				continue
			}
			must(same(old[k], r[k]), "changed ", k)
		}
		calls = rows(old["executions"])
		for _, m := range calls {
			passed(m)
			a := stringsOf(m["argv"])
			i := slices.Index(a, "--")
			must(i >= 0 && slices.Equal(a[i+1:], tail), "inputs changed")
		}
	}
	defer func() { r["executions"] = calls; save(o.receipt, r) }()
	for _, p := range o.targets() {
		args := []string{compiler, "test", "--native", "--locked", "--json"}
		for _, n := range o.exact {
			args = append(args, "--exact", n)
		}
		if p == "release" {
			args = append(args, "--release")
		}
		args = append(append(args, "--"), tail...)
		t := max(360, 240*len(o.exact)+90)
		x := process(project, "", t, args)
		calls = append(calls, M{"argv": args, "cwd": abs(project), "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag), "timedOut": x.err == context.DeadlineExceeded, "timeoutSeconds": t})
		r["executions"] = calls
		save(o.receipt, r)
		m := decode(x.clean())
		must(m["status"] == "ok" && number(m, "passed") == len(o.exact) && number(m, "count") == len(o.exact), "native test count")
	}
	r["passed"] = true
}
func probeBuild(o options) {
	must(o.receipt != "" && o.timeout > 0, "receipt and timeout")
	joined := o.mode == "joined-storage"
	compiler := abs(o.compiler)
	r := M{"schema": "fairyc.candidate-sdk-module-driver-build/v1", "passed": false, "compiler": id(compiler), "observer": id(abs(probeTool)), "manifest": id(abs(project + "/fairy.toml")), "scope": "Opt-in SDK compaction API"}
	entry := project + "/probes/sdk_module_driver.fy"
	if joined {
		schemas := map[string]string{"joined_scanner_storage": "cooked-storage", "partitioned_module_join": "module-units", "partitioned_module_bind": "module-unit-bind", "partitioned_module_interfaces": "module-unit-interfaces"}
		if o.probe == "" {
			o.probe = "joined_scanner_storage"
		}
		must(schemas[o.probe] != "", "invalid probe")
		entry = project + "/probes/" + o.probe + ".fy"
		r["schema"] = "fairyc.candidate-" + schemas[o.probe] + "/v1"
		r["probe"] = id(abs(entry))
		r["manifest"] = id(abs(o.manifest))
		r["probeArguments"] = o.probeArgs
		r["scope"] = "Development storage and compacted arena observations"
		m := decode(bytes.TrimPrefix(read(o.testReport), []byte{239, 187, 191}))
		must(m["status"] == "ok" && number(m, "failed") == 0, "test report")
		r["nativeTests"] = m
	} else {
		r["entry"] = id(abs(entry))
	}
	mkdir(o.out)
	dir, e := os.MkdirTemp(o.out, "workspace-")
	check(e)
	defer os.RemoveAll(dir)
	var calls, images, src []M
	defer func() { r["commands"] = calls; r["images"] = images; r["sources"] = src; save(o.receipt, r) }()
	for _, p := range glob(project + "/src/*.fy") {
		if filepath.Base(p) != "main.fy" || joined {
			src = append(src, id(abs(p)))
		}
		write(join(dir, "src", filepath.Base(p)), read(p))
	}
	write(join(dir, "src/main.fy"), read(entry))
	write(join(dir, "fairy.toml"), read(project+"/fairy.toml"))
	call := func(cwd string, t int, args ...string) {
		x := process(cwd, "", t, args)
		calls = append(calls, M{"argv": args, "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag), "timedOut": x.err == context.DeadlineExceeded, "timeoutSeconds": t})
		fmt.Print(string(x.clean()))
	}
	call(dir, 300, compiler, "check")
	if _, e := os.Stat(join(dir, "fairy.lock")); os.IsNotExist(e) {
		call(dir, 300, compiler, "lock")
	}
	if joined {
		call(dir, 300, compiler, "build", "--locked")
		call(".", o.timeout, append([]string{builtImage(dir), abs(o.manifest)}, o.probeArgs...)...)
	} else {
		for _, p := range o.targets() {
			args := []string{compiler, "build"}
			n := "driver-dev.exe"
			if p == "release" {
				args = append(args, "--release")
				n = "driver-release.exe"
			}
			call(dir, 300, append(args, "--locked")...)
			dest := o.file(n)
			write(dest, read(builtImage(dir)))
			check(os.Chmod(dest, 0755))
			m := id(dest)
			m["profile"] = p
			images = append(images, m)
		}
	}
	r["passed"] = true
}
func sourceID(p string) M { m := id(rel(p)); m["bytes"] = len(read(p)); return m }
func dispatcher(o options) {
	modules := map[string]string{}
	for _, p := range closure("", "", project+"/src", sdk) {
		modules[string(modulePattern.FindSubmatch(read(p))[1])] = p
	}
	paths := []string{project + "/src/main.fy"}
	seen := map[string]bool{paths[0]: true}
	var inputs []M
	total := 0
	pattern := regexp.MustCompile(`(?m)^import (\S+) as \w+;`)
	for i := 0; i < len(paths); i++ {
		p := paths[i]
		inputs = append(inputs, sourceID(p))
		total += len(read(p))
		for _, m := range pattern.FindAllStringSubmatch(string(read(p)), -1) {
			q := modules[m[1]]
			must(q != "", "missing ", m[1])
			if !seen[q] {
				seen[q] = true
				paths = append(paths, q)
			}
		}
	}
	list := o.file(strings.TrimSuffix(filepath.Base(o.receipt), filepath.Ext(o.receipt)) + ".txt")
	put(list, strings.Join(paths, "\n")+"\n")
	args := []string{abs(o.image), "--c-modules-file", list}
	x := execute(".", 240, nil, args...)
	must(x.code >= 0, x.err)
	save(o.receipt, M{"schema": "fairyc.candidate-dispatcher-admission/v1", "method": "Lexical inventory, actual Fairy driver compilation", "passed": x.code == 0 && len(x.diag) == 0 && len(x.out) > 0, "root": paths[0], "files": len(paths), "bytes": total, "joinedBytes": total + len(paths) - 1, "sources": inputs, "observer": sourceID(probeTool), "image": sourceID(o.image), "argv": args, "exit": x.code, "stdoutBytes": len(x.out), "stderr": string(x.diag)})
}
func dedup(o options) {
	must(len(o.imagesList) == 2, "repeat --images twice")
	images := ids(o.imagesList)
	inputs, observations := []M{}, []M{}
	cases := [][]string{{"--help"}, {"--unknown"}, {"--check-types-file"}, {"--tokens-file", o.file("missing.fy")}}
	sources := decode(resource("cli_source_dedup.json"))["sources"].(M)
	for _, k := range slices.Sorted(maps.Keys(sources)) {
		p := o.file(k + ".fy")
		put(p, str(sources, k))
		inputs = append(inputs, id(rel(p)))
		for _, flag := range strings.Fields("--declarations-file --check-names-file --bindings-file --check-types-file --hir-file --mir-file --c-file") {
			cases = append(cases, []string{flag, p})
		}
	}
	hits := 0
	for _, a := range cases {
		var results []M
		var first result
		for i, m := range images {
			x := execute(".", 60, nil, append([]string{path(m)}, a...)...)
			must(x.code == 0 || x.code == 2, x.err)
			if i == 0 {
				first = x
			} else {
				must(x.code == first.code && bytes.Equal(x.out, first.out) && bytes.Equal(x.diag, first.diag), a)
			}
			results = append(results, M{"image": m, "exit": x.code, "stdoutBytes": len(x.out), "stdoutSHA256": sum(x.out), "stderr": string(x.diag)})
		}
		if strings.HasSuffix(a[len(a)-1], "hir-error.fy") && slices.Contains([]string{"--hir-file", "--mir-file", "--c-file"}, a[0]) {
			must(bytes.Contains(first.diag, []byte("HIR bytes ")) && bytes.Contains(first.diag, []byte("E2102")), a)
			hits++
		}
		observations = append(observations, M{"args": a, "results": results})
	}
	must(hits == 3, "HIR branches")
	save(o.receipt, M{"schema": "fairyc.candidate-cli-source-dedup/v1", "passed": true, "cases": len(cases), "exactStreamsAndStatus": true, "images": images, "inputs": inputs, "observer": id(probeTool), "observations": observations})
}
func limits(o options) {
	must(len(o.imagesList) == 2, "repeat --images twice")
	images := ids(o.imagesList)
	var calls, inputs, jobs []M
	expected := map[string]int{}
	call := func(code int, args ...string) result {
		x := execute(project, 120, nil, args...)
		calls = append(calls, M{"argv": args, "cwd": abs(project), "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag)})
		save(o.file("raw.json"), calls)
		x.want(code)
		return x
	}
	test := func(n, flag, p, reason string, trap int) {
		var prior []byte
		code := 0
		if reason != "" {
			code = 2
		}
		for i, m := range images {
			x := call(code, path(m), flag, p)
			if code == 2 {
				must(len(x.out) == 0 && len(x.diag) > 0 && (reason == "*" || strings.Contains(string(x.diag), reason)), n)
				continue
			}
			must(len(x.diag) == 0 && (i == 0 || bytes.Equal(x.out, prior)), n)
			prior = x.out
		}
		if code == 2 {
			return
		}
		file := o.file(n + ".observed.c")
		put(file, "#define FY_CANDIDATE_NO_MAIN\n#include <stdio.h>\n#include <inttypes.h>\n"+string(prior)+"int main(void){int32_t (*volatile entry)(void)=fy_candidate_entry;int32_t n=entry();fprintf(stderr,\"fairyc-candidate-result/v1:%\" PRId32 \"\\n\",n);return 0;}\n")
		jobs = append(jobs, M{"name": n, "source": file, "observe": true})
		expected[n] = trap
	}
	if o.mode == "source-limits" {
		fixture := func(n, reason string, sources []string) {
			var pp []string
			for i, s := range sources {
				p := o.file(fmt.Sprintf("%s-%d.fy", n, i))
				put(p, s)
				inputs = append(inputs, artifact(p))
				q, e := filepath.Rel(abs(project), p)
				check(e)
				pp = append(pp, q)
			}
			list := o.file(n + ".list")
			put(list, strings.Join(pp, "\n")+"\n")
			inputs = append(inputs, artifact(list))
			test(n, "--c-modules-file", list, reason, 0)
		}
		padded := func(n string) string {
			s := "module " + n + ";/*"
			return s + strings.Repeat(" ", 65536-len(s)-2) + "*/"
		}
		var files, over, large []string
		for i := range 257 {
			if i < 255 {
				files = append(files, fmt.Sprintf("module m%d;", i))
			}
			over = append(over, "module m;")
			if i < 17 {
				large = append(large, padded(fmt.Sprintf("p%d", i)))
			}
		}
		fixture("256-files", "", append(files, "module main;fn i32 main(){return 7;}"))
		fixture("large-spans", "", []string{padded("pad"), "module main;resource R{i32 n;cleanup{}}fn R make(){return R{.n=7};}fn i32 main(){let R r=make();return r.n;}"})
		fixture("file-over", "source limit (65536 bytes)", []string{padded("pad") + " "})
		fixture("files-over", "module limit (256 files)", over)
		fixture("program-over", "phase 1 code 10", large)
		fixture("separator-over", "phase 2 code 10", large[:16])
		p := o.file("manifest-over.list")
		put(p, strings.Repeat("a", 65537))
		test("manifest-over", "--c-modules-file", p, "manifest limit (65536 bytes)", 0)
	} else {
		data := decode(resource("large_arrays.json"))
		for _, k := range []string{"CASES", "ERRORS"} {
			for _, item := range data[k].([]any) {
				a := item.([]any)
				n := a[0].(string)
				p := o.file(n + ".fy")
				put(p, "module main;"+a[1].(string))
				m := id(p)
				m["name"] = n
				trap := 0
				reason := ""
				if k == "CASES" {
					trap = int(a[2].(float64))
					m["trap"] = trap
				} else {
					reason = "*"
					m["rejected"] = true
				}
				inputs = append(inputs, m)
				test(n, "--c-file", p, reason, trap)
			}
		}
		if o.legacy != "" {
			p := o.file("legacy.fy")
			put(p, "module main;fn i32 main(){let i32[2] a=[3,4];let i32[2][1] b=[a];return b[0][0]+b[0][1];}")
			old := call(0, abs(o.legacy), "--c-file", p)
			for _, m := range images {
				must(bytes.Equal(call(0, path(m), "--c-file", p).out, old.out), "legacy C mismatch")
			}
		}
	}
	req, report := o.file("request.json"), o.file("native.json")
	save(req, M{"schema": "fairyc.candidate-c-native-request/v1", "output": o.file("native"), "jobs": jobs})
	call(0, abs(o.runner), req, report)
	var native []M
	check(json.Unmarshal(read(report), &native))
	check(nativechecks.Matrix(jobs, native))
	seen := map[string]int{}
	for _, m := range native {
		n := str(m, "name")
		trap, ok := expected[n]
		must(ok && (m["error"] == nil || m["error"] == "") && number(m, "trap") == trap, m)
		seen[n]++
		if trap == 0 {
			must(number(m, "exit") == 0 && number(m, "value") == 7 && m["stdout"] == "", m)
		}
	}
	for n := range expected {
		must(seen[n] > 0, n)
	}
	for _, m := range inputs {
		verify(m)
	}
	r := M{"schema": "fairyc.candidate-" + o.mode + "-cli/v1", "passed": true, "images": images, "raw": id(o.file("raw.json")), "sourceInputs": inputs, "native": native, "linuxValidated": runtime.GOOS == "linux"}
	if o.mode == "large-arrays" {
		r["fixtures"] = inputs
		r["sources"] = ids(glob(project + "/src/*.fy"))
		r["lockSHA256"] = sha(lock)
		r["observerSHA256"] = sha(probeTool)
	}
	save(o.receipt, r)
}
func split(o options) {
	hir := o.mode == "hir-lower-source-split"
	root, aliases := "type_check", "checking|tc|statements|declarations"
	if hir {
		root, aliases = "hir_lower", "lowering|expr_lower|stmt_lower|bindings_lower"
	}
	if o.base == "" {
		o.base = "823eaf6c"
		if hir {
			o.base = "46893b9a"
		}
	}
	prefix := regexp.MustCompile(`\b(?:` + aliases + `)::`)
	norm := func(s string) string {
		return strings.TrimSpace(strings.ReplaceAll(prefix.ReplaceAllString(s, ""), "pub fn ", "fn "))
	}
	file := func(n string) string { return project + "/src/" + n + ".fy" }
	before := func(n string) string {
		return strings.ReplaceAll(string(run(".", 30, "git", "show", o.base+":"+file(n))), "\r\n", "\n")
	}
	current := func(n string) string { return strings.ReplaceAll(string(read(file(n))), "\r\n", "\n") }
	original := before(root)
	modules := []string{root}
	guard := "type_state"
	var obs []M
	r := M{"schema": "fairyc.candidate-" + o.mode + "/v1", "passed": true, "originalCommit": o.base, "sourceDepthRetained": true, "limitsChanged": false, "parserImplementationUnchanged": true, "observer": sourceID(probeTool), "parser": sourceID(o.parser)}
	if hir {
		functions := func(s string) map[string]string {
			matches := regexp.MustCompile(`(?m)^(?:pub )?fn [^\n]+`).FindAllStringIndex(s, -1)
			out := map[string]string{}
			for i, a := range matches {
				end := len(s)
				if i+1 < len(matches) {
					end = matches[i+1][0]
				}
				name := regexp.MustCompile(`\b(\w+)\(`).FindStringSubmatch(s[a[0]:a[1]])[1]
				out[name] = norm(s[a[0]:end])
			}
			return out
		}
		modules = append(modules, "hir_bindings_lower", "hir_expression_lower", "hir_statement_lower")
		guard = "hir_state"
		prior := functions(original)
		var names []string
		for _, n := range modules {
			for k, v := range functions(current(n)) {
				must(prior[k] == v, k)
				names = append(names, k)
				delete(prior, k)
			}
		}
		must(len(prior) == 0, "missing functions")
		slices.Sort(names)
		r["functionsIdentical"] = names
	} else {
		data := decode(resource("type_source_split.json"))
		lines := strings.SplitAfter(original, "\n")
		cut := func(a, b int) string { return strings.Join(lines[a:b], "") }
		modules = append(modules, "type_expr_tagged", "type_expr_scalar", "type_expr_call", "type_expr_access", "type_expr_record", "type_statement", "type_collect")
		for _, n := range modules[1:] {
			want := ""
			switch n {
			case "type_statement":
				want = cut(396, 514)
			case "type_collect":
				want = cut(526, 573)
			default:
				want = lines[37] + cut(39, 41) + lines[42]
				for _, v := range data["REGIONS"].(M)[n].([]any) {
					a := v.([]any)
					want += cut(int(a[0].(float64))-1, int(a[1].(float64))-1)
				}
				want += lines[394] + "}"
			}
			s := current(n)
			must(norm(s[strings.Index(s, "pub fn "):]) == norm(want), n)
		}
		s := current(root)
		must(norm(s[strings.Index(s, "pub fn state::Value value("):strings.Index(s, "pub fn state::Value expression(")]) == norm(cut(29, 37)) && norm(s[strings.Index(s, "pub fn state::Value block("):]) == norm(cut(514, 526)+cut(573, len(lines))), "coordinator")
		tag := strings.Index(s, "tagged_expr::expression(")
		must(strings.Contains(s, cut(38, 42)) && strings.Count(s, "resolved,tables,problem,id,expected,result_type,depth,loop_depth") == 5 && tag >= 0 && tag < strings.Index(s, "call_expr::expression(") && strings.Contains(s, "node.kind==6 && syntax::expression_at(parsed,node.left).kind==28"), "guards")
		r["branchRegionsIdentical"] = modules[1:]
		r["coordinatorHelpersIdentical"] = true
		rejects := []M{}
		if len(o.imagesList) > 0 {
			cases := data["cases"].(M)
			for _, n := range slices.Sorted(maps.Keys(cases)) {
				p := o.file(n + ".fy")
				put(p, "module main;"+str(cases, n))
				list := o.file(n + ".txt")
				put(list, rel(p)+"\n")
				var results []M
				for _, image := range o.imagesList {
					x := execute(".", 60, nil, abs(image), "--c-modules-file", list)
					must(len(x.want(2)) == 0 && len(x.diag) > 0 && (len(results) == 0 || results[0]["stderr"] == string(x.diag)), n)
					results = append(results, M{"image": sourceID(image), "exit": 2, "stdoutBytes": 0, "stderr": string(x.diag)})
				}
				rejects = append(rejects, M{"name": n, "input": sourceID(p), "results": results})
			}
		}
		r["exactRejections"] = rejects
	}
	for _, n := range modules {
		p := file(n)
		b := run(".", 60, abs(o.parser), "--declarations-file", abs(p))
		m := sourceID(p)
		m["exit"] = 0
		m["stderr"] = ""
		m["stdoutBytes"] = len(b)
		obs = append(obs, m)
	}
	for _, n := range []string{"candidate_limits", "parse_tokens", "syntax", guard} {
		must(before(n) == current(n), n)
	}
	r["parseObservations"] = obs
	save(o.receipt, r)
}
