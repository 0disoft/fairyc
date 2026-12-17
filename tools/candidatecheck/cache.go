package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed cache-vector.fy
var vector string

//go:embed cache-forwarded.fy
var forwarded string

const plain = "module main;fn i32 main(){return 42;}\n"
const helperFY = "module helper;pub fn T id<T>(T value){return value;}\n"
const projectKey = "FYCKEYS0"
const unitKey = "FYPUNIT0"

type streams struct{ out, err string }

func (s streams) expect(out, err string) { must(s == streams{out, err}, "unexpected streams: ", s) }
func (s streams) updated() {
	must(strings.Contains(s.out, "lock updated") && s.err == "", "expected lock update ", s)
}
func (s streams) equal(other streams) { must(s == other, "stream mismatch ", s, other) }

type cacheCase struct {
	options
	profile, image, root, cache, suffix string
	events                              *[]M
}

func init() {
	for _, mode := range []string{"check-cache-cli", "mixed-cache-cli", "native-cache-cli"} {
		actions[mode] = cacheCLI
	}
}
func cacheCLI(o options) {
	goRef := o.goReceipt != ""
	if goRef {
		must(o.mode == "check-cache-cli" && o.receipt == "" && len(o.profiles) == 0, "invalid Go reference mode")
		o.receipt = o.goReceipt
	}
	receipt, reference := id(rel(o.receipt)), id(abs(o.reference))
	o.reference = path(reference)
	b := load(o.receipt)
	must(b["passed"] == true && b["goFrontendInvoked"] == goRef, "wrong build")
	if goRef {
		b["sources"] = b["inputs"]
		m := b["image"].(M)
		m["profile"] = "go-reference"
		b["images"] = []any{m}
	} else {
		must(len(rows(b["images"])) == 2, "both profiles required")
		for _, p := range profiles() {
			selectImage(b, p)
		}
	}
	inputs := append(rows(b["sources"]), id("tools/candidatecheck/cache.go"))
	if o.mode == "mixed-cache-cli" {
		inputs = append(inputs, id("tools/candidatefixture/main.go"), id("tools/candidatefixture/sources.json"))
	}
	if o.mode == "native-cache-cli" {
		inputs = append(inputs, id("tools/candidatecheck/cache-vector.fy"), id("tools/candidatecheck/cache-forwarded.fy"))
	}
	lockHash := sha(lock)
	if !goRef && o.mode == "check-cache-cli" {
		must(lockHash == b["lockSHA256"], "lock changed")
	}
	validate := func() {
		verify(receipt)
		verify(reference)
		for _, m := range inputs {
			verify(m)
		}
		for _, m := range rows(b["images"]) {
			p := verify(m)
			if o.mode != "check-cache-cli" {
				must(sha(join(filepath.Dir(p), companionName)) == m["driverSHA256"], "companion drift")
			}
		}
	}
	validate()
	fresh(o.out)
	suffix := ""
	if o.mode != "mixed-cache-cli" {
		help := run(".", 30, o.reference, "--help")
		if !goRef && b["commandsOnly"] != true {
			suffix = "\n" + string(help)
		}
	}
	var selected, events []M
	for _, m := range rows(b["images"]) {
		p := str(m, "profile")
		if len(o.profiles) > 0 && !slices.Contains(o.profiles, p) {
			continue
		}
		selected = append(selected, m)
		base := o.file(p)
		c := cacheCase{o, p, path(m), base, join(base, "캐시 한글"), suffix, &events}
		switch o.mode {
		case "check-cache-cli":
			c.checkCache()
		case "native-cache-cli":
			c.cache = join(base, "캐시 root")
			c.nativeCache()
		case "mixed-cache-cli":
			c.cache = join(base, "cache")
			c.mixedCache()
		}
		c.noStage()
	}
	must(len(selected) > 0 && sha(lock) == lockHash, "missing profile or lock drift")
	validate()
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-" + o.mode + "/v0", "passed": true, "candidateCVerified": !goRef, "goFrontendInvoked": goRef, "buildReceipt": receipt, "buildReceiptSHA256": receipt["sha256"], "rootLockSHA256": lockHash, "sourceInputs": inputs, "reference": reference, "referenceSHA256": reference["sha256"], "images": selected, "executions": events, "explicitRoot": true, "defaultCacheEnabled": false, "publicGoCliChanged": false, "publicApiChanged": false, "sdkAbiChanged": false, "dbChanged": false, "ciChanged": false, "pushed": false})
}
func (c cacheCase) call(exe, dir, label string, code int, status string, args ...string) streams {
	argv := append([]string{exe}, args...)
	x := execute(dir, 900, nil, argv...)
	row := M{"label": c.profile + " " + label, "image": exe, "argv": argv, "cwd": dir, "seconds": x.elapsed, "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag)}
	if c.mode == "check-cache-cli" {
		row["argv"] = args
	}
	if len(args) > 0 {
		row["command"] = args[0]
		row["flags"] = args[1:]
	}
	*c.events = append(*c.events, row)
	save(c.file("executions.json"), *c.events)
	x.want(code)
	if status != "" {
		status = "cache: " + status + "\n"
	}
	diag, ok := strings.CutPrefix(string(x.diag), status)
	must(ok, "expected ", status, row)
	return streams{string(x.out), diag}
}
func (c cacheCase) cached(dir, cmd string, locked bool, code int, status, label string, extra ...string) streams {
	args := []string{cmd}
	if locked {
		args = append(args, "--locked")
	}
	args = append(args, "--cache-root", c.cache, "--cache-status")
	return c.call(c.image, dir, label, code, status, append(args, extra...)...)
}
func (c cacheCase) oracle(dir, cmd string, code int) streams {
	return c.call(c.reference, dir, "Go "+cmd, code, "", cmd, "--locked")
}
func (c cacheCase) leaves(key string) []string {
	pp, e := filepath.Glob(join(c.cache, "fyproject0-*.fyc"))
	check(e)
	if key == "" {
		return pp
	}
	return slices.DeleteFunc(pp, func(p string) bool { b := read(p); return len(b) < 24 || string(b[16:24]) != key })
}
func (c cacheCase) state(times bool) M {
	r := M{}
	for _, p := range c.leaves("") {
		m := id(p)
		if times {
			st, e := os.Stat(p)
			check(e)
			m["time"] = st.ModTime().UnixNano()
		}
		r[p] = m
	}
	return r
}
func (c cacheCase) noStage() {
	pp, e := filepath.Glob(join(c.cache, ".stage*"))
	check(e)
	must(len(pp) == 0, "staging leak")
}
func (c cacheCase) manifest(uid string) string {
	return fmt.Sprintf("schema='fairyc.manifest/v1'\n[package]\nuid='example.%s.%s'\nname='cache-app'\nversion='0.1.0'\nlanguage='fairyc-language/20'\nsource='src'\n", strings.TrimSuffix(c.mode, "-cli"), uid)
}
func (c cacheCase) workspace(name, uid, body string) string {
	dir := join(c.root, name)
	put(join(dir, "fairy.toml"), c.manifest(uid))
	put(join(dir, "src/main.fy"), body)
	return dir
}
func (c cacheCase) first() M {
	must(len(c.leaves("")) == 2 && len(c.leaves(projectKey)) == 1 && len(c.leaves(unitKey)) == 1, "cache kinds")
	return c.state(true)
}
func (c cacheCase) checkCache() {
	mkdir(c.cache)
	base := c.workspace("프로젝트", c.profile, plain)
	source := join(base, "src/main.fy")
	run := func(locked bool, code int, status string) streams {
		return c.cached(base, "check", locked, code, status, "check "+status)
	}
	run(false, 0, "cold stored").updated()
	before := c.first()
	got := run(true, 0, "hit")
	want := c.oracle(base, "check", 0)
	got.equal(want)
	must(same(before, c.state(true)), "unexpected rewrite")
	c.call(c.image, base, "silent", 0, "", "check", "--locked", "--cache-root", c.cache).equal(want)
	put(c.leaves(projectKey)[0], "broken")
	run(true, 0, "units hit").equal(want)
	run(true, 0, "hit").equal(want)
	c.call(c.image, base, "missing", 0, "cold uncached", "check", "--locked", "--cache-root", join(c.cache, "missing"), "--cache-status").equal(want)
	put(source, strings.ReplaceAll(plain, "42", "43"))
	run(false, 0, "cold stored").updated()
	run(true, 0, "hit").equal(c.oracle(base, "check", 0))
	retained := c.state(false)
	put(source, strings.ReplaceAll(plain, "42", "true"))
	run(false, 3, "cold uncached").equal(c.oracle(base, "check", 3))
	must(same(retained, c.state(false)), "invalid body cached")
	invalid := "fairyc: command \"check\" accepts only optional --locked\n" + c.suffix
	status := "fairyc: --cache-status requires --cache-root\n"
	if c.suffix != "" {
		status = invalid
	}
	c.call(c.image, base, "missing root", 2, "", "check", "--cache-status").expect("", status)
	c.call(c.image, base, "duplicate", 2, "", "check", "--cache-root", c.cache, "--cache-root", c.cache).expect("", "fairyc: command \"check\" received --cache-root more than once\n"+c.suffix)
	c.call(c.image, base, "invalid", 2, "", "check", "--bad").expect("", invalid)
	c.noStage()
	for _, n := range []string{"generic", "vec"} {
		body := "module main;import helper as h;fn i32 main(){return h::id<i32>(42);}\n"
		if n == "vec" {
			body = "module main;import helper as h;import std::vec as v;fn i32 main(){var v::Vec<i32> items=v::empty<i32>();discard v::push<i32>(ref mut items,h::id<i32>(1));return h::id<i32>(42);}\n"
		}
		uid := c.profile + "." + n
		dir := c.workspace(n, uid, body)
		put(join(dir, "fairy.toml"), c.manifest(uid)+"[workspace]\nmembers=['helper']\n[dependencies.h]\npath='helper'\nversion='0.1.0'\nfeatures=[]\n")
		put(join(dir, "helper/fairy.toml"), c.manifest("helper"))
		put(join(dir, "helper/src/helper.fy"), helperFY)
		c.cached(dir, "check", false, 0, "cold stored", n).updated()
		c.cached(dir, "check", true, 0, "hit", n).equal(c.oracle(dir, "check", 0))
	}
}
func (c cacheCase) nativeCache() {
	mkdir(c.cache)
	fixture := func(n, s string) string { return c.workspace("한글 "+n, c.profile+"."+n, s) }
	build := func(dir string) string {
		c.cached(dir, "build", false, 0, "cold stored", "build").expect("built: build/cache-app.exe (x86_64-windows-msvc, development, lock updated)\n", "")
		product := join(dir, "build/cache-app.exe")
		c.call(product, dir, "execute", 42, "").expect("", "")
		return product
	}
	base := fixture("plain", plain)
	p := build(base)
	before := c.first()
	c.cached(base, "run", true, 42, "hit", "run").expect("", "")
	c.oracle(base, "run", 42).expect("", "")
	must(same(before, c.state(true)), "cache rewrite")
	c.call(c.image, base, "silent", 42, "", "run", "--locked", "--cache-root", c.cache).expect("", "")
	c.call(c.image, base, "missing", 42, "cold uncached", "run", "--locked", "--cache-root", join(c.cache, "missing"), "--cache-status").expect("", "")
	prior := sha(p)
	put(join(base, "src/main.fy"), strings.ReplaceAll(plain, "42", "true"))
	c.cached(base, "build", false, 3, "cold uncached", "invalid").equal(c.oracle(base, "build", 3))
	must(prior == sha(p) && same(before, c.state(true)), "invalid build published")
	c.call(c.image, base, "missing root", 2, "", "build", "--cache-status").expect("", "fairyc: --cache-status requires --cache-root\n"+c.suffix)
	c.call(c.image, base, "duplicate", 2, "", "run", "--cache-root", c.cache, "--cache-root", c.cache).expect("", "fairyc: command \"run\" received --cache-root more than once\n"+c.suffix)
	v := fixture("generic-vec", vector)
	put(join(v, "src/helper.fy"), helperFY)
	build(v)
	c.cached(v, "run", true, 42, "hit", "Vec").expect("", "")
	c.cached(fixture("argv", forwarded), "run", false, 42, "cold stored", "argv", "--", "--cache-root", "--cache-status").expect("", "")
}
func (c cacheCase) mixedCache() {
	base := join(c.root, "fixtures")
	run(".", 120, "go", "run", "./tools/candidatefixture", "mixed", "--output", base)
	mkdir(c.cache)
	root := join(base, "Base")
	call := func(cmd string, locked bool, code int, status string) streams {
		return c.cached(root, cmd, locked, code, status, cmd+" "+status)
	}
	call("check", false, 0, "cold stored")
	must(len(c.leaves("")) == 4, "mixed population")
	call("check", true, 0, "hit").equal(c.oracle(root, "check", 0))
	put(c.leaves(projectKey)[0], "broken")
	put(c.leaves(unitKey)[0], "broken")
	call("check", true, 0, "mixed")
	call("check", true, 0, "hit")
	helper := join(root, "helper/src/helper.fy")
	edit := func(p, a, b string) {
		s := string(read(p))
		must(strings.Contains(s, a), "missing fixture input")
		put(p, strings.ReplaceAll(s, a, b))
	}
	edit(helper, "42", "43")
	call("check", false, 0, "mixed")
	call("run", true, 44, "hit").expect("", "")
	edit(join(root, "src/main.fy"), "h::get()+o::one()", "h::get()+o::one()+1")
	before := c.leaves(projectKey)
	call("build", false, 0, "mixed")
	newest := slices.DeleteFunc(c.leaves(projectKey), func(s string) bool { return slices.Contains(before, s) })
	must(len(newest) == 1, "project cache generation")
	call("run", true, 45, "hit").expect("", "")
	product := id(join(root, "build/mixed-cache.exe"))
	put(newest[0], "broken")
	call("check", true, 0, "units hit").equal(c.oracle(root, "check", 0))
	retained := c.state(false)
	edit(helper, "return 43", "return true")
	call("build", false, 3, "cold uncached").equal(c.oracle(root, "check", 3))
	verify(product)
	must(same(retained, c.state(false)), "invalid publication")
	edit(helper, "return true", "return 43")
	edit(helper, "pub fn", "@effects(console) pub fn")
	call("check", false, 0, "mixed")
	call("run", true, 45, "hit").expect("", "")
	for n, code := range map[string]int{"Generic": 43, "Vec": 44} {
		selected := c
		selected.cache = join(c.root, n)
		mkdir(selected.cache)
		selected.cached(join(base, n), "check", false, 0, "cold stored", n)
		selected.cached(join(base, n+"Edit"), "run", false, code, "mixed", n)
	}
}
