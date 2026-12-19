// Command runner compares the C and native backends on Linux.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/unix"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

type object = map[string]any

const src = "tools/benchmarks/native"

var compiler, root string
var samples int

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, v any) {
	if !ok {
		panic(v)
	}
}
func read(p string) string { b, e := os.ReadFile(p); check(e); return string(b) }
func write(p, s string)    { check(os.WriteFile(p, []byte(s), 0600)) }
func call(dir string, seconds int, exe string, args ...string) (string, string, int, int64) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	var diag bytes.Buffer
	cmd.Stderr = &diag
	start := time.Now()
	b, e := cmd.Output()
	ns := time.Since(start).Nanoseconds()
	check(ctx.Err())
	if cmd.ProcessState == nil {
		check(e)
	}
	return string(b), diag.String(), cmd.ProcessState.ExitCode(), ns
}
func run(seconds int, exe string, args ...string) string {
	out, err, code, _ := call(root, seconds, exe, args...)
	require(code == 0, exe+" "+err+out)
	return out
}
func size(p string) int64 { f, e := os.Stat(p); check(e); return f.Size() }
func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return (s[(len(s)-1)/2] + s[len(s)/2]) / 2
}

var cases = []string{"integer", "scale_f32", "copy", "newline", "vector_sum", "invert_gray", "branches"}
var backends = []string{"c", "native"}

