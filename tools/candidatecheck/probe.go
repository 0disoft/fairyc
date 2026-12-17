package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

const lock = project + "/fairy.lock"
const companionName = "fairyc-candidate-build.exe"
const packName = "fairyc-runtime-assets.pack"
const driverSchema = "fairyc.candidate-authored-driver-build/v1"
const probeSchema = "fairyc.candidate-native-probe-build/v1"
const maxFiles = 1024
const maxBytes = 65536
const maxSet = 8 << 20

//go:embed full_cli_entry.fy
var fullEntry string

//go:embed command_entry.fy
var commandEntry string

//go:embed compiler_entry.fy
var compilerEntry string

func init() { actions["native-driver"] = driver; actions["native-probe"] = probe }
func (o options) entry() (string, string) {
	if o.compilerOnly {
		return compilerEntry, "private --c-project-file transport only"
	}
	if o.commandsOnly {
		return commandEntry, "authored check/build/run entry points with real OS argv"
	}
	return fullEntry, "authored file_cli::run with real OS argv"
}
func snapshot(paths []string) []M {
	must(len(paths) > 0 && len(paths) <= maxFiles, "source file count")
	total := len(paths) - 1
	var result []M
	for _, p := range paths {
		b := read(p)
		total += len(b)
		must(len(b) > 0 && len(b) <= maxBytes && total <= maxSet, "source bounds ", p)
		result = append(result, M{"path": p, "bytes": len(b), "sha256": sum(b)})
	}
	return result
}
func validateSources(inputs []M) {
	var paths []string
	for _, x := range inputs {
		paths = append(paths, verify(x))
	}
	snapshot(paths)
}
func manifest(inputs []M) string {
	var b strings.Builder
	for _, m := range inputs {
		b.WriteString(path(m) + "\n")
	}
	return b.String()
}
func profiles() []string { return []string{"development", "release"} }
func selectImage(r M, p string) M {
	var found M
	for _, m := range rows(r["images"]) {
		if m["profile"] == p {
			must(found == nil, "duplicate profile")
			found = m
		}
	}
	must(found != nil, "missing profile ", p)
	verify(found)
	return found
}
func checkTools(tools M) {
	for _, m := range tools {
		verify(m.(M))
	}
}

type logbook struct {
	dir   string
	calls []M
}

