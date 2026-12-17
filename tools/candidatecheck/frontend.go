package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func init() {
	actions["observe-frontend"] = frontend
	actions["frontend-corpus"] = frontCorpus
	actions["check-probe"] = checkProbe
	actions["lock-write-faults"] = lockFaults
}
func atomicSave(p string, x any) { save(p+".tmp", x); check(os.Rename(p+".tmp", p)) }

type capStream struct {
	f        *os.File
	left     int
	cancel   context.CancelFunc
	overflow bool
}

func (c *capStream) Write(p []byte) (int, error) {
	n := min(c.left, len(p))
	c.left -= n
	if n < len(p) {
		c.overflow = true
		c.cancel()
	}
	if n != 0 {
		if _, err := c.f.Write(p[:n]); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}
func frontend(o options) {
	must(o.timeout > 0 && o.timeout <= 900, "timeout")
	exe, list := abs(o.candidate), abs(o.manifest)
	mkdir(o.out)
	files, e := os.ReadDir(o.out)
	check(e)
	must(len(files) == 0, "expected empty output")
	var inputs []M
	for _, p := range strings.Split(strings.TrimPrefix(string(read(list)), "\ufeff"), "\n") {
		if p = strings.TrimSuffix(p, "\r"); p != "" {
			inputs = append(inputs, id(abs(p)))
		}
	}
	must(len(inputs) > 0 && len(inputs) <= 512, "source count")
	image, manifest := id(exe), id(list)
	atomicSave(o.file("source-inputs.json"), inputs)
	open := func(n string) *os.File { f, e := os.Create(o.file(n)); check(e); return f }
	packet, diag, events := open("packet.bin"), open("stderr.bin"), open("events.jsonl")
	defer packet.Close()
	defer diag.Close()
	defer events.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(o.timeout)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--c-project-file", list)
	pipe, e := cmd.StderrPipe()
	check(e)
	stream := &capStream{packet, 96 << 20, cancel, false}
	cmd.Stdout = stream
	start := time.Now()
	check(cmd.Start())
	done := false
	defer func() {
		if !done {
			cancel()
			pipe.Close()
			cmd.Wait()
		}
	}()
	lines := make(chan []byte, 16)
	stop := make(chan struct{})
	defer close(stop)
	readerErr := make(chan error, 1)
	go func() {
		defer close(lines)
		r := bufio.NewReaderSize(pipe, 65536)
		for {
			b, e := r.ReadSlice(10)
			if len(b) > 0 {
				select {
				case lines <- bytes.Clone(b):
				case <-stop:
					return
				}
			}
			if e != nil && e != bufio.ErrBufferFull {
				readerErr <- e
				return
			}
		}
	}()
	marker := regexp.MustCompile(`^FC_PROFILE\s+(\S+)\s+(\d+)\s+(\d+)(?:\s+(\d+))?\s*$`)
	count, total := 0, 0
	var latest M
	diagnostics := []M{}
	progress := func() {
		atomicSave(o.file("progress.json"), M{"status": "running", "pid": cmd.Process.Pid, "seconds": time.Since(start).Seconds(), "events": count, "latest": latest})
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	progress()
	for lines != nil {
		select {
		case <-ticker.C:
			progress()
		case b, ok := <-lines:
			if !ok {
				lines = nil
				continue
			}
			total += len(b)
			if total > 8<<20 {
				cancel()
				continue
			}
			_, e := diag.Write(b)
			check(e)
			s := strings.TrimRight(string(b), "\r\n")
			elapsed := time.Since(start).Seconds()
			if m := marker.FindStringSubmatch(s); m != nil {
				latest = M{"phase": m[1], "seconds": elapsed, "first": asInt(m[2]), "stop": asInt(m[3]), "work": nil}
				if m[4] != "" {
					latest["work"] = asInt(m[4])
				}
				count++
				check(json.NewEncoder(events).Encode(latest))
			} else if s != "" {
				diagnostics = append(diagnostics, M{"seconds": elapsed, "text": s})
			}
		}
	}
	err := cmd.Wait()
	done = true
	duration := time.Since(start).Seconds()
	reader := <-readerErr
	timed := ctx.Err() == context.DeadlineExceeded
	limit := stream.overflow || total > 8<<20
	check(packet.Sync())
	check(diag.Sync())
	check(events.Sync())
	unchanged := true
	for _, m := range append(inputs, image, manifest) {
		b, e := os.ReadFile(path(m))
		if e != nil || sum(b) != m["sha256"] {
			unchanged = false
		}
	}
	blob := read(packet.Name())
	complete := err == nil && reader == io.EOF && !timed && !limit && len(blob) > 0 && len(blob) <= 96<<20
	passed := complete && unchanged && (count > 0 || !o.requireProfile)
	atomicSave(o.file("receipt.json"), M{"schema": "fairyc.candidate-frontend-observation/v1", "passed": passed, "argv": cmd.Args, "candidateSHA256": image["sha256"], "manifestSHA256": manifest["sha256"], "sourceFiles": len(inputs), "sourceUnchanged": unchanged, "timeoutSeconds": o.timeout, "timedOut": timed, "streamLimitExceeded": limit, "exit": cmd.ProcessState.ExitCode(), "seconds": duration, "stdoutComplete": complete, "packetBytes": len(blob), "packetSHA256": sum(blob), "profileEvents": count, "diagnostics": diagnostics, "latest": latest, "productTimeoutChanged": false, "promotionGateReady": false})
	atomicSave(o.file("progress.json"), M{"status": "completed", "pid": cmd.Process.Pid, "seconds": duration, "events": count, "latest": latest, "passed": passed, "timedOut": timed})
	must(passed, "incomplete frontend observation")
}
func lockFaults(o options) {
	paths := closure(project+"/probes/project_lock_write_faults.fy", "", project+"/src", sdk)
	list := o.file("sources.list")
	put(list, strings.Join(paths, "\n")+"\n")
	var src []M
	for _, p := range append(paths, "tools/candidatecheck/frontend.go", "tools/candidate/fairyc-candidate-lock-write-faults/main.go", o.candidate, o.input) {
		src = append(src, id(rel(p)))
	}
	packet := o.file("packet.bin")
	write(packet, run(".", 600, abs(o.candidate), "--c-project-file", list))
	execute(".", 900, nil, "go", "run", "./tools/candidate/fairyc-candidate-lock-write-faults", packet, abs(o.input), o.out).want(0)
	for _, m := range src {
		verify(m)
	}
	r := load(o.file("receipt.json"))
	r["sourceInputs"] = src
	save(o.file("receipt.json"), r)
}
func checkProbe(o options) {
	o.stack = max(o.stack, 0)
	must(o.stack == 0 || o.editor != "", "stack editor required")
	fresh(o.out)
	entry := o.file("main.fy")
	put(entry, "module main;\nimport project_check_cli as cli;\n@effects(filesystem,console) fn i32 main(){return cli::arguments();}\n")
	paths := closure(entry, "", project+"/src", sdk)
	src := snapshot(paths)
	list := o.file("sources.list")
	put(list, manifest(src))
	tools := M{"candidate": id(abs(o.candidate)), "builder": id(abs(o.builder)), "bootstrap": id(abs(o.bootstrap))}
	if o.editor != "" {
		tools["nativeStackEditor"] = id(abs(o.editor))
	}
	var calls, dispatch, copied, images []M
	files, e := filepath.Glob(project + "/src/*.fy")
	check(e)
	for _, p := range files {
		m := id(rel(p))
		m["bytes"] = len(read(p))
		dispatch = append(dispatch, m)
	}
	call := func(dir string, t int, args ...string) []byte {
		x := execute(dir, t, nil, args...)
		calls = append(calls, M{"argv": args, "cwd": abs(dir), "seconds": x.elapsed, "exit": x.code, "stdoutBytes": len(x.out), "stdoutSHA256": sum(x.out), "stderr": string(x.diag)})
		save(o.file("invocations.json"), calls)
		return x.clean()
	}
	goCLI := abs(o.bootstrap)
	call(project, 120, goCLI, "check")
	locked := id(lock)
	native := o.file("native-project")
	write(join(native, "fairy.toml"), read(project+"/fairy.toml"))
	for _, p := range paths {
		if p == rel(entry) || strings.HasPrefix(p, project+"/src/") {
			dst := join(native, "src", filepath.Base(p))
			_, e := os.Stat(dst)
			must(os.IsNotExist(e), "duplicate input")
			write(dst, read(p))
			m := id(dst)
			must(m["sha256"] == sha(p), "copy")
			m["source"] = p
			copied = append(copied, m)
		}
	}
	call(native, 120, goCLI, "check")
	if _, e := os.Stat(join(native, "fairy.lock")); os.IsNotExist(e) {
		call(native, 120, goCLI, "lock")
	}
	call(native, 900, goCLI, "build", "--locked")
	dispatcher := o.file("go-dispatch.exe")
	write(dispatcher, read(join(native, "build/lexer-candidate.exe")))
	if o.stack != 0 {
		call(".", 30, abs(o.editor), "/nologo", fmt.Sprintf("/stack:%d", o.stack), dispatcher)
	}
	packet := o.file("candidate-packet.bin")
	write(packet, call(".", 900, abs(o.candidate), "--c-project-file", list))
	must(bytes.HasPrefix(read(packet), []byte("FYCPARTS1\n")), "packet")
	for _, p := range profiles() {
		image := o.file(p + ".exe")
		call(".", 600, link(abs(o.builder), packet, image, false, p == "release", o.stack)...)
		m := id(image)
		m["profile"] = p
		images = append(images, m)
	}
	for _, items := range [][]M{src, dispatch, copied} {
		for _, m := range items {
			verify(m)
		}
	}
	verify(locked)
	checkTools(tools)
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-check-build/v1", "entryScope": "project_check_cli::arguments with real OS argv; excludes file_cli dispatcher", "sources": src, "dispatcherSources": dispatch, "dispatcherImage": id(dispatcher), "lockSHA256": locked["sha256"], "tools": tools, "images": images, "candidatePacketSHA256": sha(packet), "invocations": calls, "stackReserveBytes": o.stack, "productStackChanged": false, "nativeIsolation": M{"path": native, "copiedInputs": copied}})
}
func frontCorpus(o options) {
	d := differential{options: o, inputs: map[string]M{}}
	tools := []M{id(abs(o.reference)), id(abs(o.candidate))}
	allStatus, allFirst, matched := true, true, 0
	for _, family := range []string{"semantic", "resource"} {
		file := join("spec/fixtures", family, "manifest-v0.json")
		for i, c := range rows(load(file)["cases"]) {
			n := str(c, "id")
			dir := join(o.out, family, n)
			d.workspace(dir, fmt.Sprintf("fixture.%s.case%d", family, i), "frontend-fixture")
			inputs := d.fixture(dir, c, family, false)
			for i, m := range inputs {
				inputs[i] = M{"original": path(m), "sourceSHA256": m["sha256"], "projectSource": m["workspacePath"]}
			}
			obs := []M{}
			for i, t := range tools {
				m := observe(path(t), dir, 60, "check")
				must(m["timedOut"] == false, "timeout")
				m["engine"] = []string{"go", "candidate"}[i]
				for _, diag := range m["diagnostics"].([]M) {
					delete(diag, "source")
				}
				obs = append(obs, m)
			}
			a, b := obs[0], obs[1]
			exp := c["expect"].(M)
			ok := (a["exit"] == 0) == (exp["status"] == "pass")
			if v, has := exp["diagnostics"]; has && len(rows(v)) > 0 {
				ok = ok && firstDiag(a)["code"] == rows(v)[0]["code"]
			}
			status := (a["exit"] == 0) == (b["exit"] == 0)
			first := same(firstDiag(a), firstDiag(b))
			allStatus = allStatus && status
			allFirst = allFirst && first
			if status && first && ok {
				matched++
			}
			d.obs = append(d.obs, M{"family": family, "id": n, "manifestSHA256": sha(file), "expected": exp["status"], "sources": inputs, "observations": obs, "statusMatch": status, "firstDiagnosticMatch": first, "goMatchesFixture": ok})
			save(o.file("observations.json"), d.obs)
		}
	}
	for _, m := range tools {
		verify(m)
	}
	for _, m := range d.obs {
		must(m["goMatchesFixture"] == true, "oracle mismatch ", m["id"])
	}
	save(o.file("receipt.json"), M{"schema": "fairyc.candidate-frontend-corpus-probe/v1", "scriptSHA256": sha("tools/candidatecheck/frontend.go"), "allStatusMatch": allStatus, "allFirstDiagnosticMatch": allFirst, "cases": len(d.obs), "matched": matched, "candidateSHA256": tools[1]["sha256"], "oracleSHA256": tools[0]["sha256"], "rows": d.obs})
}