func sample(path string, n int, mode string) map[string]float64 {
	var out string
	if mode == "" {
		out = run(30, path)
	} else {
		out = run(30, path, mode)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	result := map[string]float64{}
	require(mode == "" && len(lines) == 7 || mode != "" && len(lines) == 4, out)
	for i, line := range lines {
		if mode != "" && i != 3 {
			continue
		}
		var index, count int
		var ns int64
		_, e := fmt.Sscan(line, &index, &count, &ns)
		check(e)
		require(len(strings.Fields(line)) == 3 && index == i && count == n && ns > 0, line)
		result[cases[i]] = float64(ns)
	}
	return result
}
func build(name, backend string, extra ...string) string {
	run(180, compiler, append([]string{"build", "--backend", backend, "--release"}, extra...)...)
	path := filepath.Join(root, name)
	check(os.Rename(filepath.Join(root, "build/native-bench"), path))
	return path
}
func affinity() []int {
	var mask unix.CPUSet
	check(unix.SchedGetaffinity(0, &mask))
	var cpus []int
	for i := 0; len(cpus) < mask.Count(); i++ {
		if mask.IsSet(i) {
			cpus = append(cpus, i)
		}
	}
	return cpus
}
func machine() string { return strings.TrimSpace(run(10, "uname", "-m")) }
func kernels(metrics bool) object {
	const n = 262144
	data := map[string]map[string][]float64{}
	extra := object{}
	for _, b := range backends {
		path := build(b, b)
		sample(path, n, "")
		data[b] = map[string][]float64{}
		if metrics {
			check(os.Setenv("FAIRYC_BENCH_MEMORY", "1"))
			_, diag, code, _ := call(root, 30, path)
			check(os.Unsetenv("FAIRYC_BENCH_MEMORY"))
			require(code == 0, diag)
			rss, e := strconv.Atoi(strings.TrimSpace(diag))
			check(e)
			extra[b] = object{"peakRssKiB": rss, "imageBytes": size(path)}
		}
	}
	if metrics {
		var rows []object
		var ns []float64
		for i := range samples + 1 {
			_, diag, code, elapsed := call(root, 180, compiler, "build", "--backend", "native", "--release", "--cache", "--timings")
			require(code == 0, diag)
			var r object
			check(json.Unmarshal([]byte(diag), &r))
			if i > 0 {
				row := object{"wallNs": elapsed}
				for _, k := range []string{"finalCache", "compiled", "cCompiled", "links"} {
					v, ok := r[k]
					require(ok, diag)
					row[k] = v
				}
				rows = append(rows, row)
				ns = append(ns, float64(elapsed))
			}
		}
		extra["warmBuilds"] = rows
		extra["medianBuildNs"] = median(ns)
	}
	for i := range samples {
		for j := range 2 {
			b := backends[(i+j)%2]
			for name, v := range sample(filepath.Join(root, b), n, "") {
				data[b][name] = append(data[b][name], v)
			}
		}
	}
	med, rate := object{}, object{}
	for b, measurements := range data {
		m, r := object{}, object{}
		for k, v := range measurements {
			m[k] = median(v)
			r[k] = int64(n * 1e9 / median(v))
		}
		med[b] = m
		rate[b] = r
	}
	report := object{"schema": "fairyc.native-benchmark/v1", "machine": machine(), "system": "Linux", "compiler": strings.TrimSpace(run(15, compiler, "--version")), "affinity": affinity(), "samples": samples, "elements": n, "warmups": 1, "samplesNs": data, "medianNs": med, "throughputElementsPerSecond": rate}
	if metrics {
		report["metrics"] = extra
	}
	return report
}
func search(n int, position string, safe, compare, diagnose bool, baseline string) object {
	compare = compare || diagnose
	require(!safe || !compare, "choose safe or compare")
	if n == 0 {
		n = 1048576
		if safe || compare {
			n = 4096
		}
	}
	require(n >= 16 && n <= 1048576 && n%4 == 0, "invalid size")
	require(slices.Contains([]string{"first", "middle", "last", "absent"}, position), "invalid position")
	check(os.Setenv("FAIRYC_SEARCH_POSITION", position))
	clock := filepath.Join(root, "measure.c")
	write(clock, strings.Replace(read(clock), "N = 262144", fmt.Sprintf("N = %d", n), 1))
	main := filepath.Join(root, "src/main.fy")
	body := read(main)
	programs := map[string]string{"raw": body}
	order := []string{"raw"}
	if safe || compare {
		old := "        begin_case(3)\n        end_search(search(text, n))"
		require(strings.Count(body, old) == 1, "missing search")
		raw := body
		imports := "use std.search as scan\n"
		prepare := fmt.Sprintf(`        assert(n == %[1]d)
        var buf: [%[1]d]u8 = [0 repeat %[1]d]
        for j in 0..n { buf[j] = text[j] }
`, n)
		arg := "view buf"
		if n > 4096 {
			imports += "use std.memory as memory\n"
			body = strings.Replace(body, "main() -> i32 {", "measure() -> i32 fails u32 {", 1) + `
main() -> i32 {
    status := measure() catch err { return 1 }
    return status
}
`
			prepare = `        var buf := try memory.aligned(n, 64)
        for j in 0..n { memory.write(edit buf, j, text[j]) }
        data := memory.bytes(view buf)
`
			arg = "data"
		}
		body = strings.Replace(body, "        begin_case(0)", prepare+"        begin_case(0)", 1)
		programs["safe"] = imports + "\n" + strings.Replace(body, old, "        begin_case(3)\n        end_search(scan.find("+arg+", 10))", 1)
		order = []string{"safe"}
		if compare {
			start := strings.Index(raw, "        blocks := n - n % 128")
			end := start + strings.Index(raw[start:], "        end := n - n % 32")
			programs["raw32"] = raw[:start] + raw[end:]
			programs["scalar"] = raw[:start] + raw[end+strings.Index(raw[end:], "        for i < n {"):]
			order = append(order, "raw32", "scalar")
		}
		if diagnose {
			sdk := read("internal/sdkstdlib/namefirst/optional/std/search.fy")
			kernel := strings.Split(strings.Split(sdk, "@cpu(auto)")[1], "@layout(C)")[0]
			programs["direct"] = strings.ReplaceAll(programs["safe"], "scan.find(", "find_impl(") + kernel
			programs["baseline"] = programs["safe"]
			order = append(order, "direct", "baseline")
		}
	}
	ref := filepath.Join(root, "ref")
	run(60, "gcc", "-std=c11", "-O3", "reference.c", "-o", ref)
	names := []string{"memchr"}
	modes := map[string]string{"memchr": "libc"}
	paths := map[string]string{"memchr": ref}
	var unavailable []string
	for _, impl := range []struct{ name, mode string }{
		{"avx2_asm_loop", "asm"}, {"avx512bw_intrinsics", "avx512bw"}, {"sve_intrinsics", "sve"}, {"sve2_intrinsics", "sve2"}, {"rvv_asm_loop", "rvv"},
	} {
		_, diag, status, _ := call(root, 30, ref, impl.mode)
		if status == 77 {
			unavailable = append(unavailable, impl.name)
			continue
		}
		require(status == 0, diag)
		names = append(names, impl.name)
		modes[impl.name] = impl.mode
		paths[impl.name] = ref
	}
	for _, v := range order {
		write(main, programs[v])
		for _, b := range []string{"native", "c"} {
			if (v == "direct" || v == "baseline") && b == "c" {
				continue
			}
			var opts []string
			if v == "baseline" {
				opts = []string{"--dispatch-min", "1073741824"}
			}
			name := b
			if compare {
				name += "_" + v
			}
			paths[name] = build(name, b, opts...)
			names = append(names, name)
		}
	}
	data := map[string][]float64{}
	for i := range samples + 1 {
		for j := range names {
			name := names[(i+j)%len(names)]
			v := sample(paths[name], n, modes[name])["newline"]
			if i != 0 {
				data[name] = append(data[name], v)
			}
		}
	}
	med, mad := map[string]float64{}, map[string]float64{}
	for k, v := range data {
		med[k] = median(v)
		var dev []float64
		for _, x := range v {
			dev = append(dev, math.Abs(x-med[k]))
		}
		mad[k] = median(dev)
	}
	var model []string
	for _, line := range strings.Split(read("/proc/cpuinfo"), "\n") {
		if strings.HasPrefix(line, "model name") || strings.HasPrefix(line, "microcode") || strings.HasPrefix(line, "flags") {
			model = append(model, line)
		}
	}
	slices.Sort(model)
	id := object{"machine": machine(), "model": slices.Compact(model), "compilerDigest": fmt.Sprintf("%x", sha256.Sum256([]byte(read(compiler)))), "release": true, "diagnose": diagnose, "tail32": n % 32}
	imageBytes := map[string]int64{}
	for name, path := range paths {
		imageBytes[name] = size(path)
	}
	report := object{"imageBytes": imageBytes, "unavailable": unavailable, "schema": "fairyc.search-benchmark/v1", "bytes": n, "safe": safe, "compare": compare, "position": position, "affinity": affinity(), "compiler": run(15, compiler, "--version"), "identity": id, "medianNs": med, "madNs": mad, "samplesNs": data}
	if baseline != "" {
		var old, current object
		check(json.Unmarshal([]byte(read(baseline)), &old))
		raw, e := json.Marshal(report)
		check(e)
		check(json.Unmarshal(raw, &current))
		for _, key := range strings.Fields("schema identity compiler bytes safe compare position affinity") {
			require(reflect.DeepEqual(old[key], current[key]), "incompatible baseline: "+key)
		}
		prior := old["medianNs"].(map[string]any)
		require(len(prior) == len(med), "different benchmark cases")
		ratios := object{}
		for k, v := range med {
			ratios[k] = v / prior[k].(float64)
		}
		report["relativeTime"] = ratios
	}
	return report
}