func (l *logbook) invoke(t int, args ...string) []byte {
	return l.record(execute(".", t, nil, args...), t, args)
}
func (l *logbook) record(x result, t int, args []string) []byte {
	m := M{"argv": args, "seconds": x.elapsed, "exit": x.code, "stdoutBytes": len(x.out), "stdoutSHA256": sum(x.out), "stderr": string(x.diag)}
	if x.err != nil && !isExit(x.err) {
		defer func() {
			if recover() != nil {
				panic(x.err)
			}
		}()
		m["exit"] = nil
		kind := fmt.Sprintf("%T", x.err)
		if errors.Is(x.err, context.DeadlineExceeded) {
			kind = "TimeoutExpired"
			m["timedOut"] = true
			m["timeoutSeconds"] = t
		} else if errors.Is(x.err, os.ErrNotExist) {
			kind = "FileNotFoundError"
		}
		m["error"] = M{"type": kind, "message": x.err.Error()}
	}
	l.calls = append(l.calls, m)
	if x.err != nil || x.code != 0 || len(x.diag) > 0 {
		for k, b := range map[string][]byte{"stdout": x.out, "stderr": x.diag} {
			n := fmt.Sprintf("invocation-%03d.%s.bin", len(l.calls), k)
			m[k+"Path"] = n
			check(os.WriteFile(join(l.dir, n), b, 0600))
		}
	}
	save(join(l.dir, "invocations.json"), l.calls)
	if x.err != nil {
		panic(x.err)
	}
	return x.clean()
}
func driver(o options) {
	fresh(o.out)
	entry := o.file("main.fy")
	put(entry, "module main;\nimport native_build_cli as cli;\n@effects(filesystem,console,environment,clock) fn i32 main(){return cli::run();}\n")
	paths := closure(entry, "", project+"/src", sdk)
	must(len(paths) <= 512, "driver source count")
	var src, raw, images []M
	for _, p := range paths {
		must(len(read(p)) <= 65536, "driver source size")
		src = append(src, id(p))
	}
	list := o.file("sources.list")
	put(list, manifest(src))
	tools := M{"candidate": id(abs(o.candidate)), "bootstrapBuilder": id(abs(o.builder))}
	calls := logbook{dir: o.out}
	packet := o.file("driver.bin")
	write(packet, calls.invoke(900, abs(o.candidate), "--c-project-file", list))
	asset := o.file("runtime.pack")
	var pack struct{ Sources []string }
	check(json.Unmarshal(calls.invoke(900, "go", "run", "./tools/runtimepack", "--kind", "windows", "--output", asset), &pack))
	must(len(pack.Sources) > 0, "runtime inputs")
	for _, p := range pack.Sources {
		raw = append(raw, id(p))
	}
	for _, p := range profiles() {
		dir := o.file(p)
		mkdir(dir)
		image := join(dir, companionName)
		args := []string{abs(o.builder), "--packet-input", packet, "--output", image}
		if p == "release" {
			args = append(args, "--release")
		}
		calls.invoke(900, args...)
		dst := join(dir, packName)
		write(dst, read(asset))
		images = append(images, M{"profile": p, "path": image, "sha256": sha(image), "assetPath": dst, "assetSHA256": sha(dst)})
	}
	for _, m := range append(src, raw...) {
		verify(m)
	}
	checkTools(tools)
	save(o.file("receipt.json"), M{"schema": driverSchema, "passed": true, "sourceFiles": len(paths), "sources": src, "runtimeSources": raw, "tools": tools, "invocations": calls.calls, "images": images, "packetSHA256": sha(packet), "goFrontendInvoked": false, "runtimeGoBuilderRequired": false, "bootstrapBuilderRequired": true})
}
func checkedDriver(p string) M {
	d := load(p)
	must(d["schema"] == driverSchema && d["passed"] == true && d["runtimeGoBuilderRequired"] == false && d["goFrontendInvoked"] == false, "driver receipt")
	src, rt := rows(d["sources"]), rows(d["runtimeSources"])
	must(len(src) > 0 && len(src) == number(d, "sourceFiles") && len(rt) > 0, "driver inputs")
	for _, m := range append(src, rt...) {
		verify(m)
	}
	return d
}
func emission(first M, seed, list, packet string) {
	passed(first)
	must(same(first["argv"], []string{seed, "--c-project-file", list}), "emitter args")
	b := read(packet)
	must(len(b) == number(first, "stdoutBytes") && sum(b) == first["stdoutSHA256"] && bytes.HasPrefix(b, []byte("FYCPARTS1\n")), "packet identity")
}
func versionText(x any) any {
	if m, ok := x.(M); ok {
		return m["text"]
	}
	return nil
}
func probe(o options) {
	origin := "explicit"
	if o.stack < 0 {
		origin = "seed PE"
		o.stack = stack(o.candidate)
	}
	must(o.stack >= 0 && o.stack <= 16<<20 && o.stack%65536 == 0, "invalid stack")
	fresh(o.out)
	body, scope := o.entry()
	entry := o.file("main.fy")
	put(entry, body)
	var meta M
	var version string
	if !o.compilerOnly && !o.commandsOnly {
		version, meta = generate(o.out)
	}
	src := snapshot(closure(entry, version, project+"/src", sdk))
	tools := M{"candidate": id(abs(o.candidate)), "builder": id(abs(o.builder))}
	if o.driver == "" {
		child := o
		child.out = o.file("native-driver")
		driver(child)
		o.driver = child.file("receipt.json")
	}
	d := checkedDriver(o.driver)
	tools["authoredDriverReceipt"] = id(abs(o.driver))
	lockHash := sha(lock)
	list := o.file("sources.list")
	packet := o.file("candidate-packet.bin")
	log := logbook{dir: o.out}
	var reuse M
	if o.reuse != "" {
		prior := abs(o.reuse)
		snap := join(prior, "source-snapshot.json")
		original := load(snap)
		old := rows(original["sources"])
		must(len(old) == len(src) && old[0]["sha256"] == src[0]["sha256"], "entry changed")
		for i := 1; i < len(old); i++ {
			if version != "" && path(src[i]) == rel(version) {
				src[i]["path"] = path(old[i])
			}
			must(same(old[i], src[i]), "source changed ", path(src[i]))
		}
		must(versionText(original["buildVersion"]) == versionText(meta) && same(original["tools"].(M)["candidate"], tools["candidate"]) && original["lockSHA256"] == lockHash, "snapshot drift")
		validateSources(old)
		src = old
		priorList := join(prior, "sources.list")
		must(string(read(priorList)) == manifest(src), "manifest drift")
		inv := join(prior, "invocations.json")
		var prev []M
		check(json.Unmarshal(read(inv), &prev))
		priorPacket := join(prior, "candidate-packet.bin")
		emission(prev[0], abs(o.candidate), priorList, priorPacket)
		prev[0]["reused"] = true
		log.calls = prev[:1]
		reuse = M{"path": prior, "sourceSnapshotSHA256": sha(snap), "invocationsSHA256": sha(inv), "packetSHA256": sha(priorPacket)}
		write(packet, read(priorPacket))
		must(sha(packet) == reuse["packetSHA256"], "packet drift")
		save(o.file("invocations.json"), log.calls)
	}
	put(list, manifest(src))
	save(o.file("source-snapshot.json"), M{"sources": src, "tools": tools, "lockSHA256": lockHash, "buildVersion": meta})
	if reuse == nil {
		write(packet, log.invoke(900, abs(o.candidate), "--c-project-file", list))
	}
	must(bytes.HasPrefix(read(packet), []byte("FYCPARTS1\n")), "packet signature")
	receipt := func(name string, images []M) {
		if meta != nil {
			verify(meta["template"].(M))
			verify(meta["oracle"].(M))
		}
		validateSources(src)
		checkTools(tools)
		for _, m := range images {
			verify(m)
		}
		must(sha(lock) == lockHash, "project lock drift")
		save(o.file(name), M{"schema": probeSchema, "passed": true, "entryScope": scope, "commandsOnly": o.commandsOnly, "compilerOnly": o.compilerOnly, "sources": src, "tools": tools, "buildVersion": meta, "frontendReuse": reuse, "lockSHA256": lockHash, "images": images, "candidatePacketSHA256": sha(packet), "invocations": log.calls, "stackReserveBytes": o.stack, "stackReserveOrigin": origin, "goFrontendInvoked": false, "productStackChanged": false, "productTimeoutChanged": false, "runtimeGoBuilderRequired": false})
	}
	var images []M
	for _, p := range profiles() {
		if len(o.profiles) > 0 && !slices.Contains(o.profiles, p) {
			continue
		}
		dir := o.file(p)
		mkdir(dir)
		image := join(dir, "fairyc.exe")
		log.invoke(900, link(abs(o.builder), packet, image, true, p == "release", o.stack)...)
		if meta != nil {
			must(string(log.invoke(30, image, "--version")) == meta["text"], "version drift")
		}
		if o.stack != 0 {
			must(stack(image) == o.stack, "stack drift")
		}
		provider := selectImage(d, p)
		dest := join(dir, companionName)
		pack := join(dir, packName)
		write(dest, read(path(provider)))
		write(pack, read(str(provider, "assetPath")))
		must(sha(pack) == provider["assetSHA256"] && sha(dest) == provider["sha256"], "driver mismatch")
		images = append(images, M{"profile": p, "path": image, "sha256": sha(image), "driverSHA256": sha(dest), "driverImplementation": "authored Fairy", "assetPath": pack, "assetSHA256": sha(pack)})
		receipt("receipt-"+p+".json", images[len(images)-1:])
	}
	receipt("receipt.json", images)
}
