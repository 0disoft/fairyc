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

// EmitBrownieEngine emits a private translation unit for the pinned SDK
// adapter only. These entry points are never public Wasm exports.
func EmitBrownieEngine(p mir.Program, prefix string) (string, error) {
	names := []string{"ir::empty", "compiler::compile", "vm::execute", "proof::analyze", "bridge::describe", "bridge::freeze", "main::encoded_instruction", "ir::function"}
	for i := range names {
		names[i] = prefix + names[i]
	}
	plan, err := prepareEmission(context.Background(), p, Profile{Target: target.Wasm32Emscripten, Dialect: DialectC11}, emissionRequest{entry: names[0], additionalRoots: names, library: true})
	if err != nil {
		return "", err
	}
	ids, err := cABIAdditionalRoots(plan.functions, names, "engine")
	if err != nil {
		return "", err
	}
	for _, f := range plan.foreignFunctions {
		if !engineImport(f) {
			return "", fmt.Errorf("unsupported engine import %s", f.LinkName)
		}
	}
	e := &emitter{analysis: plan}
	if err := e.emitUnitPrefix(&e.output); err != nil {
		return "", err
	}
	for i := range plan.functions {
		if err := e.emitFunction(&e.output, i); err != nil {
			return "", err
		}
	}
	aliases := [...]string{"empty", "compile", "execute", "prove", "describe", "freeze", "instruction", "function"}
	for i, n := range ids {
		fmt.Fprintf(&e.output, "#define engine_%s fy_fn_%d\n", aliases[i], n)
	}
	return e.output.String(), nil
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
