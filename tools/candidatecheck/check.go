package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed check-cli.json identified-check.json loop-control.json starter-cli.json
var checkCases embed.FS

func init() {
	actions["check-cli"] = checkCLI
	actions["identified-check"] = checkCLI
	actions["loop-control"] = loopControl
	actions["starter-cli"] = starterCLI
}
func corpus(mode string) [][]any {
	b, e := checkCases.ReadFile(mode + ".json")
	check(e)
	var c [][]any
	check(json.Unmarshal(b, &c))
	return c
}
func stringsOf(v any) []string {
	r := []string{}
	for _, a := range v.([]any) {
		r = append(r, a.(string))
	}
	return r
}
func inventory(root string, times bool) map[string]M {
	r := map[string]M{}
	check(filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if p == root {
			return nil
		}
		rel, e := filepath.Rel(root, p)
		check(e)
		name := filepath.ToSlash(rel)
		m := M{"path": name}
		switch {
		case d.Type()&os.ModeSymlink != 0 && !times:
			target, e := os.Readlink(p)
			check(e)
			if !filepath.IsAbs(target) {
				target = join(filepath.Dir(p), target)
			}
			target, e = filepath.Rel(root, target)
			check(e)
			m["kind"] = "link"
			m["target"] = target
		case d.IsDir():
			if times {
				return nil
			}
			m["kind"] = "directory"
		default:
			st, e := os.Stat(p)
			check(e)
			m["kind"] = "file"
			m["sha256"] = sha(p)
			m["bytes"] = st.Size()
			if times {
				m["modifiedNS"] = st.ModTime().UnixNano()
			}
		}
		r[name] = m
		return nil
	}))
	return r
}
func hashes(inv map[string]M) map[string]string {
	r := map[string]string{}
	for n, m := range inv {
		r[n] = str(m, "sha256")
	}
	return r
}
func legacyDigest(inv map[string]M) string {
	h := hashes(inv)
	var pairs []string
	for _, p := range slices.Sorted(maps.Keys(h)) {
		pairs = append(pairs, strconv.QuoteToASCII(p)+": "+strconv.Quote(h[p]))
	}
	return sum([]byte("{" + strings.Join(pairs, ", ") + "}"))
}
func (o options) selected(n string) bool { return len(o.cases) == 0 || slices.Contains(o.cases, n) }
func checkCLI(o options) {
	must(regexp.MustCompile(`^[a-zA-Z0-9-]+$`).MatchString(o.label) && strings.Trim(o.label, "-") != "", "invalid label")
	dir := o.file(o.label)
	mkdir(o.out)
	check(os.Mkdir(dir, 0755))
	image := id(abs(o.image))
	all := corpus(o.mode)
	var selected []string
	for _, c := range all {
		n := c[0].(string)
		if o.selected(n) {
			selected = append(selected, n)
		}
	}
	must(len(selected) > 0 && (len(o.cases) == 0 || len(selected) == len(o.cases) && len(slices.Compact(slices.Sorted(slices.Values(o.cases)))) == len(o.cases)), "unknown or repeated case")
	oracles := map[string]M{}
	if o.reference != "" {
		for _, m := range rows(load(o.reference)["cases"]) {
			oracles[str(m, "name")] = m
		}
	}
	var obs []M
	r := M{"schema": "fairyc.candidate-check-process/v1", "image": image, "passed": true}
	if o.mode == "identified-check" {
		r["schema"] = "fairyc.candidate-identified-check/v1"
		r["lockCompiler"] = id(abs(o.compiler))
		r["selectedCases"] = selected
		r["allCases"] = len(all)
		r["comparison"] = "exact stdout, status and first diagnostic or complete unsupported diagnostics; locked bytes/mtime unchanged"
	}
	for _, c := range all {
		n := c[0].(string)
		if !o.selected(n) {
			continue
		}
		if o.reference != "" {
			must(oracles[n] != nil, "missing oracle ", n)
		}
		cwd := join(dir, n)
		var row M
		if o.mode == "identified-check" {
			row = o.identified(cwd, c, oracles[n])
		} else {
			row = o.basicCheck(cwd, c, oracles[n])
		}
		if row["matched"] == false {
			r["passed"] = false
		}
		obs = append(obs, row)
		r["cases"] = obs
		save(join(dir, "observations.json"), r)
	}
	verify(image)
	must(r["passed"] == true, "check comparison failed")
}
func (o options) identified(cwd string, c []any, oracle M) M {
	n, status, code := c[0].(string), int(c[1].(float64)), c[3].(string)
	put(join(cwd, "fairy.toml"), "schema='fairyc.manifest/v1'\n[package]\nuid='example.identified.check'\nname='identified-check'\nversion='1.0.0'\nlanguage='fairyc-language/"+o.language+"'\nsource='src'\n")
	for k, b := range c[2].(M) {
		put(join(cwd, "src", k+".fy"), "module "+k+"; // 한글\r\n"+b.(string))
	}
	if o.language == "21" {
		run(cwd, 120, abs(o.compiler), "lock")
	}
	execute(cwd, 120, nil, abs(o.compiler), "check").want(status)
	before := inventory(cwd, true)
	must(before["fairy.lock"] != nil, "missing lock")
	x := execute(cwd, 240, nil, abs(o.image), "check", "--locked")
	must(same(before, inventory(cwd, true)), "locked input mutation")
	diag := string(x.diag)
	m := regexp.MustCompile(`(?m)^(.+?):([0-9]+):([0-9]+): (E[0-9]{4}):.*?\[bytes ([0-9]+)\.\.([0-9]+)`).FindStringSubmatch(diag)
	var first []string
	if m != nil {
		first = m[1:]
	}
	unsupported := []string{}
	if strings.HasPrefix(diag, "fairyc: semantic subset does not support ") {
		unsupported = strings.Split(strings.TrimSuffix(strings.ReplaceAll(diag, "\r\n", "\n"), "\n"), "\n")
	}
	row := M{"name": n, "exit": x.code, "stdout": string(x.out), "stderr": diag, "seconds": x.elapsed, "firstDiagnostic": first, "unsupportedDiagnostics": unsupported, "inputs": hashes(before), "expectedExit": status, "expectedCode": code}
	match := x.code == status && (code == "" || first != nil && first[3] == code)
	if oracle != nil {
		for _, k := range []string{"inputs", "stdout", "firstDiagnostic", "unsupportedDiagnostics"} {
			match = match && same(row[k], oracle[k])
		}
	}
	row["matched"] = match
	return row
}
func (o options) basicCheck(cwd string, c []any, oracle M) M {
	n, base, args := c[0].(string), c[1].(string), stringsOf(c[2])
	if base != "" {
		check(os.CopyFS(cwd, os.DirFS(join(abs(o.fixtures), base))))
	} else {
		mkdir(cwd)
	}
	p := join(cwd, "fairy.lock")
	switch c[3] {
	case "delete-lock":
		check(os.Remove(p))
	case "noncanonical-lock":
		write(p, append(read(p), 10))
	case "invalid-lock":
		put(p, "{bad lock}\n")
	case "source":
		file := join(cwd, c[4].(string))
		write(file, append(read(file), c[5].(string)...))
	}
	before := inventory(cwd, true)
	x := execute(cwd, 90, nil, append([]string{abs(o.image)}, args...)...)
	must(x.code >= 0, "process failure ", x.err)
	after := inventory(cwd, true)
	paths := []string{}
	union := maps.Clone(before)
	maps.Copy(union, after)
	for k := range union {
		if !same(before[k], after[k]) {
			must(k == "fairy.lock", "changed ", k)
			paths = append(paths, k)
		}
	}
	invoke := slices.Contains([]string{"UnknownFlag", "RepeatedLocked", "Positional"}, n)
	if slices.Contains(args, "--locked") || invoke || n == "Lexical" || n == "Syntax" || n == "MissingManifest" {
		must(len(paths) == 0, "read-only check mutated lock")
	}
	comparison := "complete"
	if !c[6].(bool) {
		comparison = "package-prefix"
	}
	if invoke {
		comparison = "invocation-first-line"
	}
	diag := string(x.diag)
	row := M{"name": n, "argv": args, "exit": x.code, "stdout": string(x.out), "stderr": diag, "seconds": x.elapsed, "diagnosticComparison": comparison, "inputSHA256": legacyDigest(before), "changedPaths": paths, "lockSHA256": after["fairy.lock"]["sha256"]}
	if oracle != nil {
		match := diag == oracle["stderr"]
		if invoke {
			match = strings.SplitN(diag, "\n", 2)[0] == strings.SplitN(str(oracle, "stderr"), "\n", 2)[0]
		} else if comparison == "package-prefix" {
			match = strings.HasPrefix(diag, "fairyc: package workspace failure: ")
		}
		for _, k := range []string{"exit", "stdout", "inputSHA256", "lockSHA256"} {
			match = match && same(row[k], oracle[k])
		}
		row["matched"] = match
	}
	return row
}

