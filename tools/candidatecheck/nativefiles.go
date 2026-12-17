package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/0disoft/fairyc/internal/nativechecks"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func init() { actions["c-files"] = cFiles }
func tuples(x any) (out [][]any) {
	for _, a := range x.([]any) {
		out = append(out, a.([]any))
	}
	return
}
func nativeJobs(dir, runner string, jobs []M, runs *observations, timeout int) ([]M, M) {
	req, report := join(dir, "native-request.json"), join(dir, "native.json")
	save(req, M{"schema": "fairyc.candidate-c-native-request/v1", "output": join(dir, "native"), "jobs": jobs})
	m := runs.call("native", timeout, nil, abs(runner), req, report)
	save(join(dir, "native-invocation.json"), m)
	must(m["exit"] == 0, m)
	var results []M
	check(json.Unmarshal(read(report), &results))
	check(nativechecks.Matrix(jobs, results))
	files := map[string]string{}
	for _, j := range jobs {
		files[str(j, "name")] = str(j, "source")
	}
	for _, x := range results {
		must(files[str(x, "name")] == x["source"] && sha(str(x, "image")) == x["imageSHA256"] && sha(str(x, "source")) == x["sourceSHA256"], x)
	}
	return results, m
}
func observeC(unit string, trace bool, f M) string {
	code := "#define FY_CANDIDATE_NO_MAIN\n#include <inttypes.h>\n#include <stdio.h>\n" + unit
	if trace {
		funcs := rows(f["program"].(M)["Functions"])
		slices.SortFunc(funcs, func(a, b M) int { return sourceSpan(a["Span"])[0] - sourceSpan(b["Span"])[0] })
		target := slices.IndexFunc(funcs, func(m M) bool { return m["Name"] == "main::defer_trace" }) + 1
		must(target > 0, "missing defer_trace")
		pattern := regexp.MustCompile(fmt.Sprintf("int32_t fy_fn_%d\\(int32_t (fy_l_[0-9]+)\\)\\{\n", target))
		must(len(pattern.FindAllString(code, -1)) == 1, "ambiguous trace hook")
		code = pattern.ReplaceAllString(code, "$0    (void)fputc((unsigned char)$1,stdout);(void)fflush(stdout);\n")
	}
	return code + "int main(void){int32_t (*volatile entry)(void)=fy_candidate_entry;int32_t result=entry();fprintf(stderr,\"fairyc-candidate-result/v1:%\" PRId32 \"\\n\",result);return 0;}\n"
}
func fixturePath(dir, n string) string {
	must(n != "" && filepath.Base(n) == n, "invalid case name ", n)
	return join(dir, n+".fy")
}
func cFiles(o options) {
	images := pair(o)
	dir := filepath.Dir(abs(o.receipt))
	data := load(o.reference)
	lanes := map[string][2]string{"scalar": {"mir-file", "scalar"}, "nominal": {"nominal-mir", "nominal"}, "arrays": {"array-mir", "array"}, "aggregate_arrays": {"aggregate-array-fixed", "array"}, "literals": {"literal-mir", "literal"}, "views": {"view-mir", "view"}, "mutable": {"mutable-mir", "view"}}
	lane := strings.ReplaceAll(o.lane, "-", "_")
	if lane == "" {
		lane = "scalar"
	}
	spec, ok := lanes[lane]
	must(ok && data["schema"] == "fairyc."+spec[0]+"-oracle/v1", "wrong C oracle or lane")
	fixtures := rows(data["fixtures"])
	must(len(fixtures) > 0 && len(fixtures) <= 120, "fixture count")
	var runs observations
	var jobs, units []M
	expected := map[string]M{}
	for _, f := range fixtures {
		name := str(f, "name")
		must(f["admitted"] == true, name)
		p := fixturePath(dir, name)
		write(p, unhex(str(f, "inputHex")))
		digest := sha(p)
		var code string
		for i, image := range images {
			m := runs.call(name, 30, nil, image, "--c-file", p)
			succeeds(m)
			must(sha(p) == digest, p)
			m["input"] = M{"path": p, "sha256": digest, "unchanged": true}
			if i == 0 {
				code = str(m, "stdout")
			} else {
				must(m["stdout"] == code, name)
			}
		}
		must(strings.HasPrefix(code, "/* fairyc.candidate-"+spec[1]+"-c/v1;"), name)
		plain, observed := join(dir, name+".c"), join(dir, name+".observed.c")
		put(plain, code)
		trace := f["traceCalls"] == true
		put(observed, observeC(code, trace, f))
		jobs = append(jobs, M{"name": name, "source": observed, "observe": true})
		expected[name] = f["outcome"].(M)
		units = append(units, M{"case": name, "source": p, "sourceSHA256": digest, "emitted": plain, "emittedSHA256": sha(plain), "observed": observed, "observedSHA256": sha(observed), "traceHook": trace, "outcomeOrigin": f["outcomeOrigin"]})
	}
	corpus := decode(resource("c-files.json"))
	for _, s := range tuples(corpus[lane].(M)["standalone"]) {
		name, n := s[0].(string), s[1].(string)
		must(expected[n] != nil, n)
		expected[name] = expected[n]
		jobs = append(jobs, M{"name": name, "source": join(dir, n+".c"), "observe": false})
	}
	groups := []string{"scalar"}
	if lane == "aggregate_arrays" {
		groups = append(groups, "arrays")
	}
	if lane == "mutable" {
		groups = append(groups, "views")
	}
	if lane != "scalar" {
		groups = append(groups, lane)
	}
	controls := 0
	for _, g := range groups {
		for _, x := range tuples(corpus[g].(M)["controls"]) {
			name := x[0].(string)
			p := fixturePath(dir, name)
			var src string
			if x[1] != nil {
				src = string(unhex(x[1].(string)))
				put(p, src)
			}
			for _, image := range images {
				m := runs.call(name, 30, nil, image, "--c-file", p)
				rejected(m)
				if x[2] != nil {
					must(m["stderr"] == x[2], m)
				}
				if name == "text-index" || name == "text-slice" {
					access := "\"a\"[0]"
					if name == "text-slice" {
						access = "\"A\"[..]"
					}
					a := strings.Index(src, access)
					must(a >= 0, name)
					exactCLI(m, 2, "", expectedLine(p, src, "text indexing and slicing are not supported", span{a, a + len(access)})+"\n")
				}
				if x[1] != nil {
					unchanged(p, src)
				}
			}
			controls++
		}
	}
	var inv observations
	native, call := nativeJobs(dir, o.runner, jobs, &inv, 600)
	profiles := [][2]string{}
	categories := []string{"", "integer-overflow", "division-by-zero", "signed-division-overflow", "invalid-shift", "assertion-failed", "bounds", "unreachable"}
	raw := func(x any) []byte {
		if !truth(x) {
			return nil
		}
		return binaryData(x.(string))
	}
	for _, m := range native {
		key := [2]string{str(m, "compiler"), str(m, "profile")}
		if !slices.Contains(profiles, key) {
			profiles = append(profiles, key)
		}
		outcome := expected[str(m, "name")]
		trap := number(m, "trap")
		if outcome["Kind"] == "trap" {
			must(trap > 0 && categories[trap] == outcome["TrapCategory"], m)
		} else {
			must(trap == 0 && m["value"] == outcome["Value"], m)
		}
		must(bytes.Equal(raw(m["stdoutBytes"]), raw(outcome["Stdout"])), m)
	}
	slices.SortFunc(profiles, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	save(o.receipt, M{"schema": "fairyc.candidate-c-file-verification/v1", "images": ids(images), "reference": id(abs(o.reference)), "sources": ids(glob(project + "/src/*.fy")), "units": units, "cli": runs, "controls": controls, "cliExecutions": len(runs), "nativeRunner": id(abs(o.runner)), "nativeInvocation": call, "nativeReport": id(join(dir, "native.json")), "nativeExecutions": len(native), "compilerProfiles": profiles, "passed": true})
	fmt.Println("PASS", lane, len(units), "units", len(native), "executions")
}
