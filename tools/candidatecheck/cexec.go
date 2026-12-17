package main

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed cases
var resources embed.FS

func resource(n string) []byte { b, e := resources.ReadFile("cases/" + n); check(e); return b }

var configure func(*exec.Cmd, string)

type msvc struct {
	exe string
	env []string
}

func environment(path string) msvc {
	p := abs(path)
	st, e := os.Stat(p)
	check(e)
	must(configure != nil && st.Mode().IsRegular() && !strings.ContainsAny(p, "\r\n\"&|<>^%!"), "expected Windows vcvars script")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "cmd.exe")
	configure(c, `cmd.exe /d /s /c ""`+p+`" x64 >nul && set"`)
	b, e := c.Output()
	check(e)
	env := map[string]string{}
	for _, line := range append(os.Environ(), strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")...) {
		k, v, ok := strings.Cut(line, "=")
		if ok && k != "" {
			env[strings.ToUpper(k)] = v
		}
	}
	var result msvc
	for k, v := range env {
		result.env = append(result.env, k+"="+v)
	}
	for _, dir := range strings.Split(env["PATH"], ";") {
		exe := join(dir, "cl.exe")
		if st, e := os.Stat(exe); e == nil && !st.IsDir() {
			result.exe = exe
			return result
		}
	}
	panic("missing cl.exe")
}
func cRun(dir string, env []string, stdin []byte, args ...string) M {
	x := processEnv(dir, "", 60, args, env, stdin)
	must(x.err == nil || isExit(x.err), "C execution ", x.err)
	return M{"argv": args, "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag)}
}

var cProfiles = []string{"low", "optimized"}

func (c msvc) build(dir, name, profile string, args ...string) (string, M) {
	flag := "/Od"
	if profile == "optimized" {
		flag = "/O2"
	}
	exe := join(dir, name+"-"+profile+".exe")
	argv := append([]string{c.exe, "/nologo", "/std:c11", "/TC", flag}, args...)
	r := cRun(dir, c.env, nil, append(argv, "/Fe:"+exe, "/link", "/INCREMENTAL:NO")...)
	must(r["exit"] == 0, r)
	return exe, r
}
func loadCases(o options, strict bool) (map[string]M, []M) {
	must(len(o.reports) > 0, "missing report")
	outcomes := map[string]M{}
	var reports []M
	var config []string
	for _, p := range o.reports {
		b := read(p)
		m := decode(b)
		tests := rows(m["tests"])
		must(m["engine"] == "native", "expected native")
		r := M{"path": p, "sha256": sum(b)}
		if strict {
			curr := []string{str(m, "target"), str(m, "profile")}
			must(config == nil || slices.Equal(curr, config), "incompatible reruns")
			config = curr
			passes := 0
			for _, x := range tests {
				if x["outcome"] == "passed" {
					passes++
				}
			}
			must(number(m, "count") == len(tests) && number(m, "passed") == passes && number(m, "failed") == len(tests)-passes, "test totals")
			r["path"] = abs(p)
			r["count"] = len(tests)
			r["passed"] = passes
			r["failed"] = len(tests) - passes
		} else {
			must(m["target"] == "x86_64-windows-msvc", "wrong target")
		}
		seen := map[string]bool{}
		for _, x := range tests {
			n := str(x, "identity")
			must(!seen[n], "duplicate ", n)
			seen[n] = true
			outcomes[n] = x
		}
		reports = append(reports, r)
	}
	return outcomes, reports
}
func namedCases(outcomes map[string]M, prefixes string, strict bool) map[string]M {
	cases := map[string]M{}
	for label, x := range outcomes {
		parts := strings.Split(label, "::")
		if len(parts) != 3 || parts[0] != "tests" || !slices.Contains(strings.Fields(prefixes), parts[1]) {
			must(!strict, "unknown identity ", label)
			continue
		}
		n := parts[2]
		must(cases[n] == nil, "duplicate ", n)
		cases[n] = x
	}
	return cases
}
func captured(m M) []byte {
	must(m != nil && m["outcome"] == "passed" && len(binaryData(str(m, "stderrBase64"))) == 0, "invalid native outcome ", m["identity"])
	return binaryData(str(m, "stdoutBase64"))
}
func literals(matches [][][]byte) []string {
	var hashes []string
	last := ""
	for _, m := range matches {
		hash := string(m[1])
		must(hash > last, "literal ordering")
		last = hash
		hashes = append(hashes, hash)
		var raw []byte
		for _, s := range strings.Split(string(m[2]), ",") {
			n, e := strconv.ParseUint(s, 10, 8)
			check(e)
			raw = append(raw, byte(n))
		}
		must(sum(raw) == hash || string(raw) == "\x00" && sum(nil) == hash, "literal digest")
	}
	return hashes
}
func init() { actions["module-c"] = moduleC; actions["sdk-c"] = sdkC }
func moduleC(o options) {
	if o.suite == "" {
		o.suite = "scalar"
	}
	defs := decode(resource("modules.json"))
	suite := defs["suites"].(M)[o.suite].([]any)
	expected, rejected := suite[0].(M), stringsOf(suite[1])
	outcomes, reports := loadCases(o, true)
	cases := namedCases(outcomes, "module_unit_c_emit module_unit_c_owned module_unit_c_references module_unit_c_arrays module_unit_c_views module_unit_c_casts module_unit_c_pointers module_unit_casts module_unit_c_literals module_unit_c_enums module_project_link module_unit_constants", true)
	must(len(cases) == len(expected)+len(rejected), "case count")
	for _, n := range rejected {
		must(len(captured(cases[n])) == 0, "partial output ", n)
	}
	c := environment(o.vcvars)
	shim := o.file("trap.c")
	write(shim, resource("module.c.txt"))
	var runs []M
	for _, n := range slices.Sorted(maps.Keys(expected)) {
		pair := expected[n].([]any)
		exit := int(pair[0].(float64))
		trace := pair[1].(string)
		src := captured(cases[n])
		must(bytes.HasPrefix(src, []byte("/* fairyc.candidate-module-scalar-c/v1 */\n")) || bytes.HasPrefix(src, []byte("/* fairyc.candidate-module-owned-c/v1 */\n")), "source marker")
		if slices.Contains(stringsOf(defs["literals"]), n) {
			matches := regexp.MustCompile(`static const uint8_t fy_unit_literal_([0-9a-f]{64})\[\]=\{([0-9,]+)\};`).FindAllSubmatch(src, -1)
			literals(matches)
			if n == "literal_c_deduplicates_numeric_storage_across_types_and_functions" {
				must(len(matches) == 2, "literal count")
				values := []string{string(matches[0][2]), string(matches[1][2])}
				slices.Sort(values)
				must(slices.Equal(values, []string{"102,97,105,114,121", "102,97,105,114,121,0"}), "literal storage")
			}
		}
		file := o.file(n + ".c")
		write(file, src)
		for _, p := range cProfiles {
			exe, build := c.build(o.out, n, p, file, shim)
			x := cRun(o.out, nil, nil, exe)
			must(x["exit"] == exit && x["stdout"] == trace && x["stderr"] == "", x)
			runs = append(runs, M{"name": n, "profile": p, "expectedExit": exit, "expectedStdout": trace, "sourceSHA256": sum(src), "build": build, "run": x})
		}
	}
	save(o.file("execution.json"), M{"schema": "fairyc.candidate-module-c-execution/v1", "passed": true, "suite": o.suite, "nativeReport": reports[0], "nativeReruns": reports[1:], "compiler": c.exe, "executions": runs, "trapShim": "Standalone test shim maps runtime category to exit 100+category", "limitation": "Report source/compiler provenance must be supplied by the caller"})
}
func loader(dir string) M {
	data := make([]byte, 65537)
	for i := range data {
		data[i] = byte(i % 251)
	}
	r := M{}
	for n, b := range map[string][]byte{"small-λ.bin": []byte("A\x00λZ"), "empty.bin": {}, "exact.bin": data[:65536], "too-big.bin": data} {
		write(join(dir, n), b)
		r[n] = sum(b)
	}
	return r
}
func sdkRuntime(spec M) ([]byte, []M) {
	var pieces [][]byte
	inputs := []M{}
	for _, n := range stringsOf(spec["components"]) {
		p := join("internal/cstdlib", n)
		pieces = append(pieces, read(p))
		inputs = append(inputs, id(p))
	}
	b := resource(fmt.Sprintf("probe%d.c.txt", number(spec, "probe")))
	must(bytes.Count(b, []byte("@@COMPONENTS@@")) == 1, "runtime template")
	return bytes.Replace(b, []byte("@@COMPONENTS@@"), bytes.Join(pieces, []byte("\n")), 1), inputs
}
func sdkTrial(o options, spec, stats M, exe string) (M, M) {
	env := slices.DeleteFunc(os.Environ(), func(s string) bool { return strings.HasPrefix(strings.ToUpper(s), "FY_TEST_HEAP_FAIL_AT=") })
	if stats["heapFailureAt"] != nil {
		env = append(env, fmt.Sprintf("FY_TEST_HEAP_FAIL_AT=%d", number(stats, "heapFailureAt")))
	}
	dir := o.out
	var hashes M
	if spec["filing"] == true {
		var e error
		dir, e = os.MkdirTemp(o.out, "candidate-file-")
		check(e)
		defer os.RemoveAll(dir)
		if spec["loading"] == true {
			hashes = loader(dir)
		}
	}
	x := cRun(dir, env, binaryData(str(spec, "stdin")), append([]string{exe}, stringsOf(spec["argv"])...)...)
	must(x["exit"] == 0 && x["stdout"] == spec["stdout"] && x["stderr"] == spec["stderr"], x)
	if spec["filing"] == true {
		observed := hashesOfFolder(dir)
		if hashes != nil {
			must(same(observed, hashes), "loader inputs changed")
		} else {
			must(len(observed) == 0, "file leak")
		}
	}
	return x, hashes
}
func hashesOfFolder(dir string) M {
	r := M{}
	pp, e := os.ReadDir(dir)
	check(e)
	for _, p := range pp {
		r[p.Name()] = sha(join(dir, p.Name()))
	}
	return r
}
func sdkC(o options) {
	defs := decode(resource("sdk.json"))
	specs := defs["cases"].(M)
	outcomes, reports := loadCases(o, false)
	cases := namedCases(outcomes, "module_unit_imports module_unit_c_pointers module_unit_c_sdk module_unit_c_text module_unit_c_fs module_unit_c_file_source module_unit_c_iteration", false)
	for _, n := range stringsOf(defs["proofs"]) {
		if m := cases[n]; m != nil {
			must(len(binaryData(str(m, "stdoutBase64"))) == 0, "proof output")
		}
		if len(o.cases) == 0 {
			must(cases[n]["outcome"] == "passed", "missing proof ", n)
		}
	}
	must(o.sourceFile == "" || len(o.cases) == 1, "select one case for external source")
	names := o.cases
	if len(names) == 0 {
		names = slices.Sorted(maps.Keys(specs))
	}
	c := environment(o.vcvars)
	trap := o.file("trap.c")
	write(trap, resource("sdk.c.txt"))
	var runs []M
	var external M
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			continue
		}
		seen[n] = true
		spec := specs[n].(M)
		src := captured(cases[n])
		if o.sourceFile != "" {
			b := read(o.sourceFile)
			must(string(src) == fmt.Sprintf("%d\n", len(b)), "source length")
			src = b
			external = id(abs(o.sourceFile))
		}
		must(bytes.HasPrefix(src, []byte("/* fairyc.candidate-module-owned-c/v1 */\n")), "source marker")
		if n == "sdk_c_compares_exact_byte_views_with_authenticated_bulk_reads" || n == "sdk_c_keeps_user_byte_comparison_bodies_ordinary" {
			must(bytes.Contains(src, []byte("memcmp(")) == (n == "sdk_c_compares_exact_byte_views_with_authenticated_bulk_reads"), "memcmp selection")
		}
		file := o.file(n + ".c")
		write(file, src)
		runtime, inputs := sdkRuntime(spec)
		rt := o.file(n + "-runtime.c")
		write(rt, runtime)
		args := []string{file, rt, trap}
		if spec["noMain"] == true {
			args = append([]string{"/DFY_CANDIDATE_NO_MAIN"}, args...)
		}
		for _, profile := range cProfiles {
			exe, build := c.build(o.out, n, profile, args...)
			for _, stat := range rows(spec["stats"]) {
				x, hashes := sdkTrial(o, spec, stat, exe)
				m := maps.Clone(stat)
				m["name"] = n
				m["profile"] = profile
				m["sourceSHA256"] = sum(src)
				m["stdinBase64"] = nil
				if spec["stdin"] != "" {
					m["stdinBase64"] = spec["stdin"]
				}
				m["loaderFixtures"] = hashes
				m["runtimeInputs"] = inputs
				m["build"] = build
				m["run"] = x
				runs = append(runs, m)
			}
		}
	}
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-sdk-c-execution/v1", "passed": true, "reports": reports, "executions": runs, "compiler": c.exe, "generatedSourceInput": external, "source": "Private Fairy emitter; actual repository C runtime components, no SDK stand-ins"})
}
