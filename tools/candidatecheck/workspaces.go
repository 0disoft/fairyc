package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (d *differential) commands(dir string) {
	for i, argv := range decode(commandData)[d.mode].([]any) {
		n := fmt.Sprintf("cli-%d", i)
		if d.selected(n) {
			row := d.pair(n, dir, stringsOf(argv)...)
			row["family"] = "cli"
		}
	}
}
func (d *differential) behavior() {
	d.input("tools/candidatecheck/workspaces.go")
	d.report["schema"] = "fairyc.candidate-go-behavior-comparison/v1"
	d.report["structureEquivalenceChecked"] = false
	if d.suite == "cli" {
		dir := d.file("semantic/cli")
		d.workspace(dir, "compare.semantic.case0", "behavior-fixture")
		put(join(dir, "src/main.fy"), "module main;fn i32 main(){return 0;}\n")
		d.admit(dir, d.timeout)
		d.commands(dir)
		return
	}
	must(d.suite == "check" || d.suite == "run", "invalid suite")
	all := []string{"semantic", "resource", "region", "result", "mir", "c-emission"}
	families := d.families
	if len(families) == 0 {
		families = all
		if d.suite == "run" {
			families = all[5:]
		}
	}
	for _, f := range families {
		must(slices.Contains(all, f), "unknown family")
		file := "manifest-v0.json"
		if f == "region" {
			file = "manifest-v1.json"
		}
		p := join("spec/fixtures", f, file)
		d.input(p)
		for i, c := range rows(load(p)["cases"]) {
			n := str(c, "id")
			if !d.selected(n) {
				continue
			}
			if c["packageGraph"] != nil {
				d.skip(n, "direct fixture packageGraph requires a separate workspace adapter", M{"family": f})
				continue
			}
			exp := c["expect"].(M)
			if d.suite == "run" && (c["entry"] != "main::main" || exp["status"] != "pass") {
				d.skip(n, "no passing main::main native entry", M{"family": f})
				continue
			}
			dir := join(d.out, f, n)
			d.workspace(dir, fmt.Sprintf("compare.%s.case%d", strings.ReplaceAll(f, "-", ""), i), "behavior-fixture")
			inputs := d.fixture(dir, c, f, false)
			x := d.admit(dir, d.timeout)
			if x["exit"] == 0 {
				x = observe(path(d.ref), dir, d.timeout, d.suite, "--locked")
			} else if d.suite == "run" {
				d.skip(n, "Go workspace admission fails", M{"family": f, "observation": x})
				continue
			}
			y := observe(d.exe, dir, d.timeout, d.suite, "--locked")
			applies := d.suite == "check" && slices.Contains(all[:4], f)
			var match any
			if applies {
				ok := (x["exit"] == 0) == (exp["status"] == "pass")
				if ds, has := exp["diagnostics"]; has && len(rows(ds)) > 0 {
					ok = ok && firstDiag(x)["code"] == rows(ds)[0]["code"]
				}
				match = ok
			}
			d.record(x, y, M{"family": f, "id": n, "suite": d.suite, "sources": inputs, "fixtureExpectation": exp, "fixtureExpectationApplicable": applies, "goMatchesFixture": match})
		}
	}
}
func (d *differential) filesystem(dir string) {
	tmp, e := os.MkdirTemp(abs(".cache"), "fy-fs-")
	check(e)
	defer os.RemoveAll(tmp)
	record := func(label string, obs []M, code int) bool {
		ok := obs[0]["exit"] == code && obs[1]["exit"] == code && obs[0]["timedOut"] == false && obs[1]["timedOut"] == false
		d.record(obs[0], obs[1], M{"id": "std_fs_quickstart/" + label, "expectedExit": code, "programContractMatch": ok})
		return ok
	}
	for _, p := range profiles() {
		args := []string{"build", "--locked"}
		if p == "release" {
			args = []string{"build", "--release", "--locked"}
		}
		var built, executed []M
		var dirs []string
		for i, exe := range []string{path(d.ref), d.exe} {
			home := join(tmp, p, []string{"go", "candidate"}[i])
			check(os.CopyFS(home, os.DirFS(dir)))
			dirs = append(dirs, join(home, "build"))
			built = append(built, observe(exe, home, d.timeout, args...))
		}
		if !record("build-"+p, built, 0) {
			continue
		}
		for _, home := range dirs {
			ro := join(home, "fairyc-std-fs-read-only-metadata.tmp")
			put(ro, "metadata")
			check(os.Chmod(ro, 0444))
			func() {
				defer func() { check(os.Chmod(ro, 0666)) }()
				link := join(home, "fairyc-std-fs-hard-link-metadata.tmp")
				put(link, "metadata")
				check(os.Link(link, join(home, "fairyc-std-fs-hard-link-metadata-alias.tmp")))
				executed = append(executed, observe(join(home, "std-fs-quickstart.exe"), home, d.timeout))
			}()
		}
		record("execute-built-"+p, executed, 42)
	}
}
func (d *differential) workspaces(files []string) {
	d.report["schema"] = "fairyc.candidate-go-workspace-comparison/v1"
	d.report["note"] = "Run status is a program status. Check/build status is a compiler status. No timing or IR equality claim."
	copyExample := func(n string) string {
		dir := d.file(n)
		prefix := "examples/" + n + "/"
		for _, p := range files {
			if s, ok := strings.CutPrefix(p, prefix); ok {
				d.input(p)
				write(join(dir, s), read(p))
			}
		}
		return dir
	}
	if d.suite == "cli" {
		dir := copyExample("workspace_quickstart")
		must(d.admit(dir, d.timeout)["exit"] == 0, "workspace admission")
		d.commands(dir)
		return
	}
	must(d.suite == "examples", "invalid suite")
	native := stringsOf(decode(commandData)["native"])
	pp, e := filepath.Glob("examples/*/fairy.toml")
	check(e)
	for _, p := range pp {
		n := filepath.Base(filepath.Dir(p))
		if !d.selected(n) {
			continue
		}
		if n == "lexer_candidate" {
			d.skip(n, "compiler self-source is a separate bootstrap/fixed-point gate", M{})
			continue
		}
		dir := copyExample(n)
		x := d.admit(dir, d.timeout)
		if x["exit"] != 0 {
			d.skip(n, "Go cannot admit this shipped workspace", M{"go": x})
			continue
		}
		r := d.pair(n+"/check", dir, "check", "--locked")
		if !slices.Contains(native, n) {
			continue
		}
		if r["candidate"].(M)["exit"] != 0 {
			d.skip(n+"/native", "candidate workspace check fails", M{})
			continue
		}
		if n == "std_fs_quickstart" {
			d.filesystem(dir)
			continue
		}
		d.pair(n+"/run", dir, "run", "--locked")
		if slices.Contains([]string{"workspace_quickstart", "std_io_scalar_quickstart", "std_vec_quickstart"}, n) {
			d.pair(n+"/run-release", dir, "run", "--release", "--locked")
			d.pair(n+"/build", dir, "build", "--locked")
			d.pair(n+"/build-release", dir, "build", "--release", "--locked")
		}
	}
}
