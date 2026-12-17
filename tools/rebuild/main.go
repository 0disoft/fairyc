// Command rebuild compares native cold, warm, body and public API edits.
package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"hash/crc32"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type object = map[string]any
type workload struct {
	exe    string
	args   []string
	status int
	output string
}

var stages = []string{"cold", "unchanged", "body_edit", "public_api_edit"}
var growth, cache, dev bool
var snapshot string

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, v any) {
	if !ok {
		panic(fmt.Sprint(v))
	}
}
func read(p string) []byte       { b, e := os.ReadFile(p); check(e); return b }
func write(p, body string)       { check(os.WriteFile(p, []byte(body), 0644)) }
func median(v []float64) float64 { slices.Sort(v); return (v[len(v)/2] + v[(len(v)-1)/2]) / 2 }
func prepare(dir, name, stage string) workload {
	file := func(p string) string { return filepath.Join(dir, p) }
	edit := func(p, a, b string) {
		s := strings.ReplaceAll(string(read(file(p))), "\r\n", "\n")
		require(strings.Contains(s, a), "missing anchor "+a)
		write(file(p), strings.ReplaceAll(s, a, b))
	}
	copyFrom := func(root string, dirs, files []string) {
		for _, d := range dirs {
			check(os.CopyFS(file(d), os.DirFS(filepath.Join(root, d))))
		}
		for _, p := range files {
			write(file(p), string(read(filepath.Join(root, p))))
		}
	}
	if stage == "cold" {
		check(os.MkdirAll(dir, 0755))
	}
	switch name {
	case "file_search":
		count := 2
		switch stage {
		case "cold":
			copyFrom("examples/file_search", []string{"src"}, []string{"fairy.toml", "fairy.lock", "sample.txt"})
		case "body_edit":
			edit("src/search.fy", "5] needle = [101, 114, 114, 111, 114]", "5] needle = [114, 101, 116, 114, 121]")
			count = 1
		case "public_api_edit":
			edit("src/search.fy", "fn Scan start()", "fn Scan start(usize prior_matches)")
			edit("src/search.fy", ".matches=0", ".matches=prior_matches")
			edit("src/main.fy", "search::start()", "search::start(1)")
		}
		return workload{"file-search", []string{"sample.txt"}, 0, fmt.Sprintf("lines=4 matches=%d\n", count)}
	case "brownie":
		version := "0.44.0"
		switch stage {
		case "cold":
			copyFrom(snapshot, []string{"src", "native"}, []string{"fairy.toml", "fairy.lock", "fairy.linux.json", "fairy.windows.json"})
		case "body_edit":
			edit("src/cli_release.fy", `return b"0.44.0";`, `return b"0.44.1";`)
			version = "0.44.1"
		case "public_api_edit":
			edit("src/cli_release.fy", `version(){return b"0.44.1";}`, `version(bool preview){discard preview; return b"0.44.2";}`)
			edit("src/ir_inspect.fy", "release::version()", "release::version(true)")
			version = "0.44.2"
		}
		return workload{"browniec", []string{"inspect", "--release", "--json"}, 0, version}
	}
	const block = "pub fn i32 block(i32 input) { var i32 x = input;"
	extra := 0
	if growth {
		extra = 24
	}
	if stage == "cold" {
		check(os.Mkdir(file("src"), 0755))
		write(file("fairy.toml"), `schema = "fairyc.manifest/v1"
[package]
uid = "bench.native.rebuild"
name = "native-rebuild"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
		var main strings.Builder
		main.WriteString("module main;\n")
		for m := range 12 {
			fmt.Fprintf(&main, "import p%d as p%d;\n", m, m)
			var b strings.Builder
			fmt.Fprintf(&b, "module p%d;\n", m)
			for i := range 18 {
				fmt.Fprintf(&b, "fn i32 item%d(i32 input) { var i32 x = input;\n", i)
				for j := range 12 {
					k := i + j + m
					fmt.Fprintf(&b, "x = (x * %d + %d) & 65535;\n", 3+2*(k%11), k)
				}
				b.WriteString("return x; }\n")
			}
			b.WriteString(block + "\n")
			for i := range 18 {
				fmt.Fprintf(&b, "x = item%d(x);\n", i)
			}
			b.WriteString("return x; }\n")
			write(file(fmt.Sprintf("src/p%d.fy", m)), b.String())
		}
		main.WriteString("fn i32 main() { var i32 x = 23;\n")
		for m := range 12 {
			fmt.Fprintf(&main, "x = p%d::block(x);\n", m)
		}
		write(file("src/main.fy"), main.String()+"return x & 127; }\n")
	} else if stage == "body_edit" {
		edit("src/p0.fy", "x = (x * 3 + 0) & 65535;", strings.TrimSpace(strings.Repeat("x = (x * 3 + 17) & 65535;\n", extra+1)))
	} else if stage == "public_api_edit" {
		edit("src/p0.fy", block, "pub fn i32 block(i32 input, i32 salt) { var i32 x = input + salt;")
		edit("src/main.fy", "p0::block(x)", "p0::block(x, 7)")
	}
	x := 23
	if stage == "public_api_edit" {
		x = 30
	}
	for m := range 12 {
		for i := range 18 {
			for j := range 12 {
				k := m + i + j
				offset := k
				if k == 0 && (stage == "body_edit" || stage == "public_api_edit") {
					for range extra {
						x = (x*3 + 17) & 65535
					}
					offset = 17
				}
				x = (x*(3+2*(k%11)) + offset) & 65535
			}
		}
	}
	return workload{"native-rebuild", nil, x & 127, ""}
}
func tree(root string) int64 {
	var total int64
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Type().IsRegular() {
			info, e := d.Info()
			if e != nil {
				return e
			}
			total += info.Size()
		}
		return nil
	})
	if !os.IsNotExist(err) {
		check(err)
	}
	return total
}
func footprint(path, cacheRoot string) object {
	data := read(path)
	var compressed, archive bytes.Buffer
	f, e := flate.NewWriter(&compressed, 6)
	check(e)
	_, e = f.Write(data)
	check(e)
	check(f.Close())
	z := zip.NewWriter(&archive)
	entry, e := z.CreateRaw(&zip.FileHeader{Name: filepath.Base(path), Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(data), CompressedSize64: uint64(compressed.Len()), UncompressedSize64: uint64(len(data))})
	check(e)
	_, e = entry.Write(compressed.Bytes())
	check(e)
	check(z.Close())
	return object{"image_bytes": len(data), "image_only_zip_bytes": archive.Len(), "native_cache_bytes": tree(cacheRoot), "mir_cache_bytes": tree(filepath.Join(filepath.Dir(path), "fairyc-check-cache-v1"))}
}
func measure(root, binary, label, name string, sample int) []object {
	dir := filepath.Join(root, "workspace")
	cacheRoot := filepath.Join(root, "cache")
	timed := label == "candidate" || dev || growth
	run := func(status int, exe string, args ...string) (string, string, float64) {
		ctx, cancel := context.WithTimeout(context.Background(), 900*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "LOCALAPPDATA="+cacheRoot, "XDG_CACHE_HOME="+cacheRoot)
		var diag bytes.Buffer
		cmd.Stderr = &diag
		start := time.Now()
		b, e := cmd.Output()
		seconds := time.Since(start).Seconds()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != status {
			panic(fmt.Sprintf("%v: %v %s %s", args, e, b, diag.String()))
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n"), diag.String(), seconds
	}
	var profile []string
	if !dev {
		profile = []string{"--release"}
	}
	var rows []object
	round := func(v float64) float64 { return math.Round(v*1e6) / 1e6 }
	for _, stage := range stages {
		w := prepare(dir, name, stage)
		var lock float64
		if stage != "unchanged" {
			_, err, elapsed := run(0, binary, append([]string{"lock", "--native"}, profile...)...)
			require(err == "", err)
			lock = elapsed
		}
		args := append(append([]string{"build"}, profile...), "--locked")
		if cache {
			args = append(args, "--cache")
		}
		if name == "brownie" {
			args = append(args, "--compile-timeout-seconds", "600", "--link-timeout-seconds", "120")
		}
		if timed {
			args = append(args, "--timings")
		}
		msg, diag, elapsed := run(0, binary, args...)
		require(strings.HasPrefix(msg, "built: "), msg)
		var timing object
		if timed {
			check(json.Unmarshal([]byte(diag), &timing))
			require(timing["schema"] == "fairyc.native-build-timings/v1", timing)
			if build, ok := timing["build"].(object); ok && build["artifact"] == "hit" {
				steps := timing["steps"].(object)
				for _, key := range []string{"compile", "link", "compile/link"} {
					if step, ok := steps[key].(object); ok {
						require(step["calls"] == nil || step["calls"] == float64(0), step)
					}
				}
			}
		} else {
			require(diag == "", diag)
		}
		image := filepath.Join(dir, "build", w.exe)
		if runtime.GOOS == "windows" {
			image += ".exe"
		}
		out, err, _ := run(w.status, image, w.args...)
		require(err == "", err)
		if name == "brownie" {
			var r object
			check(json.Unmarshal([]byte(out), &r))
			require(r["schema"] == "browniec.release/v1" && r["version"] == w.output, r)
			fmt.Fprintf(os.Stderr, "%s %s %.3fs\n", label, stage, elapsed)
		} else {
			require(out == w.output, out+" expected "+w.output)
		}
		row := footprint(image, cacheRoot)
		if name == "file_search" {
			write(filepath.Join(dir, "scan.bin"), strings.Repeat(fmt.Sprintf("%-63s\n", "error: sample"), 16384))
			count := 16384
			if stage == "body_edit" {
				count = 0
			} else if stage == "public_api_edit" {
				count = 1
			}
			var times []float64
			for range 3 {
				r, err, t := run(0, image, "scan.bin")
				require(err == "" && r == fmt.Sprintf("lines=16384 matches=%d\n", count), r+err)
				times = append(times, t)
			}
			row["scan_mib_per_second"] = math.Round(1000/median(times)) / 1000
		}
		row["seconds"] = round(elapsed)
		row["lock_seconds"] = round(lock)
		row["total_seconds"] = round(lock + elapsed)
		row["sample"] = sample
		row["stage"] = stage
		row["timings"] = timing
		row["stdout_sha256"] = fmt.Sprintf("%x", sha256.Sum256([]byte(out)))
		rows = append(rows, row)
	}
	require(rows[0]["stdout_sha256"] == rows[1]["stdout_sha256"], "unchanged output mismatch")
	return rows
}
func main() {
	candidate := flag.String("candidate", "", "candidate path")
	baseline := flag.String("baseline", "", "baseline path")
	samples := flag.Int("samples", 3, "repetitions")
	flag.BoolVar(&cache, "cache", false, "persistent MIR cache")
	file := flag.Bool("development-file-search", false, "development file search")
	multi := flag.Bool("development-multi-module", false, "development multi module")
	flag.BoolVar(&growth, "partition-growth", false, "grow edited body")
	flag.StringVar(&snapshot, "brownie-snapshot", "", "clean Brownie snapshot")
	flag.Parse()
	selected := 0
	for _, b := range []bool{*file, *multi, growth, snapshot != ""} {
		if b {
			selected++
		}
	}
	require(selected <= 1 && *candidate != "" && *samples > 0, "invalid arguments")
	dev = *file || *multi
	profile := "release"
	if dev {
		profile = "development"
	}
	names := []string{"file_search", "multi_module"}
	switch {
	case *file:
		names = names[:1]
	case *multi || growth:
		names = names[1:]
	case snapshot != "":
		names = []string{"brownie"}
	}
	root, e := os.MkdirTemp("", "fairyc-rebuild-")
	check(e)
	defer os.RemoveAll(root)
	bins := map[string]string{"candidate": *candidate}
	labels := []string{"candidate"}
	if *baseline != "" {
		bins["baseline"] = *baseline
		labels = []string{"baseline", "candidate"}
	}
	report := object{}
	for _, name := range names {
		runs := map[string][]object{}
		for i := range *samples {
			for j := range labels {
				if i%2 != 0 {
					j = len(labels) - 1 - j
				}
				label := labels[j]
				exe, e := filepath.Abs(bins[label])
				check(e)
				path := filepath.Join(root, fmt.Sprintf("%s-%s-%d", name, label, i))
				runs[label] = append(runs[label], measure(path, exe, label, name, i)...)
			}
		}
		if *baseline != "" {
			for i, r := range runs["candidate"] {
				require(r["stdout_sha256"] == runs["baseline"][i]["stdout_sha256"], "baseline mismatch")
			}
		}
		summary := object{"profile": profile, "cache": cache, "samples": runs}
		for _, key := range []string{"seconds", "lock_seconds", "total_seconds"} {
			byLabel := object{}
			for label, rows := range runs {
				byStage := object{}
				for _, stage := range stages {
					var values []float64
					for _, r := range rows {
						if r["stage"] == stage {
							values = append(values, r[key].(float64))
						}
					}
					byStage[stage] = median(values)
				}
				byLabel[label] = byStage
			}
			summary["median_"+key] = byLabel
		}
		report[name] = summary
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	check(enc.Encode(report))
}
