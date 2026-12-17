package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

func init() {
	for _, n := range []string{"native-tests-cli", "semantic-tests-cli", "test-list-cli"} {
		actions[n] = testMatrix
	}
}
func copyExample(name, dir string) {
	base := join("examples", name)
	check(filepath.WalkDir(base, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Name() == "build" || d.Name() == "fairy.lock" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		n, e := filepath.Rel(base, p)
		check(e)
		if d.IsDir() {
			mkdir(join(dir, n))
		} else {
			write(join(dir, n), read(p))
		}
		return nil
	}))
}
func fixtureHash(home string) string {
	inv := inventory(home, true)
	var parts []string
	for _, n := range slices.Sorted(maps.Keys(inv)) {
		if filepath.Base(n) == "fairy.lock" || slices.Contains(strings.Split(n, "/"), "build") {
			continue
		}
		parts = append(parts, "["+strconv.QuoteToASCII(n)+", "+strconv.Quote(str(inv[n], "sha256"))+"]")
	}
	return sum([]byte("[" + strings.Join(parts, ", ") + "]"))
}
func matrixKey(m M) string {
	return string(encode([]any{m["id"], m["argv"], m["stdinSHA256"], m["fixtureSHA256"]}))
}
func testMatrix(o options) {
	mode := strings.TrimSuffix(o.mode, "-cli")
	native, list := mode == "native-tests", mode == "test-list"
	must(o.timeout > 0 && o.timeout <= 900 && o.listTimeout > 0, "timeout")
	build, tool, ref, data := id(abs(o.receipt)), id("tools/candidatecheck/testmatrix.go"), id(abs(o.reference)), id("tools/candidatecheck/cases/"+mode+".json")
	spec := load(path(data))
	b := load(o.receipt)
	images := o.images(b)
	inputs := append(rows(b["sources"]), tool, data)
	for _, m := range inputs {
		verify(m)
	}
	fresh(o.out)
	var results, admissions, modes []M
	var pp []string
	cache := map[string]M{}
	var prior M
	if o.referenceReceipt != "" {
		must(native, "reference reuse requires native tests")
		prior = id(abs(o.referenceReceipt))
		r := load(path(prior))
		must(r["passed"] == true && r["schema"] == "fairyc.candidate-native-tests-cli/v1" && r["reference"].(M)["sha256"] == ref["sha256"], "reference receipt")
		for _, m := range rows(r["comparisons"]) {
			cache[matrixKey(m)] = m["go"].(M)
		}
	}
	invoke := func(exe, cwd string, args []string, input []byte) M {
		t := 120 * time.Second
		if native {
			t = time.Duration(o.timeout) * time.Second
		} else if list {
			t = time.Duration(o.listTimeout * float64(time.Second))
		}
		ctx, cancel := context.WithTimeout(context.Background(), t)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = cwd
		cmd.Stdin = bytes.NewReader(input)
		var out, diag bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &diag
		start := time.Now()
		e := cmd.Run()
		must(ctx.Err() == nil && (e == nil || isExit(e)), e)
		return M{"exit": cmd.ProcessState.ExitCode(), "stdout": out.String(), "stderr": diag.String(), "seconds": time.Since(start).Seconds()}
	}
	for _, img := range images {
		p := str(img, "profile")
		must(slices.Contains(profiles(), p), p)
		pp = append(pp, p)
		exe := verify(img)
		if native || list && img["driverSHA256"] != nil {
			must(sha(join(filepath.Dir(exe), companionName)) == img["driverSHA256"], "driver identity")
		}
		if !native && !list {
			dst := join(o.out, p, "compiler", "fairyc.exe")
			write(dst, read(exe))
			check(os.Chmod(dst, 0755))
			exe = dst
		}
		homes := map[string][2]string{}
		locks := map[string]M{}
		prepare := func(n string) [2]string {
			if pair, ok := homes[n]; ok {
				return pair
			}
			def := spec["homes"].(M)[n].(M)
			dir := join(o.out, p, n)
			pair := [2]string{dir, dir}
			if list {
				pair = [2]string{join(dir, "go"), join(dir, "candidate")}
			}
			for i, home := range pair {
				if i == 1 && !list {
					break
				}
				if ex, ok := def["example"].(string); ok {
					copyExample(ex, home)
				} else {
					put(join(home, "fairy.toml"), strings.ReplaceAll(str(spec, "manifest"), "fairyc-language/20", "fairyc-language/"+o.language))
					put(join(home, "src/main.fy"), "module main;\nfn i32 main(){return 0;}\n")
				}
				for k, v := range def["files"].(M) {
					put(join(home, k), v.(string))
				}
				x := invoke(path(ref), home, []string{"check"}, nil)
				must(x["exit"] == 0, n, x)
				admissions = append(admissions, M{"profile": p, "fixture": n, "engine": []string{"go", "candidate"}[i], "result": x})
				l := join(home, "fairy.lock")
				if _, e := os.Stat(l); os.IsNotExist(e) {
					m := invoke(path(ref), home, []string{"lock"}, nil)
					must(m["exit"] == 0, m)
				}
				locks[home] = id(l)
			}
			homes[n] = pair
			return pair
		}
		start := len(results)
		for _, tc := range rows(spec["cases"]) {
			n := str(tc, "name")
			if native && !o.selected(n) {
				continue
			}
			pair := prepare(str(tc, "home"))
			args := stringsOf(tc["argv"])
			argv := append([]string{"test", "--locked"}, args...)
			if list {
				argv = append([]string{"test"}, args...)
				args = argv
			}
			if native && n == "stdin-oversize" {
				put(join(pair[0], "large.bin"), strings.Repeat("x", 65537))
			}
			stdin := binaryData(str(tc, "stdin"))
			var before map[string]M
			if !list && !native {
				before = inventory(pair[0], true)
			}
			m := M{"id": n, "argv": args, "profile": p, "expectedExit": tc["exit"]}
			var oracle M
			var key string
			if native {
				m["stdinSHA256"] = sum(stdin)
				m["fixtureSHA256"] = fixtureHash(pair[0])
				key = matrixKey(m)
				oracle = cache[key]
				m["referenceReused"] = oracle != nil
			}
			if oracle == nil {
				oracle = invoke(path(ref), pair[0], argv, stdin)
				if native {
					cache[key] = oracle
				}
			}
			actual := invoke(exe, pair[1], argv, stdin)
			exact := same(oracle["exit"], actual["exit"]) && oracle["stdout"] == actual["stdout"] && oracle["stderr"] == actual["stderr"]
			m["go"] = oracle
			m["candidate"] = actual
			m["exactMatch"] = exact
			if !list && !native {
				m["capabilityBoundary"] = false
			}
			results = append(results, m)
			save(o.file("observations.json"), results)
			for _, home := range pair {
				verify(locks[home])
			}
			if before != nil {
				must(same(before, inventory(pair[0], true)), "workspace changed ", n)
			}
			must(exact && actual["exit"] == number(tc, "exit"), m)
			if s, ok := tc["limit"].(string); ok {
				must(strings.Contains(str(actual, "stderr"), s) && actual["stdout"] == "", m)
			}
		}
		if !native && !list {
			must(len(hashesOfFolder(filepath.Dir(exe))) == 1, "native artifacts")
		}
		if list {
			must(len(results)-start == 89, "list case count")
			empty := homes["empty"]
			for _, mode := range []string{"semantic", "native"} {
				args := []string{"test", "--locked"}
				reason := "interpreter is not implemented"
				if mode == "native" {
					args = []string{"test", "--native", "--locked"}
					reason = "native test execution is not implemented"
				}
				x := invoke(exe, empty[1], args, nil)
				implemented := !strings.Contains(str(x, "stderr"), reason)
				m := M{"profile": p, "mode": mode, "candidate": x, "implemented": implemented}
				if !implemented {
					must(x["exit"] != 0 && x["stdout"] == "", x)
				} else {
					y := invoke(path(ref), empty[0], args, nil)
					m["reference"] = y
					for _, k := range []string{"exit", "stdout", "stderr"} {
						must(x[k] == y[k], m)
					}
				}
				modes = append(modes, m)
			}
		}
	}
	must(len(results) > 0, "no cases")
	if native {
		for _, n := range o.cases {
			must(slices.ContainsFunc(results, func(m M) bool { return m["id"] == n }), "unknown case ", n)
		}
		for _, m := range rows(b["images"]) {
			must(sha(join(filepath.Dir(verify(m)), companionName)) == m["driverSHA256"], "driver drift")
		}
	}
	for _, m := range append(inputs, build, ref) {
		verify(m)
	}
	for _, m := range images {
		verify(m)
	}
	r := M{"schema": "fairyc.candidate-" + o.mode + "/v1", "passed": true, "cases": len(results), "exactMatches": len(results), "buildReceiptSHA256": build["sha256"], "verifierSHA256": tool["sha256"], "sourceInputs": inputs, "profiles": pp, "reference": ref, "referenceSHA256": ref["sha256"], "images": images}
	if list {
		r["schema"] = "fairyc.candidate-test-list-cli/v0"
		r["caseCountPerProfile"] = 89
		r["admissions"] = admissions
		r["executionModes"] = modes
		r["rows"] = results
		r["productionLocksUnchanged"] = true
		r["trackedSourceEdits"] = false
		r["publicGoCliChanged"] = false
		r["ciChanged"] = false
		r["pushed"] = false
		r["buildReceipt"] = id(rel(o.receipt))
	} else {
		r["comparisons"] = results
		if native {
			r["buildReceipt"] = path(build)
			r["invocationTimeoutSeconds"] = o.timeout
			r["referenceReuse"] = prior
			r["exactComparisons"] = len(results)
			r["limitations"] = []string{"Native test execution only. Exact exit and streams required."}
		} else {
			r["caseDefinitionsSHA256"] = data["sha256"]
			r["nativeDriverPresent"] = false
			r["lockedWorkspaceFilesUnchanged"] = true
		}
	}
	save(o.file("receipt.json"), r)
}
