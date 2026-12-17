// Command signatureoracle captures real generic signature diagnostics and their original byte spans.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func integer(v string) int { n, e := strconv.Atoi(v); check(e); return n }

type testCase struct{ name, body string }

func cases() []testCase {
	var list []testCase
	for _, scalar := range strings.Fields("i8 i16 isize u16 u64 f32 f64 bool u8 i32 i64 u32 usize") {
		list = append(list, testCase{scalar, fmt.Sprintf("fn T id<T>(T x){return x;}fn void main(){discard id<%s>(42);}", scalar)})
	}
	return append(list, []testCase{
		{"Repeated", "fn T id<T>(T x){return x;}fn void main(){discard id<u16>(42);discard id<u16>(43);discard id<u64>(44);}"},
		{"Unused", "fn T unused<T>(T x){return x;}fn i32 main(){return 42;}"},
		{"UnusedParameter", "fn i32 constant<T>(){return 42;}fn i32 main(){return constant<u16>();}"},
		{"Reference", "fn ref T id<T>(ref T x){return x;}fn void main(){discard id<u16>(42);}"},
		{"Pointer", "fn ptr T id<T>(ptr T x){return x;}fn void main(){discard id<u16>(42);}"},
		{"Option", "fn Option<T> id<T>(Option<T> x){return x;}fn void main(){discard id<u16>(.none);}"},
		{"NestedOption", "fn Option<Option<T>> id<T>(Option<Option<T>> x){return x;}fn void main(){discard id<u16>(.none);}"},
		{"Result", "fn Result<T,i32> id<T>(Result<T,i32> x){return x;}fn void main(){discard id<u16>(.err(1));}"},
		{"Array", "fn T[2] id<T>(T[2] x){return x;}fn void main(){discard id<u16>(42);}"},
		{"Forward", "import helper as h;fn T outer<T>(T x){return h::id<T>(x);}fn void main(){discard outer<u16>(42);}"},
		{"Pair", "fn A pair<A,B>(A x,B y){return x;}fn void main(){discard pair<u16,u64>(42,43);}"},
	}...)
}

type diagnostic struct {
	Module  string `json:"module"`
	Feature string `json:"feature"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

func main() {
	compiler := flag.String("compiler", "", "reference compiler")
	output := flag.String("output", "", "new destination")
	flag.Parse()
	if *compiler == "" || *output == "" {
		panic("expected --compiler FILE --output DIR")
	}
	exe, e := filepath.Abs(*compiler)
	check(e)
	check(os.MkdirAll(filepath.Dir(*output), 0755))
	check(os.Mkdir(*output, 0755))
	wire := []byte("FYUSIG01")
	number := func(v int) {
		if v < 0 {
			panic("unknown module")
		}
		wire = binary.BigEndian.AppendUint64(wire, uint64(v))
	}
	field := func(s string) { number(len(s)); wire = append(wire, s...) }
	tests := cases()
	number(len(tests))
	var rows []map[string]any
	pattern := regexp.MustCompile(`^fairyc: semantic subset does not support type (.+) at ([a-z]+)\.fy \[bytes ([0-9]+)\.\.([0-9]+)\]$`)
	imports := regexp.MustCompile(`import ([a-z]+) as [a-z]+;`)
	for _, tc := range tests {
		dir := filepath.Join(*output, tc.name)
		check(os.MkdirAll(filepath.Join(dir, "src"), 0755))
		check(os.WriteFile(filepath.Join(dir, "fairy.toml"), []byte(`schema='fairyc.manifest/v1'
[package]
uid='example.unsupported.signatures'
name='unsupported-signatures'
version='1.0.0'
language='fairyc-language/21'
source='src'
`), 0644))
		sources := map[string]string{"root": tc.body}
		if tc.name == "Forward" {
			sources["helper"] = "pub fn T id<T>(T x){return x;}"
		}
		names := slices.Sorted(maps.Keys(sources))
		for _, name := range names {
			sources[name] = "module " + name + "; // 한글\r\n" + sources[name]
			check(os.WriteFile(filepath.Join(dir, "src", name+".fy"), []byte(sources[name]), 0644))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		cmd := exec.CommandContext(ctx, exe, "check")
		cmd.Dir = dir
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, e := cmd.Output()
		cancel()
		if cmd.ProcessState == nil {
			check(e)
		}
		code := cmd.ProcessState.ExitCode()
		diagnostics := []diagnostic{}
		for _, line := range strings.Split(stderr.String(), "\n") {
			if m := pattern.FindStringSubmatch(strings.TrimSuffix(line, "\r")); m != nil {
				diagnostics = append(diagnostics, diagnostic{m[2], m[1], integer(m[3]), integer(m[4])})
			}
		}
		want, status := 0, 0
		switch tc.name {
		case "Reference", "Pointer", "Array":
			want = 2
			status = 3
		case "bool", "i8", "i16", "isize", "u16", "u64", "f32", "f64", "Repeated", "Forward", "Pair":
			status = 3
		}
		if code != status || len(diagnostics) != want || want != 0 && (len(out) != 0 || len(strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")) != want) {
			panic(fmt.Sprintf("%s: exit %d %s", tc.name, code, stderr.String()))
		}
		number(len(names))
		field(tc.name)
		for _, name := range names {
			field(name)
			field(sources[name])
			deps := imports.FindAllStringSubmatch(sources[name], -1)
			number(len(deps))
			for _, m := range deps {
				number(slices.Index(names, m[1]))
			}
		}
		number(len(diagnostics))
		for _, d := range diagnostics {
			number(slices.Index(names, d.Module))
			number(d.Start)
			number(d.End)
			field(d.Feature)
		}
		rows = append(rows, map[string]any{"name": tc.name, "exit": code, "stdout": string(out), "stderr": stderr.String(), "sources": sources, "diagnostics": diagnostics})
		fmt.Println(tc.name, code, len(diagnostics))
	}
	image, e := os.ReadFile(exe)
	check(e)
	report, e := json.MarshalIndent(map[string]any{"schema": "fairyc.unsupported-signature-oracle/v1", "compiler": map[string]any{"path": exe, "sha256": fmt.Sprintf("%x", sha256.Sum256(image))}, "fixtureSHA256": fmt.Sprintf("%x", sha256.Sum256(wire)), "cases": rows}, "", "  ")
	check(e)
	check(os.WriteFile(filepath.Join(*output, "fixture.bin"), wire, 0644))
	check(os.WriteFile(filepath.Join(*output, "observations.json"), append(report, '\n'), 0644))
}
