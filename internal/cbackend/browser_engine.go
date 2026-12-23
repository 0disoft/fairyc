package cbackend

import (
	"context"
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type EngineRoot struct {
	Function string `json:"function"`
	Alias    string `json:"alias"`
}

type EngineImport struct {
	Symbol     string     `json:"symbol"`
	Ownership  string     `json:"ownership"`
	Parameters []hir.Type `json:"parameters"`
	Result     hir.Type   `json:"result"`
}

// EngineLocation associates a generated symbol with its source for this build only.
type EngineLocation struct {
	Function string `json:"function"`
	Symbol   string `json:"symbol"`
	Source   string `json:"source"`
	Start    int    `json:"startByte"`
	End      int    `json:"endByte"`
}

type BrownieEngine struct {
	Locations []EngineLocation `json:"-"`
	Source    string           `json:"-"`
	Roots     []EngineRoot     `json:"roots"`
	Imports   []EngineImport   `json:"cImports"`
}

// EmitBrownieEngine emits a private translation unit for the pinned SDK
// adapter only. These entry points are never public Wasm exports.
func EmitBrownieEngine(p mir.Program, prefix string) (BrownieEngine, error) {
	return emitEngine(p, prefix, target.Wasm32Emscripten, nil, false)
}

// EmitNativeBrownieEngine uses the same resolved MIR roots as the Wasm
// adapter. The migration and layout roots stay private to Linux.
func EmitNativeBrownieEngine(p mir.Program, prefix string, storage bool) (BrownieEngine, error) {
	return emitEngine(p, prefix, target.X8664LinuxGNU, []EngineRoot{
		{"migration::convert", "convert"}, {"layouts::describe", "layouts"},
	}, storage)
}

func emitEngine(p mir.Program, prefix string, id target.ID, extra []EngineRoot, storage bool) (BrownieEngine, error) {
	engine := BrownieEngine{Roots: []EngineRoot{
		{"ir::empty", "empty"}, {"compiler::compile", "compile"}, {"vm::execute", "execute"},
		{"proof::analyze", "prove"}, {"bridge::describe", "describe"}, {"bridge::freeze", "freeze"},
		{"main::encoded_instruction", "instruction"}, {"ir::function", "function"},
	}}
	engine.Roots = append(engine.Roots, extra...)
	names := make([]string, len(engine.Roots))
	for i, root := range engine.Roots {
		names[i] = prefix + root.Function
	}
	if id == target.Wasm32Emscripten {
		if err := backend.CheckBrowserLibrary(p, names, engineImport); err != nil {
			return BrownieEngine{}, err
		}
	}
	plan, err := prepareEmission(context.Background(), p, Profile{Target: id, Dialect: DialectC11}, emissionRequest{entry: names[0], additionalRoots: names, library: true, storageTransfers: storage})
	if err != nil {
		return BrownieEngine{}, err
	}
	ids, err := cABIAdditionalRoots(plan.functions, names, "engine")
	if err != nil {
		return BrownieEngine{}, err
	}
	for _, f := range plan.foreignFunctions {
		if !engineImport(f) {
			return BrownieEngine{}, fmt.Errorf("unsupported engine import %s", f.LinkName)
		}
		engine.Imports = append(engine.Imports, EngineImport{f.LinkName, f.Ownership, append([]hir.Type{}, f.ParameterTypes...), f.ResultType})
	}
	e := &emitter{analysis: plan}
	// The pinned Linux bridge calls this root once per row. Fuse its
	// slice arguments and result with the wrapper without changing the ABI.
	if id == target.X8664LinuxGNU {
		e.inlineRoot = prefix + "vm::execute"
	}
	if err := e.emitUnitPrefix(&e.output); err != nil {
		return BrownieEngine{}, err
	}
	for i := range plan.functions {
		f := &plan.functions[i]
		_, src := f.Span.SourceFile()
		symbol := generatedFunctionName(i)
		if f.Name == e.inlineRoot {
			symbol = "fc5_execute"
		}
		engine.Locations = append(engine.Locations, EngineLocation{f.Name, symbol, src, f.Span.StartByte, f.Span.EndByte})
		if err := e.emitFunction(&e.output, i); err != nil {
			return BrownieEngine{}, err
		}
	}
	for i, n := range ids {
		fmt.Fprintf(&e.output, "#define engine_%s %s\n", engine.Roots[i].Alias, generatedFunctionName(n))
	}
	if id == target.X8664LinuxGNU {
		e.output.WriteString(plan.engineInitializer(ids[0]))
	}
	engine.Source = e.output.String()
	return engine, nil
}

func engineImport(f mir.ForeignFunction) bool {
	if backend.IsABI5Runtime(f) {
		return true
	}
	if f.ABI != "C" {
		return false
	}
	bytes := hir.RawPointer(hir.TypeU8, false)
	match := func(result hir.Type, args ...hir.Type) bool {
		return result == f.ResultType && slices.Equal(args, f.ParameterTypes)
	}
	switch f.LinkName {
	case "bc5_expired":
		return match(hir.TypeU32, hir.TypeI64)
	case "bc5_stopped":
		return match(hir.TypeU32)
	case "bc5_lane16", "bc5_lane32":
		return match(hir.TypeI64, bytes, hir.TypeUSize, hir.TypeUSize, hir.TypeUSize)
	case "fy_std_text_scan_utf8_v0":
		return match(hir.TypeU32, bytes, hir.TypeUSize, hir.RawPointer(hir.TypeUSize, true))
	case "fy_std_text_utf8_valid_v0":
		return match(hir.TypeU32, bytes, hir.TypeUSize)
	}
	return false
}
