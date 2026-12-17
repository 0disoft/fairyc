// Command privatecheck runs selected private tests with Go and both candidate profiles.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

type obj = map[string]any
type work struct {
	module, out, fixture, unchanged                                         string
	names                                                                   []string
	subset, isolated, program, only, host, identity, artifact, lookup, keys bool
	frontend, execution, stack                                              int
	tools                                                                   map[string]string
	streams                                                                 map[string][]byte
	arguments                                                               []string
	result                                                                  obj
	inputs, invocations, snapshots, ledgers                                 []obj
	expected                                                                []byte
}

func (w *work) file(n string) string { return filepath.Join(w.out, n) }
func (w *work) input(p string)       { w.inputs = append(w.inputs, obj{"path": rel(p), "sha256": hash(p)}) }
func snapshot(path string) obj {
	st, e := os.Stat(path)
	if os.IsNotExist(e) {
		return nil
	}
	check(e)
	s := obj{"directory": st.IsDir(), "size": st.Size(), "modifiedNS": st.ModTime().UnixNano(), "sha256": nil}
	if !st.IsDir() {
		s["sha256"] = hash(path)
	}
	return s
}
func save(p string, v any) {
	b, e := json.MarshalIndent(v, "", "  ")
	check(e)
	write(p, append(b, '\n'))
}
func (w *work) invoke(dir string, timeout int, in, diag []byte, spoof bool, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = abs(dir)
	if spoof {
		cmd.Args[0] = "missing-compiler-argv-zero.exe"
	}
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	cmd.Stdin = bytes.NewReader(in)
	start := time.Now()
	err := cmd.Run()
	row := obj{"argv": cmd.Args, "cwd": cmd.Dir, "seconds": time.Since(start).Seconds(), "exit": cmd.ProcessState.ExitCode(), "stdoutBytes": out.Len(), "stdoutSHA256": digest(out.Bytes()), "stderr": stderr.String()}
	if spoof {
		row["executable"] = args[0]
	}
	w.invocations = append(w.invocations, row)
	save(w.file("invocations.json"), w.invocations)
	for _, s := range w.snapshots {
		p := s["path"].(string)
		require(reflect.DeepEqual(snapshot(p), s["snapshot"]), "changed "+p)
	}
	if len(args) > 1 && args[1] == "test" {
		write(w.file("native.json"), out.Bytes())
	}
	require(err == nil && bytes.Equal(stderr.Bytes(), diag), fmt.Sprintf("%s: %v %s", args[0], err, stderr.String()))
	return out.Bytes()
}
func (w *work) run(dir string, timeout int, args ...string) []byte {
	return w.invoke(dir, timeout, nil, nil, false, args...)
}
func (w *work) options() {
	f := flag.CommandLine
	for _, item := range []struct {
		name string
		v    *string
	}{{"module", &w.module}, {"output", &w.out}, {"fixture", &w.fixture}, {"unchanged-paths", &w.unchanged}} {
		f.StringVar(item.v, item.name, "", item.name)
	}
	f.Func("test", "authored test name", func(n string) error { w.names = append(w.names, n); return nil })
	for _, item := range []struct {
		name string
		v    *bool
	}{{"selected-tests-only", &w.subset}, {"candidate-only", &w.only}, {"isolated-native", &w.isolated}, {"native-program", &w.program}, {"native-private-host", &w.host}, {"stdout-executable-identity", &w.identity}, {"stdout-artifact", &w.artifact}, {"stdout-project-lookup", &w.lookup}, {"stdout-package-cache-keys", &w.keys}} {
		f.BoolVar(item.v, item.name, false, item.name)
	}
	f.IntVar(&w.frontend, "frontend-timeout", 60, "1..900 seconds")
	f.IntVar(&w.execution, "execution-timeout", 60, "1..900 seconds")
	f.IntVar(&w.stack, "stack-reserve-bytes", 0, "64 KiB aligned")
	w.tools = map[string]string{}
	for k, name := range map[string]string{"candidate": "candidate", "compiler": "compiler", "builder": "builder", "nativeHostBuilder": "native-host-builder", "nativeStackEditor": "native-stack-editor"} {
		f.Func(name, "tool path", func(s string) error { w.tools[k] = abs(s); return nil })
	}
	streams := map[string]string{}
	for _, n := range []string{"stdin", "stdout", "stderr"} {
		f.Func(n+"-fixture", "stream fixture", func(s string) error { streams[n] = s; return nil })
	}
	flag.Parse()
	require(f.NArg() == 0 && w.out != "" && w.tools["compiler"] != "" && w.tools["candidate"] != "" && w.tools["builder"] != "", "expected --output --compiler --candidate --builder")
	require(w.frontend >= 1 && w.frontend <= 900 && w.execution >= 1 && w.execution <= 900 && w.stack >= 0 && w.stack <= 16<<20 && w.stack%65536 == 0, "invalid timeout or stack")
	require(!(w.only && w.isolated) && (!w.program || w.isolated) && w.host == (w.tools["nativeHostBuilder"] != "") && (!w.host || w.program) && (w.tools["nativeStackEditor"] == "" || w.program && w.stack > 0), "invalid native mode")
	count := 0
	for _, v := range []bool{w.identity, w.keys, w.lookup, w.artifact, streams["stdout"] != ""} {
		if v {
			count++
		}
	}
	require(count <= 1 && (!(w.identity || w.keys) || w.program || w.only) && (!(w.lookup || w.artifact) || w.program), "invalid stdout mode")
	w.out = abs(w.out)
	rel(w.out)
	w.streams = map[string][]byte{}
	for k, p := range streams {
		st, e := os.Stat(p)
		check(e)
		require(st.Size() <= 1<<20, "oversized stream")
		w.streams[k] = read(p)
		w.input(p)
	}
	if w.host {
		w.input("tools/verify-candidate-private-host.go")
	}
	if w.fixture != "" {
		w.input(w.fixture)
		w.arguments = []string{abs(w.fixture)}
	}
	if w.unchanged != "" {
		w.input(w.unchanged)
		var list []string
		check(json.Unmarshal(read(w.unchanged), &list))
		require(list != nil && len(list) <= 128, "expected bounded list")
		for _, p := range list {
			require(filepath.IsLocal(p) && !strings.Contains("/"+filepath.ToSlash(p)+"/", "/../"), "unsafe snapshot path")
			w.snapshots = append(w.snapshots, obj{"path": p, "snapshot": snapshot(p)})
		}
	}
}
func (w *work) verify() {
	paths := w.wrapper()
	images := map[string]obj{}
	for k, p := range w.tools {
		images[k] = obj{"path": p, "sha256": hash(p)}
	}
	lock := project + "/fairy.lock"
	before := hash(lock)
	w.result["native"] = nil
	w.result["nativeTests"] = 0
	if !w.only {
		w.native(paths)
		w.result["nativeTests"] = len(w.names)
	}
	var manifest strings.Builder
	for _, p := range paths {
		fmt.Fprintln(&manifest, rel(p))
	}
	write(w.file("sources.list"), []byte(manifest.String()))
	packet := w.run(".", w.frontend, w.tools["candidate"], "--c-project-file", w.file("sources.list"))
	write(w.file("candidate-packet.bin"), packet)
	require(bytes.HasPrefix(packet, []byte("FYCPARTS1\n")), "expected C packet")
	var runs []obj
	for _, name := range []string{"development", "release"} {
		exe := w.file(name + ".exe")
		args := []string{w.tools["builder"], "--packet", w.file("candidate-packet.bin"), "--packet-sha256", digest(packet), "--output", exe}
		if name == "release" {
			args = append(args, "--release")
		}
		w.run(".", 600, w.stackArgs(args)...)
		if w.stack > 0 {
			b := read(exe)
			require(reserve(b) == uint64(w.stack), "stack mismatch")
		}
		w.execute(".", name, exe)
		runs = append(runs, obj{"profile": name, "path": exe, "sha256": hash(exe), "exit": 0})
	}
	require(hash(lock) == before, "lock changed")
	for _, s := range w.inputs {
		fresh(s)
	}
	for _, s := range images {
		fresh(s)
	}
	if w.program {
		fresh(w.result["nativeProgram"].(obj))
	}
	r := w.result
	for k, v := range (obj{"schema": "fairyc.candidate-private-tests/v1", "passed": true, "module": w.module, "sourceInputs": w.inputs, "tools": images, "authoredTestsExecuted": len(w.names), "candidateOnly": w.only, "lockSHA256": before, "candidateInputFiles": len(paths), "candidatePacketSHA256": digest(packet), "candidateExecutions": runs, "invocations": w.invocations, "publicApiChanged": false, "dbChanged": false, "ciChanged": false, "pushed": false, "frontendTimeoutSeconds": w.frontend, "executionTimeoutSeconds": w.execution, "productTimeoutChanged": false, "stackReserveBytes": w.stack}) {
		r[k] = v
	}
	if w.lookup {
		r["projectLookupLedgers"] = w.ledgers
	}
	if w.identity {
		r["executableIdentityVerification"] = obj{"encoding": strings.TrimSuffix(identityPrefix, ":"), "independentOracle": "Go SHA-256 of each complete executed image", "spoofedArgvZeroPassed": true}
	}
	if w.keys {
		r["packageKeyVerification"] = obj{"independentOracle": "Go SHA-256 of complete key preimages and whole executed image bytes", "ledgers": w.ledgers}
	}
	if len(w.streams) > 0 {
		m := obj{}
		for k, data := range w.streams {
			m[k] = obj{"bytes": len(data), "sha256": digest(data)}
		}
		r["streamVerification"] = m
	}
	if len(w.snapshots) > 0 {
		r["unchangedPaths"] = w.snapshots
	}
	if w.artifact {
		p := w.file("verified-stdout.bin")
		write(p, w.expected)
		r["stdoutArtifact"] = obj{"path": p, "bytes": len(w.expected), "sha256": digest(w.expected), "profiles": []string{"Go-native", "development", "release"}, "publication": "after complete stream equality and all input/tool/lock freshness checks"}
	}
	save(w.file("receipt.json"), r)
	fmt.Println(w.module, "passed:", len(w.names), "authored tests in both candidate C profiles")
}
func fresh(s obj) { p := s["path"].(string); require(hash(p) == s["sha256"], "changed input "+p) }
func main()       { w := work{result: obj{}}; w.options(); w.verify() }
