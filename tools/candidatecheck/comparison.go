package main

import (
	"context"
	_ "embed"
	"fmt"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"maps"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

//go:embed commands.json
var commandData []byte

func init() {
	actions["go-behavior"] = compare
	actions["go-workspaces"] = compare
	actions["region-workspaces"] = compare
	actions["cli-metadata"] = compare
}
func observe(exe, dir string, t int, args ...string) M {
	x := process(dir, "", t, append([]string{exe}, args...))
	must(x.err == nil || isExit(x.err) || x.err == context.DeadlineExceeded, "cannot start ", exe, ": ", x.err)
	ds := []M{}
	for _, line := range strings.Split(string(x.diag), "\n") {
		if m := diagPattern.FindStringSubmatch(line); m != nil {
			source, _, _ := strings.Cut(line, ":")
			ds = append(ds, M{"source": strings.ReplaceAll(source, "\\", "/"), "code": m[1], "start": asInt(m[2]), "end": asInt(m[3])})
		}
	}
	return M{"argv": append([]string{}, args...), "exit": x.code, "timedOut": x.err == context.DeadlineExceeded, "seconds": x.elapsed, "stdout": string(x.out), "stderr": string(x.diag), "stdoutSHA256": sum(x.out), "stderrSHA256": sum(x.diag), "diagnostics": ds}
}
func firstDiag(m M) M {
	ds := m["diagnostics"].([]M)
	if len(ds) == 0 {
		return nil
	}
	return ds[0]
}
func comparison(a, b M) M {
	done := a["timedOut"] == false && b["timedOut"] == false
	return M{"completed": done, "acceptanceMatch": done && (a["exit"] == 0) == (b["exit"] == 0), "exitMatch": done && a["exit"] == b["exit"], "firstDiagnosticMatch": done && same(firstDiag(a), firstDiag(b)), "allDiagnosticsMatch": done && same(a["diagnostics"], b["diagnostics"]), "stdoutMatch": done && a["stdoutSHA256"] == b["stdoutSHA256"], "stderrMatch": done && a["stderrSHA256"] == b["stderrSHA256"], "exactMatch": done && a["exit"] == b["exit"] && a["stdoutSHA256"] == b["stdoutSHA256"] && a["stderrSHA256"] == b["stderrSHA256"]}
}

type differential struct {
	options
	build, report, ref, receipt M
	images, obs, skipped        []M
	inputs                      map[string]M
	profile, exe                string
}

func (d *differential) input(p string) M {
	p = rel(p)
	if m := d.inputs[p]; m != nil {
		return m
	}
	m := id(p)
	d.inputs[p] = m
	return m
}
func (d *differential) record(a, b M, row M) M {
	row["go"] = a
	row["candidate"] = b
	row["comparison"] = comparison(a, b)
	d.obs = append(d.obs, row)
	save(d.file("observations.json"), d.obs)
	return row
}
func (d *differential) pair(n, dir string, argv ...string) M {
	return d.record(observe(path(d.ref), dir, d.timeout, argv...), observe(d.exe, dir, d.timeout, argv...), M{"id": n})
}
func (d *differential) skip(n, why string, extra M) {
	extra["id"] = n
	extra["reason"] = why
	d.skipped = append(d.skipped, extra)
}
func compare(o options) {
	must(o.timeout > 0 && o.timeout <= 900, "timeout")
	fresh(o.out)
	d := &differential{options: o, receipt: id(abs(o.receipt)), build: load(o.receipt), ref: id(abs(o.reference)), inputs: map[string]M{}, skipped: []M{}}
	b := d.build
	must(b["passed"] == true && b["goFrontendInvoked"] == false, "candidate required")
	for _, m := range rows(b["sources"]) {
		d.inputs[verify(m)] = m
	}
	d.input("tools/candidatecheck/comparison.go")
	r := M{"comparisonCompleted": true, "reference": d.ref, "referenceSHA256": d.ref["sha256"], "buildReceipt": path(d.receipt), "buildReceiptSHA256": d.receipt["sha256"], "suite": o.suite, "scope": b["entryScope"], "publicApiChanged": false, "sdkAbiChanged": false, "ciChanged": false, "pushed": false}
	d.report = r
	switch o.mode {
	case "cli-metadata":
		must(len(o.profiles) == 0, "metadata requires all profiles")
		d.images = o.images(b)
		d.metadata()
	case "region-workspaces":
		for _, m := range rows(b["images"]) {
			if len(o.profiles) == 0 || slices.Contains(o.profiles, str(m, "profile")) {
				verify(m)
				d.images = append(d.images, m)
			}
		}
		d.regions()
	default:
		d.profile = "release"
		must(len(o.profiles) <= 1, "select one profile")
		if len(o.profiles) > 0 {
			d.profile = o.profiles[0]
		}
		m := selectImage(b, d.profile)
		d.exe = path(m)
		d.images = []M{m}
		r["candidate"] = id(d.exe)
		r["profile"] = d.profile
		d.input("tools/candidatecheck/commands.json")
		files := strings.Split(strings.TrimSuffix(string(run(".", 120, "git", "ls-files", "-z", "--", "go.mod", "go.sum", "*.go", sdk, "internal/cstdlib", "examples")), "\x00"), "\x00")
		for _, p := range files {
			if !strings.HasPrefix(p, "examples/") || strings.HasSuffix(p, ".go") || filepath.Base(p) == "go.mod" || filepath.Base(p) == "go.sum" {
				d.input(p)
			}
		}
		if o.mode == "go-behavior" {
			d.input(project + "/src/file_cli.fy")
			d.behavior()
		} else {
			d.input("tools/candidatecheck/workspaces.go")
			d.workspaces(files)
		}
	}
	verify(d.ref)
	verify(d.receipt)
	for _, m := range d.images {
		verify(m)
	}
	var inputs []M
	for _, p := range slices.Sorted(maps.Keys(d.inputs)) {
		verify(d.inputs[p])
		inputs = append(inputs, d.inputs[p])
	}
	must(len(d.obs) > 0, "no cases")
	summary := map[string]int{}
	failures := []string{}
	pass := len(d.skipped) == 0
	for _, m := range d.obs {
		for k, v := range m["comparison"].(M) {
			summary[k] += 0
			if v == true {
				summary[k]++
			}
		}
		if m["programContractMatch"] == false {
			failures = append(failures, str(m, "id"))
		}
		if m["goMatchesExpected"] == false || m["candidateMatchesExpected"] == false {
			pass = false
		}
	}
	pass = pass && len(failures) == 0 && summary["exactMatch"] == len(d.obs)
	r["parity"] = pass
	r["cases"] = len(d.obs)
	r["rows"] = d.obs
	r["sourceInputs"] = inputs
	r["summary"] = summary
	r["skipped"] = d.skipped
	r["nativeContractFailures"] = failures
	strict := o.mode == "cli-metadata" || o.mode == "region-workspaces"
	if strict {
		r["passed"] = pass
		r["exactMatches"] = summary["exactMatch"]
		r["exactComparisons"] = summary["exactMatch"]
		r["comparisons"] = len(d.obs)
	}
	save(o.file("receipt.json"), r)
	fmt.Println(o.mode, len(d.obs), "parity", pass)
	must(!strict || pass, "comparison failed")
}
func (d *differential) metadata() {
	b := d.build
	must(b["buildVersion"].(M)["oracle"].(M)["sha256"] == d.ref["sha256"], "version oracle mismatch")
	for _, p := range []string{"internal/diagnostic/catalog.go", "internal/cli/run.go", "go.mod", "go.sum"} {
		d.input(p)
	}
	var codes []string
	cmds := [][]string{{}, {"--help"}, {"--version"}, {"targets"}, {"targets", "--json"}}
	for _, e := range diagnostic.CatalogEntries() {
		must(!slices.Contains(codes, e.Code), "duplicate code")
		codes = append(codes, e.Code)
		cmds = append(cmds, []string{"explain", e.Code})
	}
	must(len(codes) > 0, "empty catalog")
	cmds = append(cmds, []string{"explain"}, []string{"explain", "V9999"}, []string{"explain", "V1003", "extra"})
	cat := M{"codes": codes, "go": runtime.Version(), "os": runtime.GOOS, "arch": runtime.GOARCH}
	if runtime.GOOS == "windows" {
		tool, e := cdriver.ResolveWindowsHostMSVC()
		check(e)
		cat["msvc"] = tool.Version
	}
	save(d.file("catalog.json"), cat)
	dir := d.file("unrelated-workspace")
	put(join(dir, "fairy.toml"), "deliberately invalid manifest\n")
	for _, m := range d.images {
		for _, a := range cmds {
			x := observe(path(d.ref), dir, 30, a...)
			if slices.Equal(a, []string{"--version"}) {
				must(x["stdout"] == b["buildVersion"].(M)["text"], "version drift")
			}
			d.record(x, observe(path(m), dir, 30, a...), M{"profile": m["profile"], "argv": a})
		}
	}
	d.report["schema"] = "fairyc.candidate-cli-metadata-comparison/v1"
	d.report["images"] = d.images
	d.report["diagnosticCodes"] = codes
	d.report["toolchain"] = cat
	d.report["limitations"] = []string{"Source-independent commands only.", "No structure equivalence or fixed-point claim."}
}
func (d *differential) workspace(dir, uid, name string) {
	mkdir(join(dir, "src"))
	put(join(dir, "fairy.toml"), fmt.Sprintf("schema=\"fairyc.manifest/v1\"\n[package]\nuid=\"%s\"\nname=\"%s\"\nversion=\"0.1.0\"\nlanguage=\"fairyc-language/%s\"\nsource=\"src\"\n", uid, name, d.language))
}
func (d *differential) admit(dir string, t int) M {
	if d.language == "21" {
		x := observe(path(d.ref), dir, t, "lock")
		if x["exit"] != 0 {
			return x
		}
	}
	return observe(path(d.ref), dir, t, "check")
}
func (d *differential) fixture(dir string, c M, family string, region bool) []M {
	var sources []M
	seen := map[string]bool{}
	for _, n := range stringsOf(c["sources"]) {
		p, e := filepath.EvalSymlinks(join("spec/fixtures", family, str(c, "sourceRoot"), n))
		check(e)
		must(strings.HasPrefix(rel(p), "spec/fixtures/"), "outside fixture")
		src := maps.Clone(d.input(p))
		raw := read(p)
		if region && n != "main.fy" {
			continue
		}
		if m := regexp.MustCompile(`(?m)^\s*module\s+([A-Za-z0-9_:]+)\s*;`).FindSubmatch(raw); m != nil && !region {
			n = strings.ReplaceAll(string(m[1]), "::", "/") + ".fy"
		}
		must(filepath.IsLocal(n) && !seen[n], "fixture collision")
		seen[n] = true
		write(join(dir, "src", n), raw)
		src["workspacePath"] = n
		sources = append(sources, src)
	}
	return sources
}
func (d *differential) regions() {
	manifest := "spec/fixtures/region/manifest-v1.json"
	d.input(manifest)
	var adaptations []M
	for i, c := range rows(load(manifest)["cases"]) {
		graph := c["packageGraph"]
		must(graph == nil || same(graph, M{"manifest": "../package/manifest-v1.json", "caseId": "pass.package.stdlib-arena-region", "rootNode": "app"}), "unsupported graph")
		names := stringsOf(c["sources"])
		must(slices.Equal(names, []string{"main.fy"}) || slices.Equal(names, []string{"main.fy", "std/alloc.fy"}), "unexpected sources")
		n := str(c, "id")
		dir := d.file(n)
		d.workspace(dir, fmt.Sprintf("compare.region.sdk.case%d", i), "region-sdk")
		d.fixture(dir, c, "region", true)
		adapter := "module fixture_sdk;\nimport std::alloc as alloc;\n"
		put(join(dir, "src/fixture_sdk.fy"), adapter)
		a := M{"id": n, "mainSourceUnchanged": true, "omittedStub": nil, "replacedFixtureGraph": graph, "addedSource": adapter}
		if len(names) == 2 {
			a["omittedStub"] = names[1]
		}
		adaptations = append(adaptations, a)
		setup := d.admit(dir, 180)
		must(setup["timedOut"] == false, "setup timeout")
		l := id(join(dir, "fairy.lock"))
		x := observe(path(d.ref), dir, 180, "check", "--locked")
		expect := c["expect"].(M)
		matches := func(m M) bool {
			if m["timedOut"] == true {
				return false
			}
			if expect["status"] == "pass" {
				return m["exit"] == 0
			}
			diag := rows(expect["diagnostics"])[0]
			p := diag["primary"].(M)
			return m["exit"] == 3 && same(firstDiag(m), M{"source": p["source"], "code": diag["code"], "start": p["startByte"], "end": p["endByte"]})
		}
		for _, image := range d.images {
			y := observe(verify(image), dir, 180, "check", "--locked")
			d.record(x, y, M{"id": n, "profile": image["profile"], "expectation": expect, "goMatchesExpected": matches(x), "candidateMatchesExpected": matches(y)})
			verify(image)
		}
		verify(l)
	}
	d.report["schema"] = "fairyc.candidate-region-workspace-comparison/v1"
	d.report["candidateImages"] = d.images
	d.report["adaptations"] = adaptations
	d.report["scope"] = "Stable check with real SDK and original main.fy bytes and primary spans"
	d.report["originFactsCompared"] = false
	d.report["nativeExecution"] = false
}
