package main

import (
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

func init() {
	for _, k := range []string{"nominal", "nominal-hir", "nominal-mir"} {
		actions[k] = nominalCLI
	}
}

type observations []M

func (r *observations) call(name string, timeout int, stdin []byte, args ...string) M {
	x := execute(project, timeout, stdin, args...)
	must(x.err == nil || isExit(x.err), name, x.err)
	m := M{"case": name, "argv": args, "cwd": abs(project), "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag)}
	if len(stdin) > 0 {
		m["stdinHex"] = hex.EncodeToString(stdin)
	}
	*r = append(*r, m)
	return m
}
func exactCLI(m M, code int, out, err string) {
	must(m["exit"] == code && m["stdout"] == out && m["stderr"] == err, m)
}
func rejected(m M) { must(m["exit"] == 2 && m["stdout"] == "" && m["stderr"] != "", m) }
func where(src string, start int) (int, int) {
	prefix := strings.ReplaceAll(strings.ReplaceAll(src[:start], "\r\n", "\n"), "\r", "\n")
	return strings.Count(prefix, "\n") + 1, len(prefix) - strings.LastIndexByte(prefix, '\n')
}

var diagnosticLine = regexp.MustCompile("^(.+):([0-9]+):([0-9]+): error: ([^\\r\\n]+) \\(bytes ([0-9]+)\\.\\.([0-9]+)\\)\\n$")

func fileDiagnostic(m M, p, src string) (string, span) {
	rejected(m)
	a := diagnosticLine.FindStringSubmatch(str(m, "stderr"))
	must(a != nil && p == a[1], m)
	start, end := asInt(a[5]), asInt(a[6])
	must(start < end && end <= len(src), m)
	l, c := where(src, start)
	must(l == asInt(a[2]) && c == asInt(a[3]), m)
	return a[4], span{start, end}
}
func pair(o options) []string {
	must(len(o.imagesList) == 2, "repeat --images for development and release")
	return []string{abs(o.imagesList[0]), abs(o.imagesList[1])}
}
func nominalCLI(o options) {
	images := pair(o)
	ref := load(o.reference)
	dir := filepath.Dir(abs(o.receipt))
	kind := o.mode
	if kind == "nominal" {
		kind = "nominal-types"
	}
	must(ref["schema"] == "fairyc."+kind+"-oracle/v1" && truth(ref["fixtures"]), kind)
	var runs observations
	counts := fields{"semanticComparisons": 0, "candidateLayoutRejections": 0, "candidateValueRejections": 0, "cAccepted": 0, "hirAccepted": 0, "mirAccepted": 0}
	observe := func(name, src, image, mode string) M {
		must(filepath.Base(name) == name, name)
		p := join(dir, name+".fy")
		put(p, src)
		digest := sha(p)
		m := runs.call(name, 30, nil, image, "--"+mode+"-file", p)
		m["inputSHA256"], m["unchanged"] = digest, digest == sha(p)
		must(m["unchanged"] == true, m)
		return m
	}
	for _, f := range rows(ref["fixtures"]) {
		src := string(unhex(str(f, "inputHex")))
		name := str(f, "name")
		for _, image := range images {
			switch kind {
			case "nominal-hir":
				compareHIR(f, observe(name, src, image, "hir"), true)
			case "nominal-mir":
				compareMIR(f, observe(name, src, image, "mir"), true)
			default:
				m := observe(name, src, image, "check-types")
				if f["outcome"] == "pass" {
					exactCLI(m, 0, "types ok\n", "")
				} else {
					fileDiagnostic(m, join(dir, name+".fy"), src)
				}
				facts := truth(f["diagnostics"]) || truth(f["unsupported"])
				switch f["outcome"] {
				case "candidate-layout-rejection":
					must(!facts && strings.Contains(str(m, "stderr"), "recursive value type"), m)
					counts["candidateLayoutRejections"]++
				case "candidate-value-rejection":
					must(!facts && strings.Contains(str(m, "stderr"), "invalid nominal type"), m)
					counts["candidateValueRejections"]++
				default:
					must(f["outcome"] == "pass" || f["outcome"] == "error" && facts, name)
					counts["semanticComparisons"]++
				}
			}
		}
	}
	result := M{"passed": true, "images": ids(images), "reference": id(abs(o.reference)), "sources": ids(glob("tools/candidatecheck/*.go"))}
	if kind == "nominal-types" {
		kind = "nominal-type"
		for _, image := range images {
			for _, mode := range []string{"hir", "mir", "c"} {
				m := observe("backend-boundary", "module main;struct Pair{i32 x;}fn i32 main(){return Pair{.x=1}.x;}", image, mode)
				succeeds(m)
				prefix := "fairyc.nominal-" + mode + "/v1\n"
				if mode == "c" {
					prefix = "/* fairyc.candidate-nominal-c/v1;"
				}
				must(strings.HasPrefix(str(m, "stdout"), prefix), m)
				counts[mode+"Accepted"]++
			}
		}
		result["counts"] = counts
		result["scriptSHA256"] = sha("tools/candidatecheck/nominal.go")
	} else {
		result["semanticComparisons"] = len(runs)
	}
	result["schema"], result["runs"] = "fairyc."+kind+"-cli-verification/v1", runs
	save(o.receipt, result)
	fmt.Println("PASS", kind, len(runs))
}
