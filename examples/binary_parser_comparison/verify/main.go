// Command verify compares the release parsers on Windows AMD64.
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
	"slices"
	"strings"
	"time"
)

type object = map[string]any

const example = "examples/binary_parser_comparison/"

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
func abs(p string) string  { v, e := filepath.Abs(p); check(e); return v }
func read(p string) []byte { b, e := os.ReadFile(p); check(e); return b }
func write(p, src string)  { check(os.WriteFile(p, []byte(src), 0600)) }
func change(s, a, b string) string {
	require(strings.Count(s, a) == 1, "expected one "+a)
	return strings.Replace(s, a, b, 1)
}
func execute(dir string, exit int, exe string, args ...string) (string, string) {
	timeout := 180 * time.Second
	if args != nil && args[0] == "build-exe" {
		timeout = 1200 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	var diag bytes.Buffer
	cmd.Stderr = &diag
	b, e := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit {
		panic(fmt.Sprintf("%s %v: %v %s %s", exe, args, e, b, diag.String()))
	}
	return string(b), strings.ReplaceAll(diag.String(), "\r\n", "\n")
}
func setup(dir, source string) {
	check(os.MkdirAll(filepath.Join(dir, "src"), 0700))
	for _, name := range []string{"fairy.toml", "fairy.windows.json", "clock.c"} {
		write(filepath.Join(dir, name), string(read(example+name)))
	}
	write(filepath.Join(dir, "src/main.fy"), source)
}
func buildZig(dir, zig, name, source string, onlyIR bool) string {
	path := filepath.Join(dir, name)
	write(path+".zig", source)
	flags := []string{"build-exe", path + ".zig", filepath.Join(dir, "clock.c"), "-lc", "-lkernel32", "-target", "x86_64-windows-msvc", "-mcpu", "baseline", "-O", "ReleaseSafe"}
	if onlyIR {
		flags = append(flags, "-fno-emit-bin", "-femit-llvm-ir="+path+".ll")
	} else {
		flags = append(flags, "-femit-bin="+path+".exe")
	}
	execute(dir, 0, zig, flags...)
	if onlyIR {
		info, e := os.Stat(path + ".ll")
		check(e)
		require(info.Size() > 0, "empty IR")
	}
	return path + ".exe"
}
func guards(dir, before, compiler, source string) object {
	const move = "    let ref u8[] input = bytes::view(ref buffer);"
	moved := change(source, move, move+"\n    release(buffer);") + "\nfn void release(bytes::Buffer buffer) {}\n"
	borrowed := filepath.Join(dir, "borrowed")
	setup(borrowed, moved)
	_, borrow := execute(borrowed, 3, compiler, "check")
	require(strings.Contains(borrow, "E2105"), borrow)
	const signature = "fn Result<usize, i32> decode(ref u8[] input) {"
	const opening = `
    switch (fs::open_read_utf8("audit.bin")) {
        case .ok(file): { discard fs::close(file); }
        case .err(_): {}
    };`
	missing := filepath.Join(dir, "undeclared")
	setup(missing, change(source, signature, signature+opening))
	_, problem := execute(missing, 3, compiler, "check")
	require(strings.Contains(problem, "E7102"), problem)
	after := filepath.Join(dir, "after")
	setup(after, change(source, signature, "@effects(filesystem)\n"+signature+opening))
	execute(after, 0, compiler, "check")
	execute(before, 0, compiler, "lock")
	execute(after, 0, compiler, "lock")
	out, gate := execute(after, 2, compiler, "experimental", "atlas-diff", "--baseline", before, "--package-uid", "example.binary-parser-comparison", "--max-declarations", "1000", "--max-output-bytes", "262144", "--symbol", "main::decode", "--deny-new-effect", "filesystem")
	require(out == "" && strings.Contains(gate, `denied new effect "filesystem" on "main::decode"`), gate)
	return object{"fairy_borrow": strings.TrimSpace(borrow), "fairy_undeclared_effect": strings.TrimSpace(problem), "fairy_atlas_gate": strings.Split(gate, "\n")[0]}
}
func payload() ([]byte, int, int64) {
	var data []byte
	var sum int64
	for _, n := range []int{0, 1, 31, 255, 512} {
		data = binary.LittleEndian.AppendUint16(data, uint16(n))
		for i := range n {
			b := byte(i*17 + n)
			sum += int64(b)
			data = append(data, b)
		}
	}
	reps := (16 << 20) / len(data)
	return bytes.Repeat(data, reps), 5 * reps, sum * int64(reps)
}
func parse(dir, exe string, exit int, sum int64) float64 {
	out, diag := execute(dir, exit, exe)
	require(diag == "", diag)
	if exit != 0 {
		require(out == "", out)
		return 0
	}
	var value, ticks, freq int64
	_, e := fmt.Sscan(out, &value, &ticks, &freq)
	check(e)
	require(len(strings.Fields(out)) == 3 && value == sum && ticks >= 0 && freq > 0, out)
	return float64(ticks) * 1000 / float64(freq)
}
func main() {
	compiler := flag.String("fairyc", "", "compiler path")
	zig := flag.String("zig", "", "Zig path")
	guardsOnly := flag.Bool("guards-only", false, "check Fairy C diagnostics only")
	flag.Parse()
	require(*compiler != "" && (*guardsOnly || *zig != ""), "expected --fairyc FILE --zig FILE")
	*compiler = abs(*compiler)
	*zig = abs(*zig)
	dir, e := os.MkdirTemp("", "parser-comparison-")
	check(e)
	defer os.RemoveAll(dir)
	src := strings.ReplaceAll(string(read(example+"src/main.fy")), "\r\n", "\n")
	z := strings.ReplaceAll(string(read(example+"parser.zig")), "\r\n", "\n")
	base := filepath.Join(dir, "baseline")
	setup(base, src)
	execute(base, 0, *compiler, "check")
	checks := guards(dir, base, *compiler, src)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if *guardsOnly {
		check(enc.Encode(checks))
		return
	}
	execute(base, 0, *compiler, "prepare", "--all")
	execute(base, 0, *compiler, "build", "--release", "--locked")
	bins := []string{filepath.Join(base, "build/binary-parser.exe"), buildZig(base, *zig, "zig-parser", z, false)}
	stale := change(z, "    defer allocator.free(buffer);\n", "")
	const input = "    const input: []const u8 = buffer;"
	buildZig(base, *zig, "zig-lifetime-check", change(stale, input, input+"\n    allocator.free(buffer);"), true)
	const offset = "    var offset: usize = 0;"
	buildZig(base, *zig, "zig-effect-check", change(z, offset, "    if (fopen(\"audit.bin\", \"rb\")) |file| _ = fclose(file);\n"+offset), true)
	checks["zig_lifetime_and_file_effect"] = "compiled to LLVM IR; not executed"
	path := filepath.Join(base, "input.bin")
	cases := object{}
	for _, tc := range []struct {
		name, data string
		code       int
		sum        int64
	}{{"empty", "", 0, 0}, {"empty record", "\x00\x00", 0, 0}, {"complete records", "\x02\x00\x00\xff\x00\x00\x01\x00\x2a", 0, 297}, {"truncated header", "\x00\x00\x01", 2, 0}, {"truncated payload", "\x02\x00\xff", 3, 0}} {
		write(path, tc.data)
		for _, bin := range bins {
			parse(base, bin, tc.code, tc.sum)
		}
		var sum any = tc.sum
		if tc.code != 0 {
			sum = nil
		}
		cases[tc.name] = object{"exit": tc.code, "checksum": sum}
	}
	data, n, total := payload()
	check(os.WriteFile(path, data, 0600))
	var times [2][]float64
	for i := range 10 {
		for j := range 2 {
			k := (i + j) % 2
			ms := parse(base, bins[k], 0, total)
			if i > 0 {
				require(ms > 0, "invalid duration")
				times[k] = append(times[k], ms)
			}
		}
	}
	results := object{}
	for i, name := range []string{"Fairy C", "Zig"} {
		v := slices.Clone(times[i])
		slices.Sort(v)
		results[name] = object{"samples_ms": times[i], "median_ms": v[4], "MiB/s": float64(len(data)) * 1000 / (1 << 20) / v[4]}
	}
	version, _ := execute(dir, 0, *zig, "version")
	check(enc.Encode(object{"fairyc_sha256": fmt.Sprintf("%x", sha256.Sum256(read(*compiler))), "zig_version": strings.TrimSpace(version), "cases": cases, "guards": checks, "benchmark": object{"bytes": len(data), "records": n, "checksum": total, "input_sha256": fmt.Sprintf("%x", sha256.Sum256(data)), "samples": results}}))
}
