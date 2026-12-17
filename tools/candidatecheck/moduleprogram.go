package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

func init() { actions["module-program"] = moduleProgram }
func moduleProgram(o options) {
	tests := map[string][]string{
		"join":    {"tests::module_ast_join::joined_arenas_remap_ids_spans_and_tokens"},
		"repr":    {"tests::repr_c_declarations::repr_c_declaration_native_contract", "tests::repr_c_shapes::owned_repr_c_layout_survives_hir_and_mir"},
		"program": {"tests::module_program::nominal_module_consumers_keep_identity_and_privacy"},
	}[o.phase]
	o.compiler = abs(o.compiler)
	if o.receipt == "" {
		o.receipt = o.file("receipt.json")
	}
	if tests == nil {
		moduleCLI(o)
		return
	}
	var log observations
	run := func(args ...string) M {
		m := log.call(o.phase, 480, nil, append([]string{o.compiler}, args...)...)
		save(o.file("validation.json"), log)
		must(m["exit"] == 0, m)
		return m
	}
	run("check")
	var files []M
	args := []string{"test", "--native", "--locked", "--json"}
	for _, test := range tests {
		args = append(args, "--exact", test)
		files = append(files, id(project+"/tests/"+strings.Split(test, "::")[1]+".fy"))
	}
	for _, release := range []bool{false, true} {
		if release {
			args = append(args, "--release")
		}
		m := decode([]byte(str(run(args...), "stdout")))
		must(number(m, "count") == len(tests) && number(m, "passed") == len(tests) && m["status"] == "ok", m)
	}
	var evidence any = files
	if len(files) == 1 {
		evidence = files[0]
	}
	save(o.receipt, M{"schema": "fairyc.candidate-module-" + o.phase + "/v1", "passed": true, "bootstrap": id(o.compiler), "validation": log, "sources": projectSources(), "tests": evidence, "lock": id(project + "/fairy.lock"), "limits": []string{"bounded private candidate source-set API", "SDK and generic import admission pending"}})
	fmt.Println("PASS", o.phase, len(tests), "tests per profile")
}
func checkOverlay(o options) M {
	if o.bootstrap == "" {
		return nil
	}
	b := load(o.bootstrap)
	must(b["imageSHA256"] == sha(o.compiler) && number(b, "exit") == 0, "bootstrap identity")
	original := str(b, "originalPath")
	must(sha(original) == b["originalSHA256"], "original changed")
	replacement := fmt.Sprintf("commandTimeout   = %d * time.Second", number(b, "timeoutSeconds"))
	must(string(read(str(b, "overlayPath"))) == strings.ReplaceAll(string(read(original)), "commandTimeout   = 60 * time.Second", replacement), "unexpected bootstrap overlay")
	return b
}
func moduleCLI(o options) {
	lane := map[string]string{"cli": "modules", "cli-generics": "generics", "cli-process": "process", "cli-num": "num"}[o.phase]
	must(lane != "", "invalid module phase")
	images := pair(o)
	runner := abs(o.runner)
	corpus := decode(resource("module-program.json"))[lane].(M)
	programs, rejections := tuples(corpus["programs"]), tuples(corpus["rejections"])
	process := lane == "process"
	source := ""
	var sdkID any
	if process || lane == "num" {
		p := o.sdkSource
		if p == "" {
			p = "internal/sdkstdlib/retained/stage0.90/std/" + lane + ".fy"
		}
		source = string(read(p))
		sdkID = id(abs(p))
	}
	var log observations
	fixtures, jobs, forwarded, reference := []M{}, []M{}, []M{}, []M{}
	observe := func(code int, args ...string) M {
		m := log.call(lane, 360, nil, args...)
		save(o.file("raw.json"), log)
		must(m["exit"] == code, m)
		return m
	}
	manifest := func(x []any) string {
		n := x[0].(string)
		paths := []string{o.file(n + "-main.fy"), o.file(n + "-provider.fy")}
		var list strings.Builder
		for i, p := range paths {
			put(p, strings.ReplaceAll(x[i+1].(string), "@@SDK@@", source))
			s, e := filepath.Rel(abs(project), p)
			check(e)
			fmt.Fprintln(&list, s)
		}
		path := o.file(n + ".list")
		put(path, list.String())
		fixtures = append(fixtures, ids(append(paths, path))...)
		return path
	}
	observe(0, o.compiler, "check", "--locked")
	provider := o.file("provider.c")
	runtimeFiles := []string{}
	if process {
		if runtime.GOOS == "windows" {
			runtimeFiles = []string{"internal/cstdlib/stage0_windows_process_args.c"}
		} else {
			runtimeFiles = []string{"internal/cstdlib/stage0_text_view.c", "internal/cstdlib/stage0_linux_process_args.c"}
		}
		parts := []string{}
		for _, file := range runtimeFiles {
			parts = append(parts, string(read(file)))
		}
		put(provider, strings.Join(parts, "\n"))
	} else {
		put(provider, "#include <stdint.h>\n#include <stdio.h>\nvoid fixture_drop(int32_t n){(void)fputc(n,stdout);}\nstruct Packet{uint32_t code;uint32_t amount;};\nstruct Packet fixture_packet(void){struct Packet p={41,1};return p;}\n")
	}
	expected := map[string][]any{}
	for _, x := range programs {
		n := x[0].(string)
		p := manifest(x)
		var unit string
		for i, image := range images {
			m := observe(0, image, "--c-modules-file", p)
			succeeds(m)
			if i == 0 {
				unit = str(m, "stdout")
			}
			must(unit != "" && m["stdout"] == unit, n)
			switch n {
			case "enum-local":
				exactCLI(observe(0, image, "--c-file", o.file(n+"-main.fy")), 0, unit, "")
			case "helpers":
				exactCLI(observe(0, image, "--check-modules-file", p), 0, "modules ok\n", "")
			}
		}
		observed := o.file(n + ".observed.c")
		put(observed, foreignC(unit, process && runtime.GOOS != "windows"))
		jobs = append(jobs, M{"name": n, "source": observed, "foreignSource": provider, "observe": true})
		expected[n] = x
	}
	for _, x := range rejections {
		p := manifest(x)
		for _, image := range images {
			m := observe(2, image, "--c-modules-file", p)
			rejected(m)
			must(strings.Contains(str(m, "stderr"), x[3].(string)), m)
		}
	}
	native, _ := nativeJobs(o.out, runner, jobs, &log, 360)
	save(o.file("raw.json"), log)
	for _, m := range native {
		n := str(m, "name")
		x := expected[n]
		must(number(m, "trap") == 0 && number(m, "exit") == 0 && m["stdout"] == x[3] && m["value"] == x[4] && m["foreignSHA256"] == sha(provider), m)
		if process && n == "sdk-process-arg" {
			p := str(m, "image")
			var obs observations
			row := obs.call(n, 30, nil, p, "한글", "")
			row["imageSHA256"] = sha(p)
			must(row["exit"] == 0 && row["stdout"] == "" && strings.TrimSpace(str(row, "stderr")) == "fairyc-candidate-result/v1:7", row)
			forwarded = append(forwarded, row)
		}
	}
	if sdkID != nil {
		reference = moduleReferences(o, programs, process)
	}
	for _, f := range fixtures {
		verify(f)
	}
	save(o.receipt, M{"schema": "fairyc.candidate-module-cli/v1", "passed": true, "validation": log, "images": ids(images), "compiler": id(o.compiler), "sdkSource": sdkID, "runtimeSources": ids(runtimeFiles), "validationOnlyBootstrapOverlay": checkOverlay(o), "runner": id(runner), "fixtures": fixtures, "native": native, "forwarded": forwarded, "reference": reference, "sources": projectSources(), "lockSHA256": sha(project + "/fairy.lock"), "limits": []string{"explicit source-list CLI, not workspace manifest resolution", "SDK aggregate instantiation pending"}})
	fmt.Println("PASS", lane, len(programs), "programs", len(rejections), "rejections", len(native), "executions")
}
func moduleReferences(o options, programs [][]any, process bool) []M {
	var log []M
	for _, x := range programs {
		dir := o.file(join("go-reference", x[0].(string)))
		put(join(dir, "src/main.fy"), x[1].(string))
		put(join(dir, "fairy.toml"), "schema = \"fairyc.manifest/v1\"\n[package]\nuid = \"probe.sdk\"\nname = \"sdk-probe\"\nversion = \"0.1.0\"\nlanguage = \"fairyc-language/"+o.language+"\"\nsource = \"src\"\n")
		run := func(t int, code int, out string, args ...string) {
			r := execute(dir, t, nil, args...)
			m := M{"argv": args, "cwd": dir, "exit": r.code, "stdout": string(r.out), "stderr": string(r.diag)}
			if t == 30 {
				m["imageSHA256"] = sha(args[0])
			}
			log = append(log, m)
			save(o.file("reference-raw.json"), log)
			r.want(code)
			must(len(r.diag) == 0 && (t != 30 || string(r.out) == out), m)
		}
		exe := join(dir, "build/sdk-probe")
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		args := []string{exe}
		if process {
			args = append(args, "한글", "")
		}
		for _, release := range []bool{false, true} {
			build := []string{o.compiler, "build"}
			if release {
				build = append(build, "--release")
			}
			run(120, 0, "", build...)
			run(30, int(x[4].(float64)), x[3].(string), args...)
		}
	}
	return log
}
