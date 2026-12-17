// Command winpartitions compares Windows partition builds using a fixed private C binding.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func fixture(root string) int {
	write := func(name, data string) { check(os.WriteFile(filepath.Join(root, name), []byte(data), 0644)) }
	check(os.Mkdir(filepath.Join(root, "src"), 0755))
	write("fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "bench.native.partitions"
name = "native-partitions"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
	write("fairy.windows.json", `{"schema":"fairyc.windows-build/v1","subsystem":"console","sources":["bridge.c"],"privateFunctions":["main::decode"]}`)
	write("bridge.c", fmt.Sprintf("#define FY_PROJECT_PRIVATE_BINDINGS\n#include \"fy_project.h\"\nint32_t bridge(void) { return fy_private_fn_%x(23); }\n", "main::decode"))
	x := 23
	var main strings.Builder
	main.WriteString("module main;\n")
	for m := range 8 {
		fmt.Fprintf(&main, "import p%d as p%d;\n", m, m)
		var b strings.Builder
		fmt.Fprintf(&b, "module p%d;\n", m)
		for i := range 16 {
			fmt.Fprintf(&b, "fn i32 item%d(i32 input) { var i32 x = input;\n", i)
			for j := range 32 {
				k := i + j + m
				factor := 3 + 2*(k%11)
				fmt.Fprintf(&b, "x = (x * %d + %d) & 65535;\n", factor, k)
				x = (x*factor + k) & 65535
			}
			b.WriteString("return x;\n}\n")
		}
		b.WriteString("pub fn i32 block(i32 input) { var i32 x = input;\n\n")
		for i := range 16 {
			fmt.Fprintf(&b, "x = item%d(x);\n", i)
		}
		b.WriteString("return x;\n}\n")
		write(fmt.Sprintf("src/p%d.fy", m), b.String())
	}
	main.WriteString("unsafe extern C fn i32 bridge();\nfn i32 decode(i32 input) { return input; }\nfn i32 main() { var i32 x = unsafe { bridge() };\n")
	for m := range 8 {
		fmt.Fprintf(&main, "x = p%d::block(x);\n", m)
	}
	write("src/main.fy", main.String()+"return x & 63;\n}\n")
	return x & 63
}
func main() {
	candidate := flag.String("candidate", "", "candidate path")
	baseline := flag.String("baseline", "", "baseline path")
	samples := flag.Int("samples", 5, "samples")
	profile := flag.String("profile", "release", "release or development")
	flag.Parse()
	if runtime.GOOS != "windows" || *baseline == "" || *candidate == "" || *samples < 1 || (*profile != "release" && *profile != "development") {
		panic("supply baseline and candidate on Windows with a valid profile and positive sample count")
	}
	root, e := os.MkdirTemp("", "fairy-partitions-")
	check(e)
	defer os.RemoveAll(root)
	expected := fixture(root)
	run := func(exe string, status int, args ...string) (float64, string) {
		path, e := filepath.Abs(exe)
		check(e)
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "LOCALAPPDATA="+filepath.Join(root, "local-cache"))
		var diag bytes.Buffer
		cmd.Stderr = &diag
		start := time.Now()
		b, e := cmd.Output()
		secs := math.Round(time.Since(start).Seconds()*1000) / 1000
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != status || diag.Len() != 0 {
			panic(fmt.Sprintf("%v %s %s", e, b, diag.String()))
		}
		return secs, string(b)
	}
	run(*baseline, 0, "check")
	args := []string{"build", "--locked"}
	if *profile == "release" {
		args = append(args, "--release")
	}
	run(*baseline, 0, append([]string{"lock", "--native"}, args[2:]...)...)
	warm := map[string]float64{}
	data := map[string][]float64{}
	med := map[string]float64{}
	var first string
	for i := -1; i < *samples; i++ {
		for j := range 2 {
			if i%2 == 1 {
				j = 1 - j
			}
			label := []string{"baseline", "candidate"}[j]
			elapsed, out := run([]string{*baseline, *candidate}[j], 0, args...)
			if i < 0 && j == 0 {
				first = out
			}
			if out != first {
				panic("build observations differ")
			}
			run(filepath.Join(root, "build/native-partitions.exe"), expected)
			if i < 0 {
				warm[label] = elapsed
			} else {
				data[label] = append(data[label], elapsed)
			}
			fmt.Printf("sample %d %s %.3fs\n", i+1, label, elapsed)
		}
	}
	for label, values := range data {
		v := slices.Clone(values)
		slices.Sort(v)
		med[label] = (v[len(v)/2] + v[(len(v)-1)/2]) / 2
	}
	check(json.NewEncoder(os.Stdout).Encode(map[string]any{"profile": *profile, "warmup_seconds": warm, "samples_seconds": data, "median_seconds": med, "exit": expected}))
}
