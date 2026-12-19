package main

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func workloads(scanner bool) (object, bool) {
	report := object{}
	failed := false
	for _, name := range []string{"zlib_resource", "sqlite_resource", "file_search", "native_backend"} {
		dir := filepath.Join(root, name)
		source := filepath.Join("examples", name)
		entries, e := os.ReadDir(source)
		check(e)
		check(os.Mkdir(dir, 0700))
		_, e = os.Stat(filepath.Join(source, "language22"))
		modern := e == nil
		for _, entry := range entries {
			key := entry.Name()
			if key == "build" || key == "language22" {
				continue
			}
			path := filepath.Join(source, key)
			if modern && (key == "src" || key == "fairy.toml" || key == "fairy.lock") {
				path = filepath.Join(source, "language22", key)
			}
			dest := filepath.Join(dir, key)
			if entry.IsDir() {
				check(os.CopyFS(dest, os.DirFS(path)))
			} else {
				write(dest, read(path))
			}
		}
		exe := filepath.Join(dir, "build", strings.ReplaceAll(name, "_", "-"))
		var args []string
		var expected string
		known := false
		if name == "file_search" {
			args = []string{"sample.txt"}
			expected = "lines=4 matches=2\n"
			known = true
			if scanner {
				name = "file_scanner_c_io"
				write(filepath.Join(dir, "fairy.linux.json"), `{"schema":"fairyc.linux-build/v1","sources":["reader.c"]}`)
				write(filepath.Join(dir, "reader.c"), read(src+"/runner/fixtures/reader.c"))
				write(filepath.Join(dir, "src/main.fy"), read(src+"/runner/fixtures/scanner.fy"))
			}
		}
		if name == "native_backend" {
			name = "numeric"
			write(filepath.Join(dir, "src/main.fy"), read(src+"/runner/fixtures/numeric.fy"))
		}
		pair := object{}
		report[name] = pair
		for _, backend := range backends {
			_, err, code, _ := call(dir, 180, compiler, "build", "--backend", backend, "--release")
			if code != 0 {
				pair[backend] = object{"buildExit": code, "error": err[:min(len(err), 1024)]}
				failed = true
				continue
			}
			if name == "file_search" {
				folder := filepath.Join(dir, "boundary")
				check(os.MkdirAll(folder, 0700))
				path := filepath.Join(folder, "split.txt")
				write(path, strings.Repeat("x", 4094)+"error error\n\nerrerror")
				for _, a := range [][]string{{path}, {"--dir", folder}} {
					out, diag, status, _ := call(dir, 30, exe, a...)
					require(status == 0 && out == "lines=3 matches=2\n", diag+out)
				}
				_, diag, status, _ := call(dir, 30, exe, "absent")
				require(status == 1 && strings.Contains(diag, "cannot open"), "missing file")
			}
			var times []float64
			for i := range samples + 1 {
				out, diag, status, ns := call(dir, 30, exe, args...)
				require(status == 0, diag)
				if !known {
					known = true
					expected = out
				}
				require(out == expected, name+" "+backend+" output mismatch: "+out)
				if i > 0 {
					times = append(times, float64(ns))
				}
			}
			pair[backend] = object{"processMedianNs": median(times), "executableBytes": size(exe)}
		}
	}
	return report, failed
}
func benchmark() bool {
	require(len(os.Args) > 1, "expected run, search, cross-search or workloads")
	mode := os.Args[1]
	defaults := map[string]int{"run": 9, "search": 21, "workloads": 5, "cross-search": 3}
	require(defaults[mode] != 0, "unknown benchmark")
	flag.StringVar(&compiler, "compiler", "fairyc", "compiler executable")
	samples = defaults[mode]
	if mode != "cross-search" {
		flag.IntVar(&samples, "samples", defaults[mode], "sample count")
	}
	var metrics, scanner, full, safe, compare, diagnose bool
	var n int
	var position, baseline string
	switch mode {
	case "cross-search":
		flag.IntVar(&n, "size", 4100, "bytes")
	case "run":
		flag.BoolVar(&metrics, "metrics", false, "RSS, image bytes and warm builds")
	case "search":
		flag.BoolVar(&safe, "safe", false, "SDK search")
		flag.BoolVar(&compare, "compare", false, "SDK, raw and scalar search")
		flag.BoolVar(&diagnose, "diagnose", false, "include forced baseline and direct kernel")
		flag.StringVar(&position, "position", "last", "first, middle, last or absent")
		flag.IntVar(&n, "size", 0, "bytes")
		flag.StringVar(&baseline, "baseline", "", "previous report")
	case "workloads":
		flag.BoolVar(&scanner, "scanner-only", false, "use C file I/O")
		flag.BoolVar(&full, "full-file-cli", false, "exercise full file CLI")
	}
	check(flag.CommandLine.Parse(os.Args[2:]))
	require(flag.NArg() == 0 && !(full && scanner), "invalid arguments")
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "size" {
			require(n > 0, "invalid size")
		}
	})
	if mode == "workloads" {
		require(samples >= 1 && samples <= 100, "expected 1..100 samples")
	} else {
		require(samples >= 3 && samples <= 1000, "expected 3..1000 samples")
	}
	var e error
	compiler, e = exec.LookPath(compiler)
	check(e)
	compiler, e = filepath.Abs(compiler)
	check(e)
	root, e = os.MkdirTemp("", "fairyc-bench-")
	check(e)
	defer os.RemoveAll(root)
	var report object
	var failed bool
	if mode == "workloads" {
		report, failed = workloads(scanner)
	} else {
		for _, key := range []string{"fairy.toml", "fairy.linux.json", "measure.c", "reference.c"} {
			write(filepath.Join(root, key), read(filepath.Join(src, key)))
		}
		check(os.CopyFS(filepath.Join(root, "src"), os.DirFS(src+"/src")))
		if mode == "run" {
			report = kernels(metrics)
		} else if mode == "cross-search" {
			report = crossSearch(n)
		} else {
			report = search(n, position, safe, compare, diagnose, baseline)
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	check(enc.Encode(report))
	return failed
}
func main() {
	if benchmark() {
		os.Exit(1)
	}
}
