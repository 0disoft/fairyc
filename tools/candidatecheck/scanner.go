package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func init() {
	actions["scanner-c"] = scannerC
	actions["file-tokens-c"] = scannerC
	actions["project-literals"] = projectLiterals
}
func projectLiterals(o options) {
	fresh(o.out)
	tools := M{"seed": id(abs(o.seed)), "candidate": id(abs(o.candidate)), "builder": id(abs(o.builder))}
	var cases [][]any
	check(json.Unmarshal(resource("controls.json"), &cases))
	var obs []M
	for _, c := range cases {
		dir := o.file(c[0].(string))
		var inputs []M
		for _, v := range c[1].([]any) {
			a := stringsOf(v)
			p := join(dir, a[0])
			put(p, a[1])
			inputs = append(inputs, id(rel(p)))
		}
		list := join(dir, "sources.list")
		put(list, manifest(inputs))
		for _, k := range []string{"seed", "candidate"} {
			b := run(".", 90, path(tools[k].(M)), "--c-project-file", list)
			must(bytes.HasPrefix(b, []byte("FYCPARTS1\n")), k)
			write(join(dir, k+".bin"), b)
		}
		packet := join(dir, "candidate.bin")
		must(bytes.Equal(read(packet), read(join(dir, "seed.bin"))), "packet mismatch")
		exe := join(dir, "program.exe")
		run(".", 120, link(abs(o.builder), packet, exe, false, true, 0)...)
		must(len(run(dir, 10, exe)) == 0, "program stdout")
		obs = append(obs, M{"case": c[0], "byteIdentical": true, "packetSHA256": sha(packet), "nativeExit": 0, "sourceInputs": inputs})
	}
	checkTools(tools)
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-project-literal-controls/v1", "passed": true, "tools": tools, "cases": obs, "goFrontendInvoked": false})
}
func scannerC(o options) {
	must(len(o.reports) == 1, "one report required")
	simple := o.mode == "scanner-c"
	budget := o.tokenMode == "scanner-budgets"
	must(budget || o.tokenMode == "file-tokens", "mode")
	identity := "tests::module_unit_c_file_tokens::sdk_c_executes_original_file_tokens"
	if simple {
		identity = "tests::module_unit_c_scanner::sdk_c_executes_original_scanner_report"
	} else if budget {
		identity = "tests::module_unit_c_scanner_budget::sdk_c_executes_original_scanner_budgets"
	}
	tests, _ := loadCases(o, true)
	report := load(o.reports[0])
	must(len(tests) == 1 && report["target"] == "x86_64-windows-msvc", "native test")
	proof := regexp.MustCompile(`^retained instances (\d+)\nC bytes (\d+) SHA256 words((?: \d+){8})\n$`).FindStringSubmatch(string(captured(tests[identity])))
	must(proof != nil, "invalid source proof")
	src := read(o.source)
	var digest []byte
	for _, s := range strings.Fields(proof[3]) {
		v, e := strconv.ParseUint(s, 10, 32)
		check(e)
		digest = binary.BigEndian.AppendUint32(digest, uint32(v))
	}
	retained := asInt(proof[1])
	must(retained > 64 && retained <= 256 && len(src) == asInt(proof[2]) && sum(src) == hex.EncodeToString(digest) && bytes.HasPrefix(src, []byte("/* fairyc.candidate-module-owned-c/v1 */\n")), "source proof mismatch")
	c := environment(o.vcvars)
	base := "scanner"
	names := []string{"stage0_system_heap.c", "stage0_buffer.c", "stage0_vector_storage.c", "stage0_windows_console.c"}
	if !simple {
		base = "file-tokens"
		names = append(names, "stage0_text_view.c", "stage0_windows_path.inc", "stage0_windows_file.c", "stage0_windows_file_portable.c", "stage0_windows_process_args.c")
		c.env = slices.DeleteFunc(c.env, func(v string) bool {
			return strings.HasPrefix(v, "FY_TEST_HEAP_FAIL_AT=") || strings.HasPrefix(v, "FY_TEST_RECEIPT=")
		})
	}
	var inputs []M
	var components [][]byte
	for _, n := range names {
		p := join("internal/cstdlib", n)
		inputs = append(inputs, id(p))
		components = append(components, read(p))
	}
	file, rt, trap := o.file(base+".c"), o.file(base+"-runtime.c"), o.file("trap.c")
	write(file, src)
	write(rt, bytes.Replace(resource(base+".c.txt"), []byte("@@COMPONENTS@@"), bytes.Join(components, []byte("\n")), 1))
	write(trap, resource("sdk.c.txt"))
	r := M{"schema": "fairyc.candidate-original-scanner-c-execution/v1", "passed": true, "retainedInstances": retained, "sourceBytes": len(src), "sourceSHA256": sum(src), "runtimeInputs": inputs}
	build := func(profile string) (string, M) {
		return c.build(o.out, base, profile, "/DFY_CANDIDATE_NO_MAIN", file, rt, trap)
	}
	var executions []M
	if simple {
		ref := load(o.reference)
		rr := rows(ref["runs"])
		last := rr[len(rr)-1]
		must(ref["passed"] == true, "reference failed")
		passed(last)
		for _, p := range cProfiles {
			exe, b := build(p)
			x := cRun(o.out, c.env, nil, exe)
			must(x["exit"] == 0 && x["stdout"] == last["stdout"], x)
			m := decode([]byte(str(x, "stderr")))
			must(number(m, "heapLive") == 0 && number(m, "cleanupErrors") == 0 && number(m, "vectorReleases") > 0 && number(m, "heapAttempts") > 0, m)
			executions = append(executions, M{"profile": p, "sourceSHA256": sum(src), "counts": m, "build": b, "run": x})
		}
		must(same(executions[0]["counts"], executions[1]["counts"]), "optimization drift")
	} else {
		r["schema"] = "fairyc.candidate-original-file-tokens-c-execution/v1"
		if budget {
			r["schema"] = "fairyc.candidate-scanner-budgets-c-execution/v1"
		}
		r["nativeReportSHA256"] = sha(o.reports[0])
		r["referenceSHA256"] = sha(o.reference)
		dir, e := os.MkdirTemp(o.out, "file-token-inputs-")
		check(e)
		defer os.RemoveAll(dir)
		invoke := func(exe string, env, args []string) M {
			argv := append([]string{exe}, args...)
			x := processEnv(dir, "", 30, argv, env, nil)
			must(x.err == nil || isExit(x.err), x.err)
			return M{"exit": x.code, "stdout": string(x.out), "stderr": string(x.diag), "argv": argv}
		}
		cases, failName := tokenInputs(dir, budget, r, func(args []string) M { return invoke(abs(o.reference), c.env, args) })
		var builds []M
		var prior M
		receipt := o.file("oracle.json")
		for _, p := range cProfiles {
			exe, b := build(p)
			builds = append(builds, M{"profile": p, "build": b})
			counts := M{}
			trial := func(tc tokenCase, fail int) M {
				if e := os.Remove(receipt); e != nil && !os.IsNotExist(e) {
					panic(e)
				}
				env := append(slices.Clone(c.env), "FY_TEST_RECEIPT="+receipt)
				var at any
				name := tc.name
				if fail != 0 {
					env = append(env, fmt.Sprintf("FY_TEST_HEAP_FAIL_AT=%d", fail))
					at = fail
					name = "allocation-failure"
				}
				x := invoke(exe, env, tc.args)
				m := load(receipt)
				must(number(m, "heapLive") == 0 && number(m, "cleanupErrors") == 0 && number(m, "fileOpened") == number(m, "fileClosed")+number(m, "fileAutomaticClose"), m)
				if fail == 0 {
					for _, k := range []string{"exit", "stdout", "stderr"} {
						must(tc.want[k] == x[k], name, k, x)
					}
				} else {
					must(number(m, "heapAttempts") == fail, "wrong allocation")
					if budget {
						expectEmpty(x, 3)
					} else {
						must(x["exit"] == 2 && x["stdout"] == "" && x["stderr"] == "error: buffer allocation failed\n", x)
					}
				}
				executions = append(executions, M{"name": name, "profile": p, "heapFailureAt": at, "counts": m, "run": x})
				return m
			}
			var failure tokenCase
			for _, tc := range cases {
				counts[tc.name] = trial(tc, 0)
				if tc.name == failName {
					failure = tc
				}
			}
			attempts := number(counts[failName].(M), "heapAttempts")
			must(attempts > 3, "insufficient allocation coverage")
			for i := 1; i <= attempts; i++ {
				trial(failure, i)
			}
			must(same(hashesOfFolder(dir), r["fixtureSHA256"]), "fixture mutation")
			if prior != nil {
				must(same(prior, counts), "optimization drift")
			}
			prior = counts
		}
		r["builds"] = builds
	}
	r["executions"] = executions
	save(o.file("receipt.json"), r)
}

