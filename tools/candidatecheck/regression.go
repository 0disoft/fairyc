package main

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func init() {
	for _, n := range []string{"result-flow", "std-fs", "create-dir-all"} {
		actions[n] = regression
	}
}
func regression(o options) {
	must(o.timeout > 0 && o.timeout <= 900, "timeout")
	must(o.mode == "result-flow" || runtime.GOOS == "windows", "requires Windows")
	fresh(o.out)
	d := &differential{options: o, build: load(o.receipt), ref: id(abs(o.reference)), inputs: map[string]M{}, skipped: []M{}, profile: "release"}
	must(d.build["passed"] == true && d.build["goFrontendInvoked"] == false && len(rows(d.build["images"])) == 2, "native build receipt")
	for _, p := range profiles() {
		selectImage(d.build, p)
	}
	for _, m := range rows(d.build["sources"]) {
		d.inputs[verify(m)] = m
	}
	if len(o.profiles) > 0 {
		must(len(o.profiles) == 1 && o.mode != "result-flow", "profile selection")
		d.profile = o.profiles[0]
	}
	d.images = []M{selectImage(d.build, d.profile)}
	d.exe = path(d.images[0])
	d.input("tools/candidatecheck/regression.go")
	d.input("tools/candidatecheck/comparison.go")
	d.report = M{"schema": "fairyc.candidate-" + o.mode + "/v1", "passed": true, "scope": d.build["entryScope"], "reference": d.ref, "profiles": d.images, "goFrontendFallback": false, "publicApiChanged": false, "sdkAbiChanged": false, "ciChanged": false, "pushed": false, "productTimeoutChanged": false}
	switch o.mode {
	case "result-flow":
		d.resultFlow()
	case "std-fs":
		d.stdFS()
	case "create-dir-all":
		d.recursive()
	}
	verify(d.ref)
	for _, m := range d.images {
		verify(m)
	}
	var inputs []M
	for _, p := range slices.Sorted(maps.Keys(d.inputs)) {
		verify(d.inputs[p])
		inputs = append(inputs, d.inputs[p])
	}
	d.report["sourceInputs"] = inputs
	d.report["observations"] = d.obs
	d.report["skipped"] = d.skipped
	save(d.file("receipt.json"), d.report)
	must(d.report["passed"] == true, "comparison gaps")
}
func (d *differential) command(exe, dir, label string, t int, args ...string) M {
	m := observe(exe, dir, t, args...)
	m["label"] = label
	m["image"] = exe
	m["id"] = label
	d.obs = append(d.obs, m)
	save(d.file("observations.json"), d.obs)
	d.require(m["timedOut"] == false, "timeout")
	return m
}
func (d *differential) require(ok bool, reason string) {
	if ok {
		return
	}
	must(d.gaps && d.mode == "std-fs", reason, d.obs[len(d.obs)-1])
	d.report["passed"] = false
	d.report["failures"] = append(d.report["failures"].([]M), M{"id": d.obs[len(d.obs)-1]["id"], "reason": reason})
}
func (d *differential) recursive() {
	for _, p := range []string{"tools/fixtures/candidate-create-dir-all.fy", sdk + "/std/fs.fy", "internal/cstdlib/stage0_windows_file.c"} {
		d.input(p)
	}
	before := id(abs(d.baseline))
	ref := maps.Clone(d.ref)
	ref["profile"] = "Go"
	images := []M{ref, d.images[0]}
	golden := map[string]M{}
	var lockfile []byte
	for i, m := range images {
		exe := verify(m)
		p := str(m, "profile")
		dir := d.file(p)
		put(join(dir, "fairy.toml"), "schema = \"fairyc.manifest/v1\"\n[package]\nuid = \"test.candidate-create-dir-all\"\nname = \"directory-probe\"\nversion = \"0.1.0\"\nlanguage = \"fairyc-language/"+d.language+"\"\nsource = \"src\"\n")
		write(join(dir, "src/main.fy"), read("tools/fixtures/candidate-create-dir-all.fy"))
		l := join(dir, "fairy.lock")
		if i == 0 {
			if d.language == "21" {
				run(dir, 180, exe, "lock")
			}
			succeeds(d.command(exe, dir, "Go/check", 180, "check"))
			lockfile = read(l)
			m := d.command(path(before), dir, "baseline/build", 180, "build", "--locked")
			must(m["exit"] == 2 && m["stdout"] == "" && strings.Contains(str(m, "stderr"), "code 1004") && strings.Contains(str(m, "stderr"), "@sdk/stdlib/std/fs.fy:488:9:"), m)
		} else {
			write(l, lockfile)
		}
		for _, mode := range profiles() {
			label := p + "/" + mode
			flags := []string{"--locked"}
			if mode == "release" {
				flags = append(flags, "--release")
			}
			x := d.command(exe, dir, label+"/build", 180, append([]string{"build"}, flags...)...)
			succeeds(x)
			if i == 0 {
				golden[mode] = x
			} else {
				must(comparison(golden[mode], x)["exactMatch"] == true, x)
			}
			d.scratch(join(dir, "build/directory-probe.exe"), label+"/artifact", 42)
			expectEmpty(d.command(exe, dir, label+"/run", 180, append([]string{"run"}, flags...)...), 42)
		}
	}
	verify(before)
	d.report["images"] = images
	d.report["baseline"] = before
	d.report["expectedExit"] = 42
	d.report["scope"] = "Recursive-directory admission, original SDK result bridge and real Windows runtime"
}
func succeeds(m M)              { must(m["exit"] == 0 && m["stderr"] == "", m) }
func expectEmpty(m M, code int) { must(m["exit"] == code && m["stdout"] == "" && m["stderr"] == "", m) }
func (d *differential) scratch(exe, label string, code int) {
	dir, e := os.MkdirTemp(d.out, "artifact-")
	check(e)
	defer os.RemoveAll(dir)
	expectEmpty(d.command(exe, dir, label, 180), code)
	check(os.Remove(dir))
}
func (d *differential) stdFS() {
	d.input("tools/dev/fairyc-windows-host-smoke/stdlib_quickstart_proofs.go")
	const root = "examples/std_fs_quickstart/"
	files := strings.Fields(string(run(".", 30, "git", "ls-files", root)))
	r := d.report
	r["failures"] = []M{}
	r["mode"] = "check-build-run"
	r["assertionMode"] = "strict"
	r["executionTimeoutSeconds"] = d.timeout
	r["artifactExpectedExit"] = 42
	r["runExpectedExit"] = 356
	if d.checkOnly {
		r["mode"] = "check-only"
		r["artifactExpectedExit"] = nil
		r["runExpectedExit"] = nil
	}
	if d.gaps {
		r["assertionMode"] = "observe-gaps"
	}
	r["runNote"] = "Fresh run directories omit the external metadata fixtures."
	r["baseline"] = nil
	var baseline M
	if d.baseline != "" {
		baseline = id(abs(d.baseline))
		r["baseline"] = baseline
	}
	golden := map[string]M{}
	var l []byte
	for i, exe := range []string{path(d.ref), d.exe} {
		name := []string{"Go", d.profile}[i]
		dir := d.file(name)
		for _, p := range files {
			if strings.HasSuffix(p, ".fy") || strings.HasSuffix(p, "/fairy.toml") {
				d.input(p)
				write(join(dir, strings.TrimPrefix(p, root)), read(p))
			}
		}
		invoke := func(label string, args ...string) M { return d.command(exe, dir, name+"/"+label, d.timeout, args...) }
		lockpath := join(dir, "fairy.lock")
		if i == 0 {
			if d.language == "21" {
				run(dir, 180, exe, "lock")
			}
			must(invoke("admit", "check")["exit"] == 0, "Go admission")
			golden["check"] = invoke("check", "check", "--locked")
			succeeds(golden["check"])
			l = read(lockpath)
			if baseline != nil {
				m := d.command(path(baseline), dir, "baseline/check", d.timeout, "check", "--locked")
				must(m["exit"] == 4 && m["stdout"] == "" && m["stderr"] == "fairyc: internal compiler invariant failed\n", m)
			}
		} else {
			write(lockpath, l)
			m := invoke("check", "check", "--locked")
			ok := m["stdout"] == golden["check"]["stdout"]
			r["checkStatistics"] = []M{{"profile": name, "stdoutMatch": ok}}
			d.require(m["exit"] == 0 && m["stderr"] == "" && ok, "check statistics or status mismatch")
		}
		if !d.checkOnly {
			for _, mode := range profiles() {
				flags := []string{"--locked"}
				if mode == "release" {
					flags = append(flags, "--release")
				}
				x := invoke("build/"+mode, append([]string{"build"}, flags...)...)
				if i == 0 {
					succeeds(x)
					golden[mode] = x
				} else {
					d.require(comparison(golden[mode], x)["exactMatch"] == true, "build mismatch")
				}
				if x["exit"] == 0 && x["timedOut"] == false {
					home := join(dir, "build")
					prepareFS(home)
					m := d.command(join(home, "std-fs-quickstart.exe"), home, name+"/artifact/"+mode, d.timeout)
					d.require(m["exit"] == 42 && m["stdout"] == "" && m["stderr"] == "", "artifact mismatch")
				} else {
					d.skip(name+"/artifact/"+mode, "candidate build failed", M{})
				}
				m := invoke("run/"+mode, append([]string{"run"}, flags...)...)
				d.require(m["exit"] == 356 && m["stdout"] == "" && m["stderr"] == "", "run mismatch")
			}
		}
		if i == 0 {
			continue
		}
		cache := d.file(name + "-cache")
		mkdir(cache)
		call := func(n, cmd string) M {
			return invoke("cache/"+n, cmd, "--locked", "--cache-root", cache, "--cache-status")
		}
		statuses := []string{"cache: hit\n", "cache: units hit\n", "cache: mixed\n", "cache: cold stored\n", "cache: cold uncached\n"}
		cold := call("cold", "check")
		d.require(cold["exit"] == 0 && slices.Contains(statuses[3:], str(cold, "stderr")), "cold status")
		hit := call("hit", "check")
		d.require(hit["exit"] == 0 && hit["stdout"] == cold["stdout"], "repeat check")
		checks := []M{hit}
		if !d.checkOnly {
			b := call("build", "build")
			d.require(b["exit"] == 0, "cached build")
			x := call("run", "run")
			d.require(x["exit"] == 356 && x["stdout"] == "", "cached run")
			checks = append(checks, b, x)
		}
		reuse := false
		for _, m := range checks {
			status := str(m, "stderr")
			d.require(slices.Contains(statuses, status), "cache status")
			reuse = reuse || slices.Contains(statuses[:3], status)
		}
		r["cacheReuseObserved"] = reuse
	}
	if baseline != nil {
		verify(baseline)
	}
}
func prepareFS(dir string) {
	p, e := filepath.EvalSymlinks(dir)
	check(e)
	must(p == dir, "indirect build path")
	files, e := filepath.Glob(join(dir, "fairyc-std-fs-*"))
	check(e)
	for _, p := range files {
		real, e := filepath.EvalSymlinks(p)
		check(e)
		must(real == p, "indirect fixture")
		st, e := os.Stat(p)
		check(e)
		if !st.IsDir() {
			check(os.Chmod(p, 0666))
		}
		check(os.RemoveAll(p))
	}
	ro := join(dir, "fairyc-std-fs-read-only-metadata.tmp")
	put(ro, "metadata")
	check(os.Chmod(ro, 0444))
	link := join(dir, "fairyc-std-fs-hard-link-metadata.tmp")
	put(link, "metadata")
	check(os.Link(link, join(dir, "fairyc-std-fs-hard-link-metadata-alias.tmp")))
}
func (d *differential) resultFlow() {
	d.images = rows(d.build["images"])
	d.input("docs/language/0004-results-traps-and-control-flow.md")
	manifest := func(n string) string {
		return "schema=\"fairyc.manifest/v1\"\n[package]\nuid=\"example.result-flow." + n + "\"\nname=\"result-flow\"\nversion=\"1.0.0\"\nlanguage=\"fairyc-language/" + d.language + "\"\nsource=\"src\"\n"
	}
	var cases []M
	pending := func(m M) bool {
		return m["exit"] == 3 && len(m["diagnostics"].([]M)) == 1 && firstDiag(m)["code"] == "E4101"
	}
	errors := 0
	oracle := func(n string, extra, accept bool) {
		dir := d.file("fixtures/" + n)
		put(join(dir, "fairy.toml"), manifest("root"))
		m := d.admit(dir, 60)
		if extra {
			must((m["exit"] == 0) == accept, "unexpected Result acceptance ", n)
		}
		if m["exit"] == 0 {
			m = observe(path(d.ref), dir, 60, "check", "--locked")
		}
		must(m["timedOut"] == false && (m["exit"] == 0 || pending(m)), m)
		if pending(m) {
			errors++
		}
		cases = append(cases, M{"id": n, "go": m})
	}
	for _, f := range []string{"result", "mir"} {
		p := join("spec/fixtures", f, "manifest-v0.json")
		d.input(p)
		for _, c := range rows(load(p)["cases"]) {
			n := str(c, "id")
			if f == "mir" && n != "pass.mir.result-error-cleanup" {
				continue
			}
			exp := c["expect"].(M)
			if f == "result" && exp["status"] != "pass" {
				ds := rows(exp["diagnostics"])
				if len(ds) != 1 || ds[0]["code"] != "E4101" {
					d.skip(n, "E4102/E4103 outside Result obligation comparison", M{})
					continue
				}
			}
			d.fixture(d.file("fixtures/"+n), c, f, false)
			oracle(n, false, false)
		}
	}
	must(len(cases) == 23 && errors == 11, "unexpected baseline counts ", len(cases), errors)
	for _, kind := range []string{"iteration", "region"} {
		prefix := "module main;fn void f(ref u8[] items){for(let u8 item in items){"
		if kind == "region" {
			prefix = "module main;import std::alloc as a;fn void f(a::Arena arena){var a::Arena owner=arena;region scratch in ref mut owner{"
		}
		for _, ok := range []bool{false, true} {
			suffix, discard := "-pending", ""
			if ok {
				suffix = "-handled"
				discard = "discard value;"
			}
			n := kind + suffix
			put(d.file("fixtures/"+n+"/src/main.fy"), prefix+"let Result<i32,i32> value=.ok(1);"+discard+"}}")
			oracle(n, true, ok)
		}
	}
	for _, m := range d.images {
		p := str(m, "profile")
		exe := verify(m)
		for i, c := range cases {
			n := str(c, "id")
			other := d.command(exe, d.file("fixtures/"+n), p+"/"+n, 120, "check", "--locked")
			x := comparison(c["go"].(M), other)
			must(x["exactMatch"] == true || i >= 23 && x["exitMatch"] == true && x["stderrMatch"] == true, x)
		}
		dir := d.file(p + "/workspace")
		valid := "module main;import helper as h;fn i32 main(){discard h::make();return 42;}\n"
		src := join(dir, "src/main.fy")
		put(src, valid)
		put(join(dir, "fairy.toml"), manifest("root")+"[workspace]\nmembers=['helper']\n[dependencies.helper]\npath='helper'\nversion='1.0.0'\nfeatures=[]\n")
		put(join(dir, "helper/fairy.toml"), manifest("helper"))
		put(join(dir, "helper/src/helper.fy"), "module helper;pub fn Result<i32,i32> make(){return .ok(42);}\n")
		cache := d.file(p + "/cache")
		mkdir(cache)
		ref := func(label string) M { return d.command(path(d.ref), dir, p+"/Go "+label, 120, "check") }
		cached := func(cmd string) M {
			return d.command(exe, dir, p+"/cached "+cmd, 120, cmd, "--locked", "--cache-root", cache, "--cache-status")
		}
		if d.language == "21" {
			run(dir, 120, path(d.ref), "lock")
		}
		must(ref("valid")["exit"] == 0, "reference")
		b := cached("build")
		must(b["exit"] == 0 && b["stderr"] == "cache: cold stored\n", b)
		files, e := filepath.Glob(join(dir, "build/*.exe"))
		check(e)
		must(len(files) == 1, "binary count")
		product := id(files[0])
		hit := func() { m := cached("check"); must(m["exit"] == 0 && m["stderr"] == "cache: hit\n", m) }
		hit()
		x := cached("run")
		must(x["exit"] == 42 && x["stdout"] == "" && x["stderr"] == "cache: hit\n", x)
		state := func() M {
			pp, e := filepath.Glob(join(cache, "*.fyc"))
			check(e)
			v := M{}
			for _, p := range pp {
				v[p] = sha(p)
			}
			return v
		}
		before := state()
		must(len(before) >= 3, "missing cache records")
		put(src, strings.ReplaceAll(valid, "discard h::make()", "h::make()"))
		bad := ref("pending")
		must(pending(bad), bad)
		for _, cmd := range []string{"check", "build", "run"} {
			cold := d.command(exe, dir, p+"/cold "+cmd, 120, cmd, "--locked")
			must(comparison(cold, bad)["exactMatch"] == true, cold)
			other := cached(cmd)
			status, msg, ok := strings.Cut(str(other, "stderr"), "\n")
			must(ok && strings.HasPrefix(status, "cache: ") && status != "cache: hit" && status != "cache: units hit" && other["exit"] == bad["exit"] && other["stdout"] == bad["stdout"] && msg == bad["stderr"], other)
			verify(product)
			must(same(state(), before), "changed cache")
		}
		put(src, valid)
		must(ref("restored")["exit"] == 0, "restore")
		hit()
		verify(product)
		must(same(state(), before), "changed cache")
	}
	for k, v := range (M{"fixtureCases": len(cases), "baselineFixtureCases": 23, "baselineE4101Cases": 11, "additionalCases": 4, "e4101Cases": errors, "acceptedCases": len(cases) - errors, "profiles": d.images, "fixtureOracles": cases, "candidateGoFrontendFallback": false}) {
		d.report[k] = v
	}
}
