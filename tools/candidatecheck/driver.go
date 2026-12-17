package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

func init() {
	actions["authored-driver"] = authored
	actions["trap-locations"] = traps
	actions["region-interpreter"] = regionInterpreter
	actions["manifest-values"] = values
}
func scratchNames(dir string) []string {
	pp, e := filepath.Glob(join(dir, "fairyc-native-*"))
	check(e)
	return pp
}
func authored(o options) {
	must(runtime.GOOS == "windows", "Windows companion required")
	fresh(o.out)
	d := checkedDriver(o.driver)
	inputs := []M{id(abs(o.driver)), id(abs("tools/candidatecheck/driver.go"))}
	packet := abs(o.packet)
	for _, suffix := range []string{"", ".compile-error", ".link-error"} {
		inputs = append(inputs, id(packet+suffix))
	}
	var obs, products []M
	invoke := func(dir string, code int, diagnostic string, args ...string) result {
		before := scratchNames(os.TempDir())
		x := execute(dir, 180, nil, args...)
		obs = append(obs, M{"argv": args, "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag)})
		save(o.file("observations.json"), obs)
		x.want(code)
		must(slices.Equal(before, scratchNames(os.TempDir())), "scratch leak")
		if diagnostic != "" {
			must(len(x.out) == 0 && strings.Contains(string(x.diag), diagnostic), "unexpected driver error ", string(x.diag))
		}
		return x
	}
	sums := map[string]string{}
	for _, p := range profiles() {
		image := selectImage(d, p)
		pack := str(image, "assetPath")
		must(sha(pack) == image["assetSHA256"], "asset mismatch")
		dir := join(o.out, p, "한글 distribution")
		exe := join(dir, filepath.Base(path(image)))
		asset := join(dir, filepath.Base(pack))
		write(exe, read(path(image)))
		valid := read(pack)
		write(asset, valid)
		product := join(dir, "build/product.exe")
		args := []string{exe, "--packet-input", packet, "--output-root", dir, "--output", "build/product.exe", "--compile-timeout", "1m"}
		for _, target := range profiles() {
			argv := slices.Clone(args)
			if target == "release" {
				argv = append(argv, "--release")
			}
			invoke(dir, 0, "", argv...).clean()
			must(string(invoke(dir, 42, "", product).out) == "built by Fairy\n", "product stdout")
			h := sha(product)
			if p == "release" {
				must(sums[target] == h, "driver image mismatch")
			}
			sums[target] = h
			products = append(products, M{"driver": p, "target": target, "sha256": h})
		}
		prior := id(product)
		for i, label := range []string{"compile MSVC target C", "link MSVC target executable"} {
			bad := slices.Clone(args)
			bad[2] += []string{".compile-error", ".link-error"}[i]
			invoke(dir, 1, label, bad...)
			verify(prior)
		}
		cwd := join(dir, "cwd")
		write(join(cwd, filepath.Base(asset)), valid)
		check(os.Remove(asset))
		invoke(cwd, 1, "runtime asset pack is missing or unreadable", args...)
		verify(prior)
		corrupt := bytes.Clone(valid)
		corrupt[0] ^= 1
		write(asset, corrupt)
		invoke(cwd, 1, "runtime asset pack does not match compiler pin", args...)
		verify(prior)
		write(asset, valid)
		outside := join(dir, "outside")
		marker := join(outside, "product.exe")
		put(marker, "outside image")
		check(os.Symlink(outside, join(dir, "alias")))
		for _, dst := range []string{"alias/product.exe", "../outside.exe"} {
			args[6] = dst
			invoke(dir, 1, "publish candidate image failed", args...)
			must(string(read(marker)) == "outside image", "outside image changed")
		}
		_, e := os.Stat(join(filepath.Dir(dir), "outside.exe"))
		must(os.IsNotExist(e), "escaped output")
		check(filepath.WalkDir(dir, func(p string, x os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			match, e := filepath.Match(".fairyc-candidate-*.tmp", x.Name())
			check(e)
			must(!match, p)
			return nil
		}))
		verify(image)
		must(sha(pack) == image["assetSHA256"], "asset drift")
	}
	for _, m := range inputs {
		verify(m)
	}
	checkedDriver(o.driver)
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-authored-driver-verification/v1", "passed": true, "inputs": inputs, "driverBuild": d, "executions": len(obs), "rows": obs, "products": products, "runtimeGoInvoked": false, "missingAndTamperedAssetsRejected": true, "cwdAssetFallback": false, "rootedPublication": true, "scratchCleaned": true, "linuxExecuted": false, "fullCliFixedPointRefreshed": false})
}
func traps(o options) {
	fresh(o.out)
	build, ref, tool := id(o.receipt), id(abs(o.reference)), id("tools/candidatecheck/driver.go")
	b := load(o.receipt)
	images := o.images(b)
	for _, m := range rows(b["sources"]) {
		verify(m)
	}
	cases := decode(resource("traps.json"))
	for _, n := range o.cases {
		_, ok := cases[n]
		must(ok, "unknown case ", n)
	}
	manifest := "schema = \"fairyc.manifest/v1\"\n[package]\nuid = \"example.trap-location\"\nname = \"trap-location\"\nversion = \"1.0.0\"\nlanguage = \"fairyc-language/" + o.language + "\"\nsource = \"src\"\n"
	pass := true
	var results []M
	for _, image := range images {
		must(sha(join(filepath.Dir(path(image)), companionName)) == image["driverSHA256"], "companion changed")
		for _, p := range profiles() {
			for _, n := range slices.Sorted(maps.Keys(cases)) {
				if !o.selected(n) {
					continue
				}
				var obs []M
				for i, exe := range []string{path(ref), path(image)} {
					engine := []string{"go", "candidate"}[i]
					home := join(o.out, str(image, "profile"), p, n, engine)
					main := join(home, "src/main.fy")
					s, _ := cases[n].(string)
					config := manifest
					switch n {
					case "dependency":
						config += "\n[workspace]\nmembers = [\"dep\"]\n[dependencies.dep]\npath = \"dep\"\nversion = \"1.0.0\"\nfeatures = []\n"
						put(join(home, "dep/fairy.toml"), strings.ReplaceAll(manifest, "example.trap-location", "example.trap-provider"))
						put(join(home, "dep/src/main.fy"), "module main;pub fn i32 value(){\n    assert(false);return 0;\n}\n")
						put(join(home, "dep/src/dep.fy"), "module dep;import main as h;pub fn i32 value(){return h::value();}\n")
					case "source-replaced":
						s = "module main;import std::fs as fs;\n@effects(filesystem) fn i32 main(){\nlet file=switch(fs::create_truncate(c" + strconv.Quote(main) + ")){case .ok(p):{p}case .err(_):{return 91;}};\nassert(fs::close(file).is_ok);\nassert(false);return 0;\n}\n"
					case "long-source-key":
						mod := strings.Repeat("a", 251)
						s = "module main;import " + mod + " as h;fn i32 main(){return h::value();}\n"
						put(join(home, "src", mod+".fy"), "module "+mod+";pub fn i32 value(){assert(false);return 0;}\n")
					}
					put(join(home, "fairy.toml"), config)
					put(main, s)
					args := []string{exe, "run"}
					if p == "release" {
						args = append(args, "--release")
					}
					x := execute(home, 180, nil, args...)
					must(x.code >= 0, x.err)
					obs = append(obs, M{"engine": engine, "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag)})
					if n == "source-replaced" && x.code == 5 {
						must(len(read(main)) == 0, "source not replaced")
					}
				}
				equal := true
				for _, k := range []string{"exit", "stdout", "stderr"} {
					equal = equal && obs[0][k] == obs[1][k]
				}
				err := str(obs[0], "stderr")
				valid := obs[0]["exit"] == 5 && obs[0]["stdout"] == "" && strings.HasPrefix(err, "trap: ") && strings.Contains(err, "\n  at ") == (n != "long-source-key")
				pass = pass && equal && valid
				results = append(results, M{"compilerProfile": image["profile"], "programProfile": p, "case": n, "exactMatch": equal, "validReference": valid, "observations": obs})
				save(o.file("observations.json"), results)
			}
		}
	}
	must(len(results) > 0, "no traps")
	for _, m := range append(rows(b["sources"]), build, ref, tool) {
		verify(m)
	}
	save(o.file("receipt.json"), M{"passed": pass, "comparisons": len(results), "buildReceiptSHA256": build["sha256"], "referenceSHA256": ref["sha256"], "verifierSHA256": tool["sha256"], "rows": results})
	must(pass, "trap difference")
}
func regionInterpreter(o options) {
	fresh(o.out)
	home := o.file("workspace")
	// The private interpreter authenticates language/20 SDK bytes even when built with language/21.
	allocator := "internal/sdkstdlib/retained/1.0.0/std/alloc.fy"
	must(strings.Contains(string(read(project+"/src/sdk_authority.fy")), sha(allocator)), "allocator pin mismatch")
	inputs := M{allocator: sha(allocator)}
	for _, p := range rootedClosure("tests::module_unit_interpreter_regions", "", "", project+"/src", project+"/tests", sdk) {
		if strings.HasPrefix(p, project+"/") {
			inputs[p] = sha(p)
			write(join(home, strings.TrimPrefix(p, project+"/")), read(p))
		}
	}
	put(join(home, "fairy.toml"), "schema = \"fairyc.manifest/v1\"\n[package]\nuid = \"probe.region-interpreter\"\nname = \"region-interpreter\"\nversion = \"0.1.0\"\nlanguage = \"fairyc-language/"+o.language+"\"\nsource = \"src\"\n")
	var calls []M
	invoke := func(args ...string) []byte {
		x := execute(home, 900, nil, append([]string{abs(o.reference)}, args...)...)
		calls = append(calls, M{"argv": args, "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag), "seconds": x.elapsed})
		save(o.file("observations.json"), calls)
		return x.want(0)
	}
	invoke("check")
	if _, e := os.Stat(join(home, "fairy.lock")); os.IsNotExist(e) {
		invoke("lock")
	}
	args := []string{"test", "--native", "--locked", "--json", "--capture-output", "--timeout-seconds", "60"}
	p := "development"
	if o.releaseProfile {
		args = append(args, "--release")
		p = "release"
	}
	r := decode(invoke(append(args, "--", abs(allocator))...))
	must(number(r, "count") == 4 && number(r, "passed") == 4 && number(r, "failed") == 0 && r["status"] == "ok" && r["engine"] == "native", r["status"])
	for p, h := range inputs {
		must(sha(p) == h, p)
	}
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-region-interpreter/v1", "passed": true, "profile": p, "referenceSHA256": sha(o.reference), "verifierSHA256": sha("tools/candidatecheck/driver.go"), "sources": inputs, "invocations": calls, "report": r, "authenticSDK": true, "abstractArenaArguments": true, "authenticatedArenaLifecycle": true, "publicCLIRegionParity": false, "fullCandidateRebuilt": false})
}
func manifestRequest(o options) ([]M, string, string, []string, []M) {
	name, module, corpus, tool := "manifest-values", "project_manifest_values", "values", "manifest"
	names := []string{"keeps_exact_manifest_names_paths_and_versions", "matches_go_manifest_value_reference"}
	if o.kind == "strings" {
		name, module, corpus, tool = "toml-strings", "project_toml_strings", "toml-strings", "toml"
		names = []string{"decodes_tokens_keeps_cursors_and_rolls_back_errors", "matches_pinned_go_toml_string_reference"}
	} else {
		must(o.kind == "values", "kind")
	}
	inputs := []M{id(project + "/src/" + module + ".fy"), id(project + "/tests/" + module + ".fy"), id("spec/fixtures/project-manifest/candidate-" + corpus + "-v1.json"), id("tools/candidate/fairyc-candidate-" + tool + "-reference/main.go"), id("tools/candidatecheck/driver.go")}
	data := load(path(inputs[2]))
	prefix := "fairyc.candidate-" + name
	must(data["schema"] == prefix+"-corpus/v1", "schema")
	cases := rows(data["cases"])
	forms := map[string]string{"basic": "\"", "literal": "'", "multi-basic": "\"\"\"", "multi-literal": "'''"}
	key := "exhaustiveSingleByteModes"
	if o.kind == "strings" {
		key = "exhaustiveStringForms"
	}
	for _, mode := range data[key].([]any) {
		for i := range 256 {
			m := M{"name": fmt.Sprintf("byte-%v-%d", mode, i)}
			if o.kind == "strings" {
				v := forms[mode.(string)]
				must(v != "", "form")
				m["source"] = base64.StdEncoding.EncodeToString([]byte(v + string([]byte{byte(i)}) + v))
				m["key"] = false
			} else {
				m["mode"] = mode
				m["value"] = base64.StdEncoding.EncodeToString([]byte{byte(i)})
			}
			cases = append(cases, m)
		}
	}
	return cases, prefix, module, names, inputs
}
func values(o options) {
	mkdir(o.out)
	cases, prefix, module, names, inputs := manifestRequest(o)
	tools := M{"compiler": id(abs(o.compiler)), "reference": id(abs(o.reference)), "candidate": id(abs(o.candidate)), "builder": id(abs(o.builder))}
	var calls []M
	invoke := func(dir string, t int, args ...string) []byte {
		x := execute(dir, t, nil, args...)
		calls = append(calls, M{"argv": args, "cwd": abs(dir), "seconds": x.elapsed, "exit": x.code, "stdoutBytes": len(x.out), "stdoutSHA256": sum(x.out), "stderr": string(x.diag)})
		save(o.file("invocations.json"), calls)
		return x.clean()
	}
	req, bin, ref := o.file("reference-request.json"), o.file("reference.bin"), o.file("reference.json")
	save(req, M{"schema": prefix + "-request/v1", "cases": cases})
	invoke(".", 60, abs(o.reference), req, bin, ref)
	observed := rows(load(ref)["cases"])
	must(len(observed) == len(cases), "oracle cases")
	accepted := 0
	for _, x := range observed {
		if x["accepted"] == true {
			accepted++
		}
	}
	ctx := M{"compilerSHA256": sha(o.compiler), "binarySHA256": sha(bin), "lockSHA256": sha(lock), "sources": inputs[:2]}
	var native, inv M
	meta, report := o.file("native-context.json"), o.file("native.json")
	argv := []string{abs(o.compiler), "test", "--native", "--locked", "--json", "--capture-output"}
	expected := map[string]bool{}
	for _, n := range names {
		key := "tests::" + module + "::" + n
		expected[key] = true
		argv = append(argv, "--exact", key)
	}
	if o.reuseNative {
		invoke(project, 60, abs(o.compiler), "check", "--locked")
		previous := load(meta)
		must(same(previous["inputs"], ctx) && previous["reportSHA256"] == sha(report), "native inputs changed")
		inv = previous["invocation"].(M)
		passed(inv)
		native = load(report)
	} else {
		native = decode(invoke(project, 600, append(argv, "--", bin)...))
		inv = calls[len(calls)-1]
		save(report, native)
		save(meta, M{"inputs": ctx, "reportSHA256": sha(report), "invocation": inv})
	}
	must(number(native, "passed") == 2 && number(native, "failed") == 0 && native["engine"] == "native" && native["lock"] == "verified", "native tests")
	for _, m := range rows(native["tests"]) {
		key := str(m, "identity")
		must(expected[key], key)
		delete(expected, key)
	}
	must(len(expected) == 0, "missing tests")
	body := strings.ReplaceAll(strings.Replace(strings.ReplaceAll(string(read(path(inputs[1]))), "\r\n", "\n"), "module tests::"+module+";", "module main;", 1), "@test\n", "")
	entry := o.file("main.fy")
	put(entry, body+"\n@effects(filesystem,console) fn i32 main(){"+strings.Join(names, "();")+"();return 0;}\n")
	paths := closure(entry, "", project+"/src", sdk)
	list := o.file("sources.list")
	put(list, strings.Join(paths, "\n")+"\n")
	packet := o.file("candidate-packet.bin")
	b := invoke(".", 60, abs(o.candidate), "--c-project-file", list)
	must(bytes.HasPrefix(b, []byte("FYCPARTS1\n")), "packet")
	write(packet, b)
	var executions []M
	for _, p := range profiles() {
		exe := o.file(p + ".exe")
		invoke(".", 600, link(abs(o.builder), packet, exe, false, p == "release", 0)...)
		must(len(invoke(".", 60, exe, bin)) == 0, "unexpected stdout")
		executions = append(executions, M{"profile": p, "path": exe, "sha256": sha(exe), "exit": 0})
	}
	for _, m := range inputs {
		verify(m)
	}
	checkTools(tools)
	must(ctx["lockSHA256"] == sha(lock), "lock changed")
	scope := "Decoded manifest values only"
	if o.kind == "strings" {
		scope = "String tokens and quoted keys only"
	}
	save(o.file("receipt.json"), M{"schema": prefix + "/v1", "passed": true, "scope": scope, "sourceInputs": inputs, "tools": tools, "cases": len(cases), "accepted": accepted, "referenceSHA256": sha(ref), "binaryFixtureSHA256": sha(bin), "binaryFixtureBytes": len(read(bin)), "nativeTests": 2, "native": native, "nativeInputs": ctx, "nativeInvocation": inv, "nativeReused": o.reuseNative, "candidateInputFiles": len(paths), "candidatePacketSHA256": sha(packet), "candidateExecutions": executions, "invocations": calls, "manifestParsingComplete": false, "projectDiscoveryComplete": false, "publicApiChanged": false, "dbChanged": false, "ciChanged": false, "pushed": false})
}