var diagPattern = regexp.MustCompile(`(E\d{4}).*?\[bytes (\d+)\.\.(\d+)`)

func asInt(s string) int { v, e := strconv.Atoi(s); check(e); return v }
func loopControl(o options) {
	tools := M{"candidate": id(abs(o.candidate)), "reference": id(abs(o.reference))}
	src := []M{id(project + "/src/module_unit_loop_control.fy"), id(project + "/src/module_unit_value_collect.fy"), id(project + "/src/project_check_text.fy"), id("tools/candidatecheck/check.go"), id("tools/candidatecheck/loop-control.json")}
	r := M{"schema": "fairyc.candidate-loop-control/v1", "passed": false, "tools": tools, "sourceInputs": src, "pushed": false}
	var all []M
	for i, c := range corpus(o.mode) {
		dir := o.file(c[0].(string))
		put(join(dir, "fairy.toml"), fmt.Sprintf("schema = \"fairyc.manifest/v1\"\n[package]\nuid = \"fixture.loop.case%d\"\nname = \"loop-fixture\"\nversion = \"0.1.0\"\nlanguage = \"fairyc-language/%s\"\nsource = \"src\"\n", i, o.language))
		source := join(dir, "src/main.fy")
		put(source, "module main;"+c[1].(string))
		var obs []M
		for _, engine := range []string{"candidate", "reference"} {
			x := execute(dir, 60, nil, path(tools[engine].(M)), "check")
			ds := []M{}
			for _, m := range diagPattern.FindAllStringSubmatch(string(x.diag), -1) {
				ds = append(ds, M{"code": m[1], "start": asInt(m[2]), "end": asInt(m[3])})
			}
			obs = append(obs, M{"engine": engine, "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag), "diagnostics": ds})
		}
		all = append(all, M{"name": c[0], "sourceSHA256": sha(source), "expectedCode": c[2], "observations": obs})
		r["cases"] = all
		save(o.file("receipt.json"), r)
		for _, m := range obs {
			d := m["diagnostics"].([]M)
			if c[2] == nil {
				must(m["exit"] == 0 && len(d) == 0, m)
			} else {
				must(m["exit"] == 3 && len(d) > 0 && d[0]["code"] == c[2] && same(d[0], obs[0]["diagnostics"].([]M)[0]), m)
			}
		}
	}
	checkTools(tools)
	for _, m := range src {
		verify(m)
	}
	r["passed"] = true
	save(o.file("receipt.json"), r)
}
func (o options) images(build M) []M {
	must(build["passed"] == true && build["goFrontendInvoked"] == false && build["commandsOnly"] != true && build["compilerOnly"] != true, "full candidate required")
	var r []M
	for _, m := range rows(build["images"]) {
		if len(o.profiles) == 0 || slices.Contains(o.profiles, str(m, "profile")) {
			verify(m)
			r = append(r, m)
		}
	}
	must(len(r) > 0, "no images")
	return r
}
func starterCLI(o options) {
	fresh(o.out)
	b := load(o.receipt)
	images := o.images(b)
	ref := id(abs(o.reference))
	inputs := append(rows(b["sources"]), id("tools/candidatecheck/check.go"), id("tools/candidatecheck/starter-cli.json"))
	for _, m := range inputs {
		verify(m)
	}
	var obs []M
	for _, image := range images {
		for _, c := range corpus(o.mode) {
			name, args := c[0].(string), stringsOf(c[1])
			var results []M
			for i, m := range []M{ref, image} {
				root := join(o.out, str(image, "profile"), name, []string{"go", "candidate"}[i])
				if name == "unicode-parent" {
					root = join(root, "프로젝트 한글")
				}
				mkdir(root)
				dst := join(root, "hello")
				switch name {
				case "existing-file":
					put(dst, "foreign-file")
				case "existing-directory":
					put(join(dst, "keep"), "foreign-file")
				case "live-directory-link", "dangling-directory-link":
					p := join(root, "referent")
					mkdir(p)
					check(os.Symlink("referent", dst))
					if name == "dangling-directory-link" {
						check(os.Remove(p))
					}
				case "dangling-file-link":
					check(os.Symlink("missing", dst))
				case "repeated":
					run(root, 30, append([]string{path(m)}, args...)...)
				}
				before := inventory(root, false)
				x := execute(root, 30, nil, append([]string{path(m)}, args...)...)
				after := inventory(root, false)
				must(x.code >= 0, x.err)
				if name == "fresh" || name == "unicode-parent" {
					x.clean()
					var files []string
					for k, v := range after {
						if v["kind"] == "file" {
							files = append(files, k)
						}
					}
					slices.Sort(files)
					must(same(files, []string{"hello/.gitignore", "hello/README.md", "hello/fairy.toml", "hello/src/main.fy", "hello/tests/main.fy"}), files)
				} else if name != "help" {
					must(x.code != 0 && same(before, after), "changed existing entries ", name)
				}
				entries := []M{}
				for _, k := range slices.Sorted(maps.Keys(after)) {
					entries = append(entries, after[k])
				}
				results = append(results, M{"exit": x.code, "stdout": string(x.out), "stderr": string(x.diag), "entries": entries})
			}
			exact := same(results[0], results[1])
			obs = append(obs, M{"profile": image["profile"], "case": name, "argv": args, "go": results[0], "candidate": results[1], "exact": exact})
			save(o.file("observations.json"), obs)
			must(exact, "starter mismatch ", name)
		}
	}
	verify(ref)
	for _, m := range append(inputs, images...) {
		verify(m)
	}
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-starter-cli/v1", "passed": true, "sourceInputs": inputs, "reference": ref, "images": images, "observations": obs, "sdkAbiChanged": false, "ciChanged": false, "pushed": false})
}
