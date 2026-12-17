// Command check runs the Fairy Hash example's native acceptance and benchmark cases.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/0disoft/fairyc/examples/internal/corpus"
)

type obj = map[string]any

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func require(ok bool, what string) {
	if !ok {
		panic(what)
	}
}
func read(p string) []byte    { b, e := os.ReadFile(p); check(e); return b }
func save(p string, b []byte) { check(os.WriteFile(p, b, 0600)) }
func digest(b []byte) string  { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func abs(p string) string     { v, e := filepath.Abs(p); check(e); return v }
func temp() string            { p, e := os.MkdirTemp("", "Fairy Hash 한글-"); check(e); return abs(p) }
func sequence(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}
func execute(exe string, deadline time.Duration, code int, args ...string) ([]byte, float64) {
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	start := time.Now()
	b, e := cmd.Output()
	elapsed := time.Since(start).Seconds()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || stderr.Len() != 0 || ctx.Err() != nil {
		panic(fmt.Sprintf("%v expected exit %d: %v %s %s", args, code, e, b, stderr.String()))
	}
	return b, elapsed
}
func matches(b []byte, want obj) {
	var got obj
	check(json.Unmarshal(b, &got))
	expected, e := json.Marshal(want)
	check(e)
	actual, e := json.Marshal(got)
	check(e)
	if !bytes.Equal(expected, actual) {
		panic(fmt.Sprintf("wanted %s, got %s", expected, actual))
	}
}
func expected(file string, size int, hash string) obj {
	return obj{"algorithm": "SHA-256", "file": file, "bytes": size, "sha256": hash}
}
func verify(exe, mode string) obj {
	root := temp()
	defer os.RemoveAll(root)
	path := func(n string) string { return filepath.Join(root, n) }
	src, target := path("입력 Ω.txt"), path("결과.json")
	save(src, []byte("abc"))
	actual := digest([]byte("abc"))
	zeros := strings.Repeat("0", 64)
	count := 0
	result := obj{"ok": true, "processExited": true, "guiLaunched": false, "inputInjected": false}
	run := func(code int, want any, args ...string) []byte {
		b, _ := execute(exe, 30*time.Second, code, args...)
		switch v := want.(type) {
		case string:
			require(string(b) == v, "checksum bytes")
		case int:
			matches(b, obj{"ok": false, "errorCode": v})
		case obj:
			matches(b, v)
		default:
			panic("invalid expectation")
		}
		count++
		return b
	}
	comparison := func(mode, input, out string) {
		args := []string{mode, src, input}
		if out != "" {
			args = append(args, out)
		}
		value := input
		if mode == "--compare-file" {
			value = actual
			if strings.HasPrefix(string(read(input)), zeros) {
				value = zeros
			}
		}
		value = strings.ToLower(strings.TrimSpace(value))
		code := 0
		if value != actual {
			code = 2
		}
		want := expected(src, 3, actual)
		want["expectedSha256"] = value
		want["matches"] = code == 0
		b := run(code, want, args...)
		if out != "" {
			require(bytes.Equal(b, read(out)), "saved JSON")
		}
	}
	switch mode {
	case "cli":
		result["verification"] = "fairy-file-sha256"
		var rows []obj
		hash := func(in, out string, failure int) {
			args := []string{"--hash", in}
			if out != "" {
				args = append(args, out)
			}
			row := obj{"file": filepath.Base(in), "saved": out != "", "error": nil}
			if failure != 0 {
				run(1, failure, args...)
				row["error"] = failure
			} else {
				data := read(in)
				b := run(0, expected(in, len(data), digest(data)), args...)
				if out != "" {
					require(bytes.Equal(read(out), b), "saved hash")
				}
			}
			rows = append(rows, row)
		}
		for _, n := range []int{0, 3, 55, 56, 64, 129, 1048833} {
			in := path(fmt.Sprintf("입력-Ω-%d.bin", n))
			out := path(fmt.Sprintf("결과-%d.json", n))
			b := sequence(n)
			if n == 3 {
				b = []byte("abc")
			}
			save(in, b)
			hash(in, out, 0)
			save(out, []byte("previous report"))
			hash(in, out, 0)
		}
		in, alias := path("원본.bin"), path("하드링크.bin")
		save(in, []byte("source must survive"))
		hash(in, in, 7)
		check(os.Link(in, alias))
		hash(in, alias, 7)
		require(string(read(in)) == "source must survive" && bytes.Equal(read(alias), read(in)), "source protection")
		hash(path("missing.bin"), "", 2)
		hash(in, path("absent-parent/result.json"), 6)
		out := path("충돌.json")
		collision := out + ".fairy-hash-0.tmp"
		save(collision, []byte("unrelated temporary content"))
		hash(in, out, 0)
		require(string(read(collision)) == "unrelated temporary content", "collision")
		check(os.Remove(collision))
		result["observations"] = rows
	case "sha":
		result["verification"] = "fairy-sha256-vectors"
		result["imageSHA256"] = digest(read(exe))
		vectors(func(label string, data []byte) {
			in := path("검증-" + label + ".bin")
			save(in, data)
			run(0, expected(in, len(data), digest(data)), "--hash", in)
		})
	case "compare":
		result["verification"] = "fairy-sha256-comparison"
		for _, s := range []string{actual, strings.ToUpper(actual), " \t" + actual + "\r\n", zeros} {
			comparison("--compare", s, "")
		}
		comparison("--compare", actual, target)
		comparison("--compare", zeros, target)
		for _, s := range []string{"", strings.Repeat("f", 63), strings.Repeat("f", 65), strings.Repeat("z", 64), actual[:32] + " " + actual[32:], strings.Repeat("가", 64)} {
			run(1, 12, "--compare", src, s)
		}
		before := read(target)
		run(1, 12, "--compare", src, "bad", target)
		require(bytes.Equal(before, read(target)), "damaged report")
		run(1, 2, "--compare", path("missing.bin"), actual)
		run(1, 12, "--compare", path("missing.bin"), "bad")
		run(1, 7, "--compare", src, actual, src)
	case "checksum":
		result["verification"] = "fairy-sha256-checksum-files"
		file := path("입력.sha256")
		text := actual + "  " + filepath.Base(src) + "\n"
		run(0, text, "--checksum", src)
		run(0, text, "--checksum", src, file)
		require(string(read(file)) == text, "saved checksum")
		comparison("--compare-file", file, "")
		for _, s := range []string{actual, strings.ToUpper(actual), actual + " *input.bin\r\n", "SHA256 (입력 Ω.txt) = " + actual, "\ufeff" + actual + "  input.bin\r\n", " \r\n" + actual + "\n\n"} {
			save(file, []byte(s))
			comparison("--compare-file", file, "")
		}
		save(file, []byte(zeros+"  other.bin\n"))
		comparison("--compare-file", file, target)
		before := read(target)
		wide := []byte{255, 254}
		for _, c := range []byte(actual) {
			wide = append(wide, c, 0)
		}
		for _, s := range []string{"", "bad", strings.Repeat("z", 64), actual + "  a\n" + actual + "  b\n", strings.Repeat("x", 65537), actual + "  a\x00", string(wide)} {
			save(file, []byte(s))
			run(1, 13, "--compare-file", src, file, target)
			require(bytes.Equal(before, read(target)), "invalid input damaged report")
		}
		run(1, 13, "--compare-file", path("missing.bin"), file)
		run(1, 2, "--compare-file", src, path("missing.sha256"))
		run(1, 7, "--checksum", src, src)
		alias := path("alias.bin")
		check(os.Link(src, alias))
		run(1, 7, "--checksum", src, alias)
		save(file, []byte(actual))
		comparison("--compare-file", file, target)
	default:
		panic("expected cli, sha, compare, checksum or benchmark")
	}
	require(string(read(src)) == "abc", "source changed")
	entries, e := os.ReadDir(root)
	check(e)
	for _, f := range entries {
		require(!strings.HasSuffix(f.Name(), ".tmp"), "temporary report leaked")
	}
	result["cases"] = count
	return result
}
func vectors(add func(string, []byte)) {
	r := corpus.New(0xfa17)
	add("abc", []byte("abc"))
	add("million-a", bytes.Repeat([]byte{'a'}, 1000000))
	add("zero-read-boundary", make([]byte, 65537))
	add("ff-read-boundary", bytes.Repeat([]byte{255}, 65537))
	add("random-large", r.Bytes(1048833))
	for _, n := range []int{0, 1, 2, 7, 31, 55, 56, 57, 63, 64, 65, 119, 120, 127, 128, 129, 65535, 65536, 65537} {
		add(fmt.Sprintf("random-%d", n), r.Bytes(n))
	}
}
func measure(exe, baseline string, mib, pairs int, reverse bool) obj {
	require(mib >= 16 && mib <= 1024 && pairs >= 1 && pairs <= 5, "expected --mib 16..1024 and --pairs 1..5")
	root := temp()
	defer os.RemoveAll(root)
	src := filepath.Join(root, "large-입력.bin")
	hash := fixtureFile(src, mib)
	want := expected(src, mib<<20, hash)
	labels := []string{"current"}
	images := map[string]string{"current": exe}
	if baseline != "" {
		labels = []string{"baseline", "current"}
		images["baseline"] = abs(baseline)
	}
	ids := map[string]string{}
	sizes := map[string]int{}
	for label, p := range images {
		b := read(p)
		ids[label] = digest(b)
		sizes[label] = len(b)
	}
	var rows []obj
	times := map[string][]float64{}
	if reverse {
		slices.Reverse(labels)
	}
	for i := range pairs {
		for _, label := range labels {
			b, elapsed := execute(images[label], 300*time.Second, 0, "--hash", src)
			matches(b, want)
			rows = append(rows, obj{"label": label, "pair": i + 1, "image": images[label], "imageBytes": sizes[label], "imageSHA256": ids[label], "seconds": elapsed, "MiBPerSecond": float64(mib) / elapsed, "sha256": hash})
			times[label] = append(times[label], elapsed)
		}
		slices.Reverse(labels)
	}
	med := obj{}
	for k, v := range times {
		slices.Sort(v)
		med[k] = (v[pairs/2] + v[(pairs-1)/2]) / 2
	}
	return obj{"ok": true, "bytes": mib << 20, "measurements": rows, "processExited": true, "secondsMedian": med, "pairs": pairs, "methodology": "alternating run order; cached local file; whole process including startup; no GUI observer"}
}
func main() {
	defer func() {
		if e := recover(); e != nil {
			json.NewEncoder(os.Stdout).Encode(obj{"ok": false, "error": fmt.Sprint(e)})
			os.Exit(1)
		}
	}()
	output := flag.String("output", "", "archive directory or ICO path")
	var guiConfig guiOptions
	guiConfig.flags()
	desktopMode := flag.String("mode", "keyboard", "isolated desktop mode")
	retain := flag.String("gate-exe", "", "keep temporary gate image")
	gate := flag.String("gate", "", "test-only I/O gate")
	compiler := flag.String("compiler", "", "Fairy C compiler")
	source := flag.String("source", ".", "source project")
	exe := flag.String("exe", "build/win32-hash.exe", "Fairy Hash image")
	baseline := flag.String("baseline", "", "reference image")
	mib := flag.Int("mib", 64, "fixture size")
	pairs := flag.Int("pairs", 1, "alternating pairs")
	reverse := flag.Bool("reverse", false, "current first")
	require(len(os.Args) > 1, "select check mode")
	mode := os.Args[1]
	check(flag.CommandLine.Parse(os.Args[2:]))
	if mode == "package" {
		require(flag.NArg() == 1, "expected archive")
		check(json.NewEncoder(os.Stdout).Encode(verifyArchive(".", read(flag.Arg(0)))))
		return
	}
	require(flag.NArg() == 0, "unexpected argument")
	var result obj
	switch mode {
	case "desktop":
		require(isolate != nil, "requires Windows AMD64")
		result = isolate(abs(*exe), *desktopMode)
	case "narrator":
		require(narratorSmoke != nil, "requires Windows AMD64")
		result = narratorSmoke()
	case "gui":
		result = guiConfig.run(abs(*exe))
	case "slow-io", "slow-save", "source-changes":
		result = gateTest(*compiler, mode, *retain)
	case "gate-build":
		result = gateBuild(*compiler, *gate, *output)
	case "prepare":
		check(prepare("."))
		result = obj{"ok": true}
	case "resources":
		result = resources(".", read(*exe))
	case "settings":
		result = settings(*compiler)
	case "release":
		hasExe := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "exe" {
				hasExe = true
			}
		})
		require(hasExe != (*compiler != ""), "select --exe or --compiler")
		if *output == "" {
			*output = "dist"
		}
		result = release(".", *compiler, *exe, *output)
	case "icon":
		if *output == "" {
			*output = "native/app.ico"
		}
		if *source == "." {
			*source = "native/app.svg"
		}
		b := render(read(*source))
		save(*output, b)
		result = obj{"ok": true, "bytes": len(b)}
	case "reader", "writer", "drop":
		result = probe(mode)
	case "profile":
		result = profile(*compiler, *source, *mib)
	case "benchmark":
		result = measure(abs(*exe), *baseline, *mib, *pairs, *reverse)
	default:
		result = verify(abs(*exe), mode)
	}
	check(json.NewEncoder(os.Stdout).Encode(result))
}
