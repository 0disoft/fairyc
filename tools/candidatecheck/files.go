package main

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
)

func init() { actions["rename-file"] = fileProbe }
func fileProbe(o options) {
	ops := map[string]struct {
		name    string
		line    int
		program string
	}{
		"rename-file":     {"sdk_c_executes_file_rename_preserves_paths_and_live_owner", 541, "rename-probe"},
		"file-metadata":   {"sdk_c_executes_file_metadata_readonly_links_and_allocation", 735, "file-metadata-probe"},
		"hard-link":       {"sdk_c_executes_file_hard_link_shared_writes_and_alias_survival", 569, "hard-link-probe"},
		"copy-file-bytes": {"sdk_c_executes_file_copy_bytes_count_and_destination_preservation", 583, "copy-file-bytes-probe"}}
	op, ok := ops[o.operation]
	must(ok && runtime.GOOS == "windows", "expected Windows file operation")
	fresh(o.out)
	ref, old := abs(o.reference), abs(o.baseline)
	tools := M{"reference": id(ref), "baseline": id(old)}
	paths := rootedClosure("tests::module_unit_c_fs", "", "", project+"/src", project+"/tests", sdk)
	slices.Sort(paths)
	fixture := "tools/fixtures/candidate-" + o.operation + ".fy"
	var inputs []M
	var obs []M
	for _, p := range append(paths, fixture, project+"/fairy.toml", "tools/candidatecheck/files.go", "tools/candidatecheck/cexec.go", "tools/candidatecheck/comparison.go", "tools/candidatecheck/cases/sdk.json") {
		inputs = append(inputs, id(p))
	}
	invoke := func(exe, dir, label string, args ...string) M {
		x := observe(exe, dir, 180, args...)
		x["id"] = label
		if label == "emitter/native" {
			put(o.file("native.json"), str(x, "stdout"))
			delete(x, "stdout")
		}
		obs = append(obs, x)
		save(o.file("observations.json"), obs)
		must(x["timedOut"] == false, label)
		return x
	}
	native := o.file("emitter-project")
	for _, p := range paths {
		if name, ok := strings.CutPrefix(p, project+"/"); ok {
			write(join(native, name), read(p))
		}
	}
	write(join(native, "fairy.toml"), read(project+"/fairy.toml"))
	put(join(native, "src/main.fy"), "module main;fn i32 main(){return 0;}\n")
	if o.language == "21" {
		run(native, 180, ref, "lock")
	}
	succeeds(invoke(ref, native, "emitter/check", "check"))
	identity := "tests::module_unit_c_fs::" + op.name
	args := []string{"test", "--native", "--locked", "--json", "--capture-output", "--exact", identity, "--", abs(sdk + "/std/fs.fy"), abs(sdk + "/std/bytes.fy"), abs(fixture)}
	child := o
	child.out = o.file("c-execution")
	child.reports = []string{o.file("native.json")}
	child.cases = []string{op.name}
	child.sourceFile = ""
	if o.operation == "copy-file-bytes" || o.operation == "file-metadata" {
		child.sourceFile = o.file("candidate.c")
		args = append(args, child.sourceFile)
	}
	succeeds(invoke(ref, native, "emitter/native", args...))
	r := load(o.file("native.json"))
	tests := rows(r["tests"])
	must(r["engine"] == "native" && number(r, "passed") == 1 && number(r, "failed") == 0 && len(tests) == 1 && tests[0]["identity"] == identity, "emitter tests")
	sdkC(child)
	dir := o.file("Go")
	put(join(dir, "fairy.toml"), fmt.Sprintf("schema = \"fairyc.manifest/v1\"\n[package]\nuid = \"test.candidate-%s\"\nname = \"%s\"\nversion = \"0.1.0\"\nlanguage = \"fairyc-language/%s\"\nsource = \"src\"\n", o.operation, op.program, o.language))
	write(join(dir, "src/main.fy"), read(fixture))
	if o.language == "21" {
		run(dir, 180, ref, "lock")
	}
	succeeds(invoke(ref, dir, "Go/check", "check"))
	x := invoke(old, dir, "baseline/build", "build", "--locked")
	must(x["exit"] == 2 && x["stdout"] == "" && x["stderr"] == fmt.Sprintf("@sdk/stdlib/std/fs.fy:%d:9: fairyc: candidate workspace C emission failed (code 1004)\n", op.line), x)
	d := differential{options: o, obs: obs}
	for _, profile := range profiles() {
		flags := []string{"--locked"}
		if profile == "release" {
			flags = append(flags, "--release")
		}
		succeeds(d.command(ref, dir, "Go/build/"+profile, 180, append([]string{"build"}, flags...)...))
		d.scratch(join(dir, "build", op.program+".exe"), "Go/artifact/"+profile, 0)
		expectEmpty(d.command(ref, dir, "Go/run/"+profile, 180, append([]string{"run"}, flags...)...), 0)
	}
	for _, m := range inputs {
		verify(m)
	}
	checkTools(tools)
	c := load(child.file("receipt.json"))
	must(c["passed"] == true && len(rows(c["executions"])) == 2, "missing profiles")
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-" + o.operation + "/v1", "passed": true, "sourceInputs": inputs, "tools": tools, "observations": d.obs, "CExecution": c, "emitterExecution": "current authored Fairy sources compiled by Go native test driver", "candidateCLIRebuilt": false, "sdkABIChanged": false, "publicAPIChanged": false, "productTimeoutChanged": false, "ciChanged": false, "pushed": false, "skipped": []string{"Focused C-emitter/runtime check excludes full CLI rebuild and native parity."}})
}
