package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func init() { actions["file-cli"] = fileCLI }

type fileRun struct {
	image, dir string
	runs       observations
}

func projectRelative(p string) string {
	s, e := filepath.Rel(abs(project), p)
	check(e)
	must(filepath.IsLocal(s), s)
	return s
}
func unchanged(p, src string) M {
	before, after := sum([]byte(src)), sha(p)
	must(before == after, "input changed: ", p)
	return M{"path": p, "beforeSHA256": before, "afterSHA256": after, "bytes": len(src)}
}
func (r *fileRun) observe(name, mode, p, src string, relative bool) M {
	arg := p
	if relative {
		arg = projectRelative(p)
	}
	m := r.runs.call(name, 60, nil, r.image, "--"+mode+"-file", arg)
	m["input"] = unchanged(p, src)
	return m
}

var fileModes = map[string]string{"tokens": "tokens", "names": "check-names", "types": "check-types", "hir": "hir", "mir": "mir", "declarations": "declarations", "modules": "check-modules"}

func (r *fileRun) verifyFiles(k string, fixtures []M) fields {
	if k == "modules" {
		return r.modules(fixtures)
	}
	c := fields{"accepted": 0, "unchangedFiles": len(fixtures)}
	for _, name := range strings.Fields(map[string]string{"tokens": "diagnosticCases limitCases", "names": "bindingReferences unresolved duplicate unsupported limits", "types": "errors unsupported limits", "declarations": "syntaxErrors lexicalErrors limits", "hir": "rejected", "mir": "returns traps deferred differential contractGoldens"}[k]) {
		c[name] = 0
	}
	switch k {
	case "hir", "mir":
		c["fixtures"] = len(fixtures)
	case "tokens":
		c["fileCases"] = len(fixtures)
	default:
		c["files"] = len(fixtures)
	}
	for i, f := range fixtures {
		src := string(unhex(str(f, "inputHex")))
		name := str(f, "name")
		filename := fmt.Sprintf("%s-%d.fy", k, i)
		label := k + "-" + name
		if k == "tokens" {
			filename = fmt.Sprintf("%d.fy", i)
			label = name
		}
		relArg := false
		switch {
		case i == 3 && k == "tokens":
			filename = "한글 소스.fy"
			relArg = true
		case i == 1 && k == "declarations":
			filename = "한글 선언.fy"
			relArg = true
		case i == 1 && k == "names":
			filename = "한글 이름.fy"
		case i == 12 && k == "types":
			filename = "한글 타입.fy"
		}
		p := join(r.dir, filename)
		put(p, src)
		m := r.observe(label, fileModes[k], p, src, relArg)
		arg := p
		if relArg {
			arg = projectRelative(p)
		}
		switch k {
		case "tokens":
			c[compareTokens(f, m, arg, src)]++
		case "declarations":
			c[compareDecls(f, m, arg, src)]++
		case "names":
			b := r.observe("bindings-"+name, "bindings", p, src, false)
			c["bindingFiles"]++
			if f["outcome"] == "pass" {
				exactCLI(m, 0, "names ok\n", "")
				succeeds(b)
				c["bindingReferences"] += checkBindings(str(b, "stdout"), src, f)
				c["accepted"]++
				continue
			}
			rejected(m)
			exactCLI(b, 2, "", str(m, "stderr"))
			if truth(f["expected"]) {
				e := f["expected"].(M)
				exactCLI(m, 2, "", expectedLine(p, src, str(e, "message"), span{number(e, "start"), number(e, "end")})+"\n")
				c[str(f, "outcome")]++
			} else {
				msg, _ := fileDiagnostic(m, p, src)
				if f["outcome"] == "unsupported" {
					must(msg == "unsupported name-check syntax", m)
					c["unsupported"]++
				} else {
					must(msg == "name-check limit", m)
					c["limits"]++
				}
			}
		case "types":
			switch f["outcome"] {
			case "pass":
				exactCLI(m, 0, "types ok\n", "")
				c["accepted"]++
			case "error":
				checkSemantic(f, m, k, p, src, "")
				c["errors"]++
			case "limit", "unsupported":
				msg, b := fileDiagnostic(m, p, src)
				must(msg == f["message"], m)
				if f["outcome"] == "limit" {
					must(b == (span{0, len(src)}), m)
					c["limits"]++
				} else {
					c["unsupported"]++
				}
			default:
				panic(name)
			}
		case "hir":
			if f["outcome"] == "pass" {
				compareHIR(f, m, false)
				c["accepted"]++
			} else {
				checkSemantic(f, m, k, p, src, "")
				c["rejected"]++
			}
		case "mir":
			if f["admitted"] != true {
				exactCLI(m, 2, "", "error: invalid or unsupported MIR input\n")
				c["deferred"]++
				continue
			}
			compareMIR(f, m, false)
			c["accepted"]++
			c["differential"]++
			if m["mirObservation"].(M)["Kind"] == "trap" {
				c["traps"]++
			} else {
				c["returns"]++
			}
		}
	}
	return c
}
func (r *fileRun) controls(k, mode string) {
	usage := str(fileSpec, "USAGE")
	bad := "error: input file read failed\n"
	over := join(r.dir, "oversize.fy")
	put(over, strings.Repeat("a", 65537))
	digest := sha(over)
	prefix := k + "-"
	if k == "tokens" {
		prefix = ""
	}
	opt := "--" + mode + "-file"
	for _, x := range []struct {
		name, err string
		args      []string
	}{
		{"missing-argument", usage, []string{opt}}, {"unknown-option", usage, []string{"--unknown"}}, {"extra-argument", usage, []string{opt, "a", "b"}},
		{"missing-file", bad, []string{opt, join(r.dir, "missing.fy")}}, {"directory", bad, []string{opt, r.dir}}, {"empty-path", bad, []string{opt, ""}},
		{"path-limit", "error: file path limit (4095 UTF-8 bytes)\n", []string{opt, strings.Repeat("a", 4096)}}, {"source-limit-exceeded", "error: source limit (65536 bytes)\n", []string{opt, over}}} {
		exactCLI(r.runs.call(prefix+x.name, 60, nil, append([]string{r.image}, x.args...)...), 2, "", x.err)
		must(sha(over) == digest, over)
	}
	if k == "tokens" || k == "declarations" {
		return
	}
	for _, x := range [][2]string{{"module main", ":1:12: error: expected ; (bytes 11..11)\n"}, {"module main;\xff", ":1:13: error: E0001 (bytes 12..13)\n"}} {
		p := join(r.dir, prefix+"malformed.fy")
		put(p, x[0])
		exactCLI(r.observe(prefix+"malformed", mode, p, x[0], false), 2, "", p+x[1])
	}
}
func fileCLI(o options) {
	compiler, receipt := abs(o.compiler), abs(o.receipt)
	report := M{"schema": "fairyc.lexer-file-cli-verification/v1", "compiler": id(compiler)}
	o.refs["tokens"] = abs(o.reference)
	refs := map[string][]M{}
	for k := range fileModes {
		tag := k + "Reference"
		schema := k
		if k == "tokens" {
			tag = "reference"
			schema = "lexer"
		}
		report[tag] = nil
		if p := o.refs[k]; p != "" {
			d := load(p)
			must(d["schema"] == "fairyc."+schema+"-file-oracle/v1" && truth(d["fixtures"]), p)
			refs[k] = rows(d["fixtures"])
			report[tag] = id(p)
		}
	}
	var common observations
	for _, args := range [][]string{{"--version"}, {"check"}, {"check", "--locked"}} {
		m := common.call("compiler "+strings.Join(args, " "), 60, nil, append([]string{compiler}, args...)...)
		must(m["exit"] == 0, m)
	}
	report["common"] = common
	build := abs(join(project, "build"))
	mkdir(build)
	dir, e := os.MkdirTemp(build, "file-cli-")
	check(e)
	defer os.RemoveAll(dir)
	image := join(build, "lexer-candidate")
	if runtime.GOOS == "windows" {
		image += ".exe"
	}
	var profiles []M
	for _, profile := range []string{"dev", "release"} {
		r := fileRun{image: image, dir: dir}
		args := []string{compiler, "build"}
		if profile == "release" {
			args = append(args, "--release")
		}
		m := r.runs.call("build", 60, nil, append(args, "--locked")...)
		must(m["exit"] == 0, m)
		saved := join(filepath.Dir(receipt), profile+filepath.Ext(image))
		write(saved, read(image))
		check(os.Chmod(saved, 0755))
		stats := M{"profile": profile, "passed": true, "imagePath": saved, "imageSHA256": sha(saved)}
		keys := []string{"tokens", "declarations", "names", "types", "modules", "hir", "mir"}
		for _, k := range keys {
			if refs[k] == nil {
				stats[k] = nil
				continue
			}
			c := r.verifyFiles(k, refs[k])
			if k == "tokens" {
				for key, n := range c {
					stats[key] = n
				}
			} else {
				stats[k] = c
			}
		}
		for _, k := range keys {
			if refs[k] != nil && k != "modules" {
				r.controls(k, fileModes[k])
				if k == "names" {
					r.controls(k, "bindings")
				}
			}
		}
		exactCLI(r.runs.call("help", 60, nil, image, "--help"), 0, str(fileSpec, "USAGE")+"       lexer-candidate --help\nNo arguments: private binary stdin protocol.\n", "")
		exactCLI(r.runs.call("legacy-empty-stdin", 60, nil, image), 0, "", "")
		exactCLI(r.runs.call("legacy-empty-frame", 60, []byte{0, 0, 0}, image), 0, "1 0 0 0 0 0 ", "")
		exactCLI(r.runs.call("legacy-invalid-frame", 60, []byte{4}, image), 8, "", "")
		raw := strings.TrimSuffix(receipt, filepath.Ext(receipt)) + "." + profile + ".json"
		save(raw, M{"profile": profile, "runs": r.runs})
		stats["cliExecutions"], stats["raw"], stats["rawSHA256"] = len(r.runs)-1, raw, sha(raw)
		profiles = append(profiles, stats)
	}
	paths := []string{project + "/fairy.toml", project + "/fairy.lock", project + "/samples/modules.txt", "tools/candidatecheck/cases/filecli.json", "tools/candidatecheck/cases/ir.json"}
	for _, pat := range []string{project + "/src/*.fy", project + "/samples/*.fy", project + "/tests/*.fy", "tools/candidatecheck/*.go"} {
		paths = append(paths, glob(pat)...)
	}
	var sources []M
	for _, p := range paths {
		s, e := filepath.Rel(project, p)
		check(e)
		sources = append(sources, M{"path": s, "sha256": sha(p)})
	}
	report["sources"], report["profiles"] = sources, profiles
	save(receipt, report)
	fmt.Println("PASS", receipt)
}
