// Command fairyc-wasm-layout checks independent C declarations against
// compiler layouts without enabling browser code generation.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const version = "3.1.69"
const fixture = "spec/fixtures/layout/wasm32"
const declarations = `#include <stdint.h>
#include <stddef.h>
typedef void (*Callback)(void);
typedef struct { uint8_t tag; void *data; size_t len; } Header;
typedef struct { uint8_t marker; Header header; int64_t stamp; uint32_t lanes[3]; } Frame;
typedef struct { int32_t x, y, width, height; } Sprite;
typedef struct { const uint8_t *data; size_t len; } View;
static volatile uint32_t endian = 0x01020304u;
static Frame frames[2];
static uint8_t bytes[7];
static volatile View view = {bytes, sizeof(bytes)};
`

type fact struct {
	expr        string
	want        uint64
	runtimeOnly bool
}

func expectations() ([]fact, error) {
	spec, ok := target.Lookup(target.Wasm32Emscripten)
	if !ok {
		return nil, fmt.Errorf("missing target")
	}
	if spec.Endianness != "little" {
		return nil, fmt.Errorf("expected little-endian wasm32 model, got %s", spec.Endianness)
	}
	engine, err := layout.New(spec)
	if err != nil {
		return nil, err
	}
	w, err := workspaceloader.Load(fixture)
	if err != nil {
		return nil, err
	}
	records, err := workspacecompiler.BrowserRecords(w)
	if err != nil {
		return nil, err
	}
	var checks []fact
	add := func(name string, r layout.Result) {
		checks = append(checks, fact{"sizeof(" + name + ")", r.SizeBytes, false}, fact{"_Alignof(" + name + ")", r.AlignmentBytes, false})
		for _, field := range r.Fields {
			checks = append(checks, fact{"offsetof(" + name + ", " + field.Name + ")", field.OffsetBytes, false}, fact{"sizeof(((" + name + "*)0)->" + field.Name + ")", field.SizeBytes, false})
		}
	}
	for _, item := range []struct {
		name string
		typ  layout.Type
	}{
		{"void *", layout.Type{Kind: layout.KindPointer}},
		{"Callback", layout.Type{Kind: layout.KindFunctionPtr}},
		{"long", layout.Type{Kind: layout.KindCScalar, Name: "c.long"}},
		{"size_t", layout.Type{Kind: layout.KindLanguageScalar, Name: "usize"}},
		{"ptrdiff_t", layout.Type{Kind: layout.KindLanguageScalar, Name: "isize"}},
		{"int64_t", layout.Type{Kind: layout.KindLanguageScalar, Name: "i64"}},
	} {
		r, err := engine.Of(item.typ)
		if err != nil {
			return nil, err
		}
		add(item.name, r)
	}
	view, err := engine.BufferView()
	if err != nil {
		return nil, err
	}
	add("View", view)
	for _, name := range []string{"Header", "Frame", "Sprite"} {
		r, err := cbackend.BrowserStructLayout(records, name)
		if err != nil {
			return nil, err
		}
		add(name, r)
		if name == "Frame" {
			checks = append(checks, fact{"sizeof(frames[0])", r.SizeBytes, false}, fact{"(uintptr_t)&frames[1] - (uintptr_t)&frames[0]", r.SizeBytes, true})
		}
	}
	return append(checks, fact{"*(volatile unsigned char *)&endian", 4, true}, fact{"view.len", 7, true}, fact{"view.data == bytes", 1, true}), nil
}

func source(checks []fact) string {
	var b strings.Builder
	b.WriteString(declarations)
	for i, c := range checks {
		if !c.runtimeOnly {
			fmt.Fprintf(&b, "_Static_assert((%s) == %d, \"layout check %d\");\n", c.expr, c.want, i)
		}
	}
	b.WriteString("uint32_t probe(uint32_t index) { switch (index) {\n")
	for i, c := range checks {
		fmt.Fprintf(&b, "case %d: return (uint32_t)(%s);\n", i, c.expr)
	}
	b.WriteString("default: return UINT32_MAX; } }\n")
	return b.String()
}

const runModule = `
const mod = new WebAssembly.Module(require("node:fs").readFileSync(process.argv[1]));
if (WebAssembly.Module.imports(mod).length) throw Error("unexpected imports");
const {probe, _initialize} = new WebAssembly.Instance(mod).exports;
if (_initialize) _initialize();
const n = Number(process.argv[2]);
if ((probe(n) >>> 0) !== 0xffffffff) throw Error("invalid sentinel");
console.log(JSON.stringify(Array.from({length:n}, (_,i)=>probe(i) >>> 0)));
`

func compare(checks []fact, data []byte) error {
	var values []*uint64
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	if len(values) != len(checks) {
		return fmt.Errorf("received %d of %d layout facts", len(values), len(checks))
	}
	for i, c := range checks {
		if values[i] == nil {
			return fmt.Errorf("%s: missing Wasm value", c.expr)
		}
		if *values[i] != c.want {
			return fmt.Errorf("%s: Wasm returned %d, compiler expects %d", c.expr, *values[i], c.want)
		}
	}
	return nil
}

func run(ctx context.Context) error {
	checks, err := expectations()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "fairyc-wasm-layout-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	invoke := func(name string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = dir
		cmd.Stderr = os.Stderr
		return cmd.Output()
	}
	v, err := invoke("emcc", "--version")
	if err != nil {
		return fmt.Errorf("require emcc %s: %w", version, err)
	}
	if !strings.Contains(" "+strings.SplitN(string(v), "\n", 2)[0]+" ", " "+version+" ") {
		return fmt.Errorf("require emcc %s, got %s", version, v)
	}
	if err := os.WriteFile(filepath.Join(dir, "layout.c"), []byte(source(checks)), 0600); err != nil {
		return err
	}
	if _, err := invoke("emcc", "-std=c11", "-Wall", "-Wextra", "-Werror", "-O0", "--no-entry", "-sEXPORTED_FUNCTIONS=_probe", "layout.c", "-o", "layout.wasm"); err != nil {
		return fmt.Errorf("compile layout probe: %w", err)
	}
	data, err := invoke("node", "-e", runModule, "layout.wasm", fmt.Sprint(len(checks)))
	if err != nil {
		return fmt.Errorf("execute Wasm probe: %w", err)
	}
	if err := compare(checks, data); err != nil {
		return err
	}
	fmt.Printf("PASS %s emcc %s: %d layout checks\n", target.Wasm32Emscripten, version, len(checks))
	return nil
}
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