type tokenCase struct {
	name string
	args []string
	want M
}

func tokenInputs(dir string, budget bool, r M, ref func([]string) M) ([]tokenCase, string) {
	key, fail := "tokens", "literals.fy"
	if budget {
		key, fail = "budgets", "baseline-string.fy"
	}
	var data [][]string
	check(json.Unmarshal(resource(key+".json"), &data))
	var cases []tokenCase
	sizes := M{}
	add := func(n string, args ...string) { cases = append(cases, tokenCase{n, args, nil}) }
	args := func(file string, i, v int) []string {
		a := []string{file, "0", "65536", "1048576", "256", "16777216"}
		if i > 0 {
			a[i] = strconv.Itoa(v)
		}
		return a
	}
	fixture := func(n string, b []byte) {
		write(join(dir, n), b)
		sizes[n] = len(b)
		if budget {
			add("baseline-"+n, args(n, 0, 0)...)
		} else {
			add(n, n)
		}
	}
	for _, pair := range data {
		fixture(pair[0], binaryData(pair[1]))
	}
	thresholds := M{}
	if !budget {
		fixture("exact.fy", bytes.Repeat([]byte(" "), 65536))
		fixture("overflow.fy", bytes.Repeat([]byte("A"), 65537))
		add("missing", "missing.fy")
		add("no-argument")
		add("extra-argument", "empty.fy", "extra")
	} else {
		for _, v := range []struct {
			n    string
			i, v int
		}{{"bytes-zero", 2, 0}, {"bytes-below", 2, 7}, {"bytes-exact", 2, 8}, {"tokens-zero", 3, 0}, {"tokens-one", 3, 1}, {"tokens-below", 3, 5}, {"tokens-exact", 3, 6}} {
			add(v.n, args("valid.fy", v.i, v.v)...)
		}
		for i := range 4 {
			add(fmt.Sprintf("diagnostics-%d", i), args("errors.fy", 4, i)...)
		}
		add("previous-revision", args("revision.fy", 1, 1)...)
		add("empty-zero", "empty.fy", "0", "0", "0", "0", "0")
		add("bom-work-zero", args("bom.fy", 5, 0)...)
		for _, file := range []string{"valid.fy", "string.fy", "comment.fy"} {
			base := ref(args(file, 0, 0))
			succeeds(base)
			lo, hi := 0, 1024
			for lo < hi {
				mid := (lo + hi) / 2
				m := ref(args(file, 5, mid))
				if m["exit"] == 0 && m["stdout"] == base["stdout"] {
					hi = mid
				} else {
					lo = mid + 1
				}
			}
			must(lo > 0 && lo < 1024, "work threshold")
			thresholds[file] = lo
			for i, n := range []string{"zero", "below", "exact", "above"} {
				add("work-"+file+"-"+n, args(file, 5, []int{0, lo - 1, lo, lo + 1}[i])...)
			}
		}
		add("missing", args("missing.fy", 0, 0)...)
		add("no-argument")
		add("bad-number", "valid.fy", "0", "4294967296", "6", "256", "100")
		add("bad-revision", "valid.fy", "2", "8", "6", "256", "100")
	}
	r["fixtureBytes"] = sizes
	r["fixtureSHA256"] = hashesOfFolder(dir)
	var rr []M
	expected, observations := M{}, M{}
	for i, tc := range cases {
		x := ref(tc.args)
		cases[i].want = x
		rr = append(rr, M{"name": tc.name, "run": x})
		expected[tc.name] = x
		if budget {
			switch tc.name {
			case "missing":
				must(x["exit"] == 1, x)
			case "no-argument", "bad-number", "bad-revision":
				must(x["exit"] == 8, x)
			default:
				succeeds(x)
				observations[tc.name] = scannerObservation(str(x, "stdout"), sizes[tc.args[0]].(int))
			}
		} else {
			switch tc.name {
			case "empty.fy", "source-한글-λ.fy", "literals.fy", "comments.fy", "exact.fy":
				must(x["exit"] == 0, x)
			case "overflow.fy", "missing":
				must(x["exit"] == 2, x)
			case "no-argument", "extra-argument":
				must(x["exit"] == 8, x)
			}
		}
	}
	r["referenceRuns"] = rr
	if budget {
		out := func(n string) any { return expected[n].(M)["stdout"] }
		codes := func(n string) []string {
			var a []string
			for _, m := range observations[n].(M)["diagnostics"].([]M) {
				a = append(a, str(m, "code"))
			}
			return a
		}
		baseline := out("baseline-valid.fy")
		must(out("bytes-exact") == baseline && out("tokens-exact") == baseline && out("previous-revision") != out("baseline-revision.fy"), "baseline")
		for _, n := range []string{"bytes-zero", "bytes-below", "tokens-zero", "tokens-one", "tokens-below", "diagnostics-0", "diagnostics-1", "diagnostics-2", "bom-work-zero"} {
			must(slices.Contains(codes(n), "E0010"), n)
			if strings.HasPrefix(n, "bytes") || strings.HasPrefix(n, "tokens") {
				must(out(n) != baseline, n)
			}
		}
		seen := map[any]bool{}
		for i := range 4 {
			seen[out(fmt.Sprintf("diagnostics-%d", i))] = true
		}
		must(len(seen) == 4 && slices.Equal(codes("diagnostics-3"), []string{"E0001", "E0001", "E0001"}), "diagnostic limits")
		for file := range thresholds {
			prefix := "work-" + file + "-"
			must(out(prefix+"exact") == out(prefix+"above") && out(prefix+"exact") == out("baseline-"+file) && slices.Contains(codes(prefix+"zero"), "E0010") && slices.Contains(codes(prefix+"below"), "E0010"), file)
		}
		r["workCompletionThresholds"] = thresholds
		r["scannerObservations"] = observations
	}
	return cases, fail
}
func scannerObservation(output string, size int) M {
	words := strings.Fields(output)
	take := func() int {
		must(len(words) > 0, "truncated scanner output")
		x := asInt(words[0])
		words = words[1:]
		return x
	}
	payload := func(ascii bool) []byte {
		n := take()
		must(n >= 0 && n <= len(words), "payload size")
		b := make([]byte, n)
		for i := range b {
			x := take()
			must(x >= 0 && x < 256 && (!ascii || x < 128), "payload byte")
			b[i] = byte(x)
		}
		return b
	}
	tokens, ds := []M{}, []M{}
	pos := 0
	for {
		kind, trivia, start, end := take(), take(), take(), take()
		must(start == pos && end >= start && end <= size, "token range")
		b := payload(false)
		tokens = append(tokens, M{"kind": kind, "trivia": trivia, "start": start, "end": end, "cooked": hex.EncodeToString(b)})
		pos = end
		if kind == 1 {
			must(start == size && end == size && len(b) == 0, "EOF")
			break
		}
	}
	count := take()
	must(count >= 0, "diagnostic count")
	for range count {
		code, repair, token := string(payload(true)), string(payload(true)), string(payload(true))
		a, b := take(), take()
		must(a >= 0 && a <= b && b <= size, "diagnostic range")
		ds = append(ds, M{"code": code, "repair": repair, "token": token, "start": a, "end": b})
	}
	must(len(words) == 0, "trailing scanner output")
	return M{"tokens": tokens, "diagnostics": ds}
}
