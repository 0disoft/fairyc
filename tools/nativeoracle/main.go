// Command nativeoracle compares the authored Windows implementation with the
// Go packet, binary format, runtime and toolchain oracles.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
)

type obj = map[string]any
type spec struct{ module, fixture, tests string }

var cases = map[string]spec{
	"coff":              {"native_coff", "cases.bin", "matches_go_coff_reports_and_project_admission"},
	"pe":                {"native_pe", "cases.bin", "matches_go_pe_and_unwind_reports"},
	"runtime-selection": {"native_runtime", "runtime-cases.bin", "matches_go_symbols_closures_order_and_diagnostics selection_is_inert_and_bounds_diagnostics"},
	"runtime-packaging": {"native_runtime_assets", "cases.bin", "matches_complete_go_runtime_bytes_and_admission rejects_tampered_reordered_truncated_and_extended_assets"},
	"packet-reader":     {"native_packet_decode", "go-packet-cases.bin", "matches_go_admission_and_part_lengths owns_the_decoded_bytes_and_exposes_exact_parts rejects_packet_over_the_total_bound_before_scanning reads_fresh_packet_and_rejects_nonpacket_and_missing_files"},
	"msvc-toolchain":    {"windows_msvc_toolchain", "toolchain.txt", "matches_real_go_toolchain_and_child_environment selects_latest_complete_sdk_and_rejects_missing_sdk validates_components_and_replaces_environment_without_mutation"},
	"msvc-build":        {"native_msvc_build", "program.bin", "compiles_links_and_executes_both_profiles_without_go_companion separates_compile_link_and_option_failures rejects_invalid_options_and_artifact_headers"},
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func read(p string) []byte     { b, e := os.ReadFile(p); check(e); return b }
func write(p string, b []byte) { check(os.WriteFile(p, b, 0644)) }
func save(p string, o any) {
	b, e := json.MarshalIndent(o, "", "  ")
	check(e)
	write(p, append(b, '\n'))
}
func abs(p string) string {
	require(p != "", "missing path")
	a, e := filepath.Abs(p)
	check(e)
	return a
}
func glob(p string) []string { list, e := filepath.Glob(p); check(e); return list }
func count(b []byte, magic string) int {
	require(bytes.HasPrefix(b, []byte(magic)) && len(b) >= len(magic)+4, "bad oracle header")
	return int(binary.LittleEndian.Uint32(b[len(magic):]))
}

type run struct {
	kind, out, compiler, candidate, builder, packet, images string
	calls                                                   []obj
}

func (r *run) path(name string) string { return filepath.Join(r.out, name) }
func (r *run) id(p string) obj {
	b := read(p)
	path := abs(p)
	if !strings.HasPrefix(r.kind, "msvc-") && r.kind != "packet-reader" {
		rel, e := filepath.Rel(abs("."), path)
		check(e)
		require(filepath.IsLocal(rel), "outside checkout: "+path)
		path = filepath.ToSlash(rel)
	}
	o := obj{"path": path, "sha256": fmt.Sprintf("%x", sha256.Sum256(b))}
	if r.kind != "msvc-toolchain" {
		o["bytes"] = len(b)
	}
	return o
}
func (r *run) ids(paths []string) []obj {
	var values []obj
	for _, p := range paths {
		values = append(values, r.id(p))
	}
	return values
}
func (r *run) invoke(label, dir string, timeout int, env []string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out, diag bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &diag
	e := cmd.Run()
	write(r.path(label+".stdout"), out.Bytes())
	write(r.path(label+".stderr"), diag.Bytes())
	r.calls = append(r.calls, obj{"argv": args, "exit": cmd.ProcessState.ExitCode(), "stdoutBytes": out.Len(), "stderr": diag.String()})
	save(r.path("invocations.json"), r.calls)
	if e != nil {
		panic(fmt.Sprintf("%s: %v %s %s", label, e, out.String(), diag.String()))
	}
	return out.Bytes()
}
func (r *run) oracle(label, pkg, test string, timeout int, env ...string) {
	b := r.invoke(label, ".", timeout, env, "go", "test", "./internal/"+pkg, "-run", "^"+test+"$", "-count=1", "-v")
	require(bytes.Contains(b, []byte("--- PASS: "+test+" (")), "oracle did not run "+test)
}
func (r *run) assets(p string) []string {
	var report struct{ Sources []string }
	check(json.Unmarshal(r.invoke("assets", ".", 90, nil, "go", "run", "./tools/runtimepack", "--kind", "windows", "--output", p), &report))
	require(len(report.Sources) > 0, "no assets")
	return report.Sources
}
func (r *run) verify() {
	s, ok := cases[r.kind]
	require(ok, "unknown --kind")
	r.out = abs(r.out)
	r.compiler = abs(r.compiler)
	r.candidate = abs(r.candidate)
	r.builder = abs(r.builder)
	check(os.MkdirAll(r.out, 0755))
	path := r.path(s.fixture)
	tests := strings.Fields(s.tests)
	profiles := []string{"Go-native", "development", "release"}
	o := obj{"schema": "fairyc.candidate-" + r.kind + "/v1", "passed": true, "pushed": false, "profiles": profiles, "authoredTests": len(tests)}
	files := append(slices.Clone(inputs[r.kind]), "tools/nativeoracle/main.go", "tools/nativeoracle/fixtures.go", "tools/nativeoracle/msvc.go")
	fixtures := []string{path}
	only := strings.HasPrefix(r.kind, "msvc-")
	if only {
		o["profiles"] = profiles[1:]
	} else {
		for _, k := range strings.Fields("publicApiChanged sdkAbiChanged ciChanged databaseChanged cliIntegrated fullCliFixedPointRefreshed linuxExecuted") {
			o[k] = false
		}
	}
	if r.kind == "runtime-packaging" {
		names := r.assets(path + ".assets")
		files = append(names, files...)
		o["rawAssets"] = len(names)
	}
	if r.kind == "pe" {
		r.images = abs(r.images)
		images := glob(filepath.Join(r.images, "*.exe"))
		require(len(images) == 4, "expected four MSVC images")
		files = append(files, r.candidate)
		files = append(files, images...)
	}
	if r.kind == "packet-reader" || strings.HasPrefix(r.kind, "runtime-") {
		r.packet = abs(r.packet)
		st, e := os.Stat(r.packet)
		check(e)
		require(st.Size() > 0 && st.Size() <= 96<<20, "expected compiler packet <=96 MiB")
		files = append(files, r.packet)
	}
	before := r.ids(files)
	var after func()
	switch r.kind {
	case "coff":
		dir := r.path("objects")
		env := []string{"FAIRYC_COFF_OBJECTS=" + dir, "FAIRYC_COFF_ORACLE=" + path}
		r.oracle("objects", "cdriver", "TestCandidateCOFFBuildObjects", 120, env...)
		r.oracle("strict", "pecoff", "TestCandidateCOFFOracle", 120, env...)
		r.oracle("project", "cdriver", "TestCandidateCOFFProjectOracle", 120, env...)
		objects := func() []obj { return r.ids(glob(filepath.Join(dir, "*.obj"))) }
		ids := objects()
		require(len(ids) == 12, "expected 12 objects")
		after = func() { require(reflect.DeepEqual(ids, objects()), "objects changed") }
		o["realObjects"] = ids
		o["goOracleCases"] = count(read(path), "FYCCOFFVERIFY1\n")
		o["compared"] = "strict full COFF reports and actual Go project driver admission"
		o["diagnosticTextParity"] = false
		o["authoredBuilderIntegrated"] = true
		o["inputs"] = before
	case "pe":
		r.oracle("oracle", "pecoff", "TestCandidatePEOracle", 90, "FAIRYC_PE_ORACLE="+path, "FAIRYC_PE_IMAGES="+r.images, "FAIRYC_PE_COMPILER="+r.candidate)
		o["schema"] = "fairyc.candidate-pe-unwind/v1"
		o["goOracleCases"] = count(read(path), "FYCPEVERIFY1\n")
		o["realImages"] = 5
		o["compared"] = "PE identity/sections/directories, unwind counts and function intervals, acceptance"
		o["diagnosticTextParity"] = false
		o["fullCoffParity"] = false
		o["authoredBuilderIntegrated"] = true
		o["inputs"] = before
	case "runtime-selection":
		r.oracle("go-oracle", "candidatebuild", "TestCandidateRuntimeSelectionOracle", 90, "FAIRYC_RUNTIME_ORACLE="+path, "FAIRYC_RUNTIME_PACKET="+r.packet)
		n := count(read(path), "FYCRUNTIME1\n")
		require(n > 1000 && n < 8192, "selection case count")
		o["goOracleCases"] = n
		o["sources"] = before[:len(before)-1]
		o["compilerPacket"] = before[len(before)-1]
		o["runtimeCBytesPackaged"] = false
	case "runtime-packaging":
		r.oracle("oracle", "candidatebuild", "TestCandidateRuntimePackagingOracle", 90, "FAIRYC_RUNTIME_PACKAGING_ORACLE="+path, "FAIRYC_RUNTIME_PACKET="+r.packet)
		n := count(read(path), "FYCRTPACKTEST1\n")
		require(n > 200 && n < 1024, "runtime case count")
		fixtures = append(fixtures, path+".assets")
		o["goOracleCases"] = n
		o["assetPack"] = r.id(path + ".assets")
		o["sources"] = before
		o["comparison"] = "complete runtime C bytes and exact admission diagnostics"
		o["runtimeGoInvokedByAuthoredPackager"] = false
		o["assetDelivery"] = "explicit pinned distribution pack"
	case "packet-reader":
		r.oracle("go-oracle", "candidatebuild", "TestPacketDecodeOracle", 60, "FAIRYC_PACKET_DECODE_FIXTURE="+path, "FAIRYC_PACKET_DECODE_FULL_PACKET="+r.packet)
		var rows []struct {
			Name     string
			Accepted bool
		}
		check(json.Unmarshal(read(path+".json"), &rows))
		accepted := 0
		full := false
		for _, v := range rows {
			if v.Accepted {
				accepted++
			}
			full = full || v.Name == "full-compiler-packet"
		}
		require(len(rows) > 300 && full && bytes.Equal(read(path+".packet"), read(r.packet)), "packet oracle mismatch")
		fixtures = append(fixtures, path+".packet", path+".invalid", path+".json")
		o["sources"] = before
		o["goOracleCases"] = len(rows)
		o["accepted"] = accepted
		o["rejected"] = len(rows) - accepted
		o["realPacket"] = r.id(r.packet)
		o["fullCLIIntegrated"] = false
		o["goBuildBridgeRemoved"] = false
	case "msvc-toolchain":
		r.toolchain(path)
		o["goOracle"] = r.id(path)
		o["frontendGoInvokedByResolver"] = false
		o["parentEnvironmentModified"] = false
		o["cliIntegrated"] = false
	case "msvc-build":
		fixtures, after = r.build(path, o)
	}
	ids := r.ids(fixtures)
	if r.kind == "msvc-build" {
		o["inputs"] = ids
	} else if len(ids) > 1 {
		o["fixtures"] = ids
	} else if !only {
		o["fixture"] = ids[0]
	}
	args := []string{"go", "run", "./tools/privatecheck", "--compiler", r.compiler, "--candidate", r.candidate, "--builder", r.builder, "--module", s.module, "--fixture", path, "--output", r.path("execution")}
	timeout := 600
	if only {
		args = append(args, "--candidate-only")
		timeout = 300
	} else {
		args = append(args, "--isolated-native")
	}
	for _, n := range tests {
		args = append(args, "--test", n)
	}
	r.invoke("execution", ".", timeout, nil, args...)
	require(reflect.DeepEqual(before, r.ids(files)) && reflect.DeepEqual(ids, r.ids(fixtures)), "inputs changed")
	if after != nil {
		after()
	}
	receipt := r.path("execution/receipt.json")
	var result struct {
		Passed      bool
		NativeTests int
		Module      string
	}
	check(json.Unmarshal(read(receipt), &result))
	require(result.Passed && result.Module == s.module && (only || result.NativeTests == len(tests)), "incomplete receipt")
	o["execution"] = r.id(receipt)
	save(r.path("receipt.json"), o)
	fmt.Println(r.kind, "passed")
}
func main() {
	var r run
	for name, p := range map[string]*string{"kind": &r.kind, "compiler": &r.compiler, "candidate": &r.candidate, "builder": &r.builder, "packet": &r.packet, "images": &r.images, "output": &r.out} {
		flag.StringVar(p, name, "", name)
	}
	flag.Parse()
	require(flag.NArg() == 0, "unexpected argument")
	r.verify()
}
