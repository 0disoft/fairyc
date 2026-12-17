package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func init() { actions["native-cli"] = nativeCLI; actions["workspace"] = workspaceCLI }
func nativeCLI(o options) {
	must(o.timeout >= 1 && o.timeout <= 900, "invocation timeout")
	tag := fmt.Sprintf("run-%d", time.Now().UnixNano())
	tmp := join(o.out, "scratch", tag)
	mkdir(tmp)
	env := append(os.Environ(), "TEMP="+tmp, "TMP="+tmp)
	programs := decode(resource("native-cli.json"))
	images := map[string]string{"development": abs(o.dev), "release": abs(o.release)}
	if len(o.profiles) == 0 {
		o.profiles = profiles()
	}
	inputs := M{}
	var calls []M
	referenceRuns := 0
	stdin := "binary\x00stdin\n"
	values := []string{"plain", "", "한글🧚", "ends\\", "quote\"here", "--release", strings.Repeat("x", 8192)}
	want := strings.Join(values, "\n") + "\n" + stdin
	for _, profile := range o.profiles {
		image := images[profile]
		m := id(image)
		m["driverSHA256"] = sha(join(filepath.Dir(image), companionName))
		inputs[profile] = m
		fixture := func(n, s string) string {
			dir := join(o.out, "fixtures", profile, tag, "한글 "+n)
			put(join(dir, "src/main.fy"), s)
			put(join(dir, "fairy.toml"), "schema = \"fairyc.manifest/v1\"\n[package]\nuid = \"example.public-native-"+n+"\"\nname = \"native-app\"\nversion = \"0.1.0\"\nlanguage = \"fairyc-language/"+o.language+"\"\nsource = \"src\"\n")
			return dir
		}
		invoke := func(dir, label string, code int, out, err, input string, args ...string) string {
			before := scratchNames(tmp)
			x := processEnv(dir, "", o.timeout, args, env, []byte(input))
			var logged []any
			for _, s := range args {
				if len(s) > 256 {
					logged = append(logged, M{"bytes": len(s), "sha256": sum([]byte(s))})
				} else {
					logged = append(logged, s)
				}
			}
			row := M{"label": profile + " " + label, "argv": logged, "cwd": dir, "exit": x.code, "seconds": x.elapsed, "stdoutBytes": len(x.out), "stdoutSHA256": sum(x.out), "stderr": string(x.diag)}
			calls = append(calls, row)
			save(o.file("executions.json"), calls)
			x.want(code)
			diagnostic := string(x.diag)
			ok := diagnostic == err
			if err == "*" {
				ok = strings.HasPrefix(diagnostic, "fairyc:") || strings.HasPrefix(diagnostic, "main.fy:")
			}
			must(ok && string(x.out) == out && slices.Equal(before, scratchNames(tmp)), row)
			if strings.Contains(label, "Go ") {
				referenceRuns++
			}
			return diagnostic
		}
		run := func(dir, label string, code int, out, err string, args ...string) string {
			return invoke(dir, label, code, out, err, "", args...)
		}
		base := fixture("simple", plain)
		help := image
		if o.reference != "" {
			help = abs(o.reference)
		}
		usage := "\n" + string(processEnv(base, "", 30, []string{help, "--help"}, env, nil).clean())
		must(strings.HasPrefix(usage, "\nFairy C Stage 0"), "help")
		run(base, "invalid build option", 2, "", "fairyc: command \"build\" accepts only optional --release and --locked\n"+usage, image, "build", "--bad")
		run(base, "duplicate run option", 2, "", "fairyc: command \"run\" received --locked more than once\n"+usage, image, "run", "--locked", "--locked")
		product := join(base, "build/native-app.exe")
		const prefix = "built: build/native-app.exe (x86_64-windows-msvc, "
		run(base, "default build", 0, prefix+"development, lock updated)\n", "", image, "build")
		run(base, "built executable", 42, "", "", product)
		run(base, "locked release", 0, prefix+"release, lock verified)\n", "", image, "build", "--release", "--locked")
		run(base, "ordinary exit", 42, "", "", image, "run", "--locked")
		old := id(product)
		absent := o.file(profile + "-missing-driver/fairyc.exe")
		write(absent, read(image))
		run(base, "missing companion", 6, "", "*", absent, "build", "--locked")
		verify(old)
		for _, v := range programs["generics"].([]any) {
			a := stringsOf(v)
			n := a[0]
			dir := fixture(n, a[1])
			put(join(dir, "src/helper.fy"), a[2])
			exe := join(dir, "build/native-app.exe")
			run(dir, n+" run", 42, "", "", image, "run")
			run(dir, n+" build", 0, prefix+"development, lock verified)\n", "", image, "build", "--locked")
			run(dir, n+" binary", 42, "", "", exe)
			if n == "identified-vector" {
				put(join(dir, "src/main.fy"), "module main;fn T id<T>(T value){return value;}fn i32 main(){return id<u16>(42);}")
				retained := id(exe)
				diag := run(dir, "unsupported signature", 3, "", "*", image, "check")
				if o.reference != "" {
					run(dir, "Go diagnostic", 3, "", diag, abs(o.reference), "check", "--locked")
				}
				for _, cmd := range []string{"build", "run"} {
					run(dir, "unsupported "+cmd, 3, "", diag, image, cmd, "--locked")
				}
				verify(retained)
			}
		}
		put(join(base, "src/main.fy"), strings.ReplaceAll(plain, "42", "43"))
		run(base, "stale lock", 7, "", "*", image, "build", "--locked")
		verify(old)
		alias := fixture("output-alias", "module main;fn i32 main(){return 0;}\n")
		outside := join(o.out, "outside", profile, tag)
		marker := join(outside, "native-app.exe")
		put(marker, "prior outside image")
		check(os.Symlink(outside, join(alias, "build")))
		run(alias, "alias", 6, "", "*", image, "build")
		must(string(read(marker)) == "prior outside image", "alias mutated")
		io := fixture("io", str(programs, "io"))
		invoke(io, "program streams", 134, want, "child stderr\n", stdin, append([]string{image, "run", "--"}, values...)...)
		for _, n := range []string{"ran.txt", "build"} {
			_, e := os.Stat(join(io, n))
			must(os.IsNotExist(e), "run side effect")
		}
		if profile == "development" && o.reference != "" {
			invoke(io, "Go streams", 134, want, "child stderr\n", stdin, append([]string{abs(o.reference), "run", "--locked", "--"}, values...)...)
		}
		trap := fixture("trap", "module main;fn i32 main(){assert(false);return 0;}\n")
		const diag = "trap: assertion-failed\n  at src/main.fy:1:27\n"
		if o.reference != "" {
			run(trap, "Go trap location", 5, "", diag, abs(o.reference), "run", "--release")
		}
		run(trap, "trap location", 5, "", diag, image, "run", "--release")
		run(fixture("negative", "module main;fn i32 main(){return -1;}\n"), "full Windows exit bits", 4294967295, "", "", image, "run")
		run(fixture("invalid", "module main;fn bool main(){return true;}\n"), "invalid entry", 2, "", "*", image, "build")
		run(fixture("missing", "module main;fn i32 main(){return 0;}\n"), "missing lock", 7, "", "*", image, "run", "--locked")
		run(fixture("output-limit", str(programs, "oversized")), "output cap", 6, "", "*", image, "run")
	}
	check(os.Remove(tmp))
	save(o.file("execution-receipt.json"), M{"schema": "fairyc.candidate-native-cli-execution/v1", "passed": true, "executions": calls, "profiles": o.profiles, "images": inputs, "productGoFrontendInvoked": false, "goReferenceInvocations": referenceRuns, "arguments": M{"values": values[:len(values)-1], "lastRepeatedByte": "x", "lastBytes": 8192}, "stdinSHA256": sum([]byte(stdin)), "programStdoutSHA256": sum([]byte(want)), "scratchDirectoryLeaks": false, "isolatedTemporaryDirectory": tmp, "isolatedTemporaryDirectoryRemoved": true, "verifierSHA256": sha("tools/candidatecheck/native.go")})
}
func workspaceCLI(o options) {
	must(strings.HasPrefix(rel(o.out), ".cache/"), "expected cache output")
	mkdir(o.out)
	fixture := abs(o.fixtures)
	oracle := load(join(fixture, "oracle.json"))
	orig := hashes(inventory(fixture, true))
	must(oracle["schema"] == "fairyc.candidate-entry-reference/v1", "entry oracle")
	var names []string
	for _, m := range rows(oracle["cases"]) {
		names = append(names, str(m, "name"))
	}
	slices.Sort(names)
	must(slices.Equal(names, []string{"Generic", "Missing", "Parameter", "Root", "WrongModule", "WrongResult"}), "oracle cases")
	var calls, inputs, cases, programs, failed []M
	invoke := func(dir string, t int, args ...string) result {
		x := execute(dir, t, nil, args...)
		calls = append(calls, M{"argv": args, "cwd": abs(dir), "seconds": x.elapsed, "exit": x.code, "stdoutBytes": len(x.out), "stdoutSHA256": sum(x.out), "stderr": string(x.diag)})
		save(o.file("invocations.json"), calls)
		return x
	}
	entry := o.file("main.fy")
	put(entry, "module main;\nimport file_cli as cli;\n@effects(filesystem,console) fn i32 main(){return cli::run();}\n")
	paths := closure(entry, "", project+"/src", sdk)
	for _, p := range append(paths, "tools/candidatecheck/native.go") {
		inputs = append(inputs, id(p))
	}
	tools := M{"compiler": id(abs(o.compiler)), "candidate": id(abs(o.candidate)), "builder": id(abs(o.builder))}
	if o.workspaceBuilder != "" {
		tools["workspaceBuilder"] = id(abs(o.workspaceBuilder))
	}
	list := o.file("sources.list")
	put(list, strings.Join(paths, "\n")+"\n")
	exe := o.file("compiler.exe")
	var reuse M
	const schema = "fairyc.candidate-workspace-emission/v1"
	if o.reuseBuild != "" {
		r := load(o.reuseBuild)
		must(r["schema"] == schema && r["passed"] == true && number(r, "sourceFiles") == len(paths) && sha(exe) == r["compilerSHA256"], "reuse receipt")
		fy := func(ms []M) M {
			s := M{}
			for _, m := range ms {
				if strings.HasSuffix(path(m), ".fy") {
					s[path(m)] = m["sha256"]
				}
			}
			return s
		}
		must(same(fy(inputs), fy(rows(r["sourceInputs"]))), "source drift")
		for _, k := range []string{"builder", "candidate"} {
			must(same(r["tools"].(M)[k], tools[k]), "tool drift")
		}
		reuse = M{"receiptSHA256": sha(o.reuseBuild), "compilerSHA256": sha(exe)}
	} else {
		invoke(".", 900, abs(o.builder), "--candidate", abs(o.candidate), "--manifest", list, "--frontend-timeout", "2m", "--output", exe, "--release").clean()
	}
	packet := o.file("workspace.bin")
	for _, m := range rows(oracle["cases"]) {
		n := str(m, "name")
		x := invoke(".", 60, exe, "--c-workspace", join(fixture, n), "--locked")
		x.want(number(m, "exit"))
		if n == "Root" {
			must(bytes.HasPrefix(x.clean(), []byte("FYCPARTS1\n")), "packet")
			write(packet, x.out)
		} else {
			must(len(x.out) == 0 && strings.Contains(string(x.diag), "root entry main::main"), n)
		}
		cases = append(cases, M{"name": n, "exit": x.code, "stdoutBytes": len(x.out), "stderr": string(x.diag)})
	}
	for _, p := range profiles() {
		exePath := o.file(p + ".exe")
		args := link(abs(o.builder), packet, exePath, false, p == "release", 0)
		if o.workspaceBuilder != "" {
			args = []string{abs(o.workspaceBuilder), "--candidate", exe, "--workspace", join(fixture, "Root"), "--locked", "--output", exePath}
			if p == "release" {
				args = append(args, "--release")
			}
		}
		invoke(".", 600, args...).clean()
		x := invoke(".", 60, exePath)
		must(len(x.want(42))+len(x.diag) == 0, "program output")
		programs = append(programs, M{"profile": p, "exit": 42, "sha256": sha(exePath), "cachedPacketUsed": o.workspaceBuilder == ""})
	}
	for _, n := range []string{"MissingLock", "StaleLock", "SyntaxError", "TypeError"} {
		dir := o.file(n)
		base := join(fixture, "Root")
		for file := range inventory(base, true) {
			write(join(dir, file), read(join(base, file)))
		}
		code := 3
		src := join(dir, "src/main.fy")
		switch n {
		case "MissingLock":
			check(os.Remove(join(dir, "fairy.lock")))
			code = 7
		case "StaleLock":
			put(src, "module main;fn i32 main(){return 9;}")
			code = 7
		case "SyntaxError":
			put(src, "module main;fn i32 main(){return ;")
		case "TypeError":
			put(src, "module main;fn i32 main(){return true;}")
			x := invoke(dir, 60, abs(o.compiler), "check")
			x.want(3)
			must(bytes.Contains(x.diag, []byte("E1009")), n)
		}
		before := hashes(inventory(dir, true))
		ref := invoke(dir, 60, abs(o.compiler), "experimental", "emit-workspace-c", "--target", "x86_64-windows-msvc", "--locked")
		ref.want(code)
		x := invoke(".", 60, exe, "--c-workspace", dir, "--locked")
		must(len(x.want(code)) == 0 && len(x.diag) > 0 && (n != "TypeError" || bytes.Contains(x.diag, []byte("E1009"))) && same(before, hashes(inventory(dir, true))), n)
		cases = append(cases, M{"name": n, "exit": code, "oracleExit": code, "stdoutBytes": 0, "stderr": string(x.diag), "workspaceUnchanged": true})
	}
	for _, args := range [][]string{{}, {"--c-workspace"}, {"--c-workspace", join(fixture, "Root"), "--bad"}, {"--c-workspace", ""}} {
		x := invoke(".", 60, append([]string{exe}, args...)...)
		must(len(x.want(2)) == 0 && len(x.diag) > 0, "invalid arguments")
	}
	if o.workspaceBuilder != "" {
		prev := o.file("previous.exe")
		for _, m := range cases {
			n := str(m, "name")
			if n == "Root" {
				continue
			}
			dir := join(fixture, n)
			if _, e := os.Stat(dir); os.IsNotExist(e) {
				dir = o.file(n)
			}
			put(prev, "previous image retained")
			x := invoke(".", 600, abs(o.workspaceBuilder), "--candidate", exe, "--workspace", dir, "--locked", "--output", prev)
			must(len(x.want(2)) == 0 && len(x.diag) > 0 && string(read(prev)) == "previous image retained", n)
			failed = append(failed, M{"name": n, "exit": 2, "previousImagePreserved": true})
		}
	}
	must(same(orig, hashes(inventory(fixture, true))), "fixture drift")
	for _, m := range inputs {
		verify(m)
	}
	checkTools(tools)
	r := M{"schema": schema, "passed": true, "sourceInputs": inputs, "tools": tools, "sourceFiles": len(paths), "compilerSHA256": sha(exe), "packetSHA256": sha(packet), "cases": cases, "programs": programs, "invalidArgumentCases": 4, "fixtureUnchanged": true, "GoFrontendFallback": false, "invocations": calls, "publicApiChanged": false, "sdkAbiChanged": false, "dbChanged": false, "ciChanged": false, "pushed": false}
	if reuse != nil {
		r["reusedBuild"] = reuse
	}
	if failed != nil {
		r["failedWorkspaceBuilds"] = failed
	}
	save(o.file("receipt.json"), r)
}
