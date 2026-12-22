package cbackend

import (
	_ "embed"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/mir"
)

//go:embed abi5_cells.h
var cellHelpers string

//go:embed abi5_runtime.c.inc
var runtimeHelpers string

// ABI5RuntimeSource returns the exact private C input used for static linking.
func ABI5RuntimeSource() string {
	return ABI5CellRuntimeSource() + "uint32_t bc5_width(void) { return 1; }\n"
}

// ABI5CellRuntimeSource leaves lane dispatch to the native host.
func ABI5CellRuntimeSource() string { return "#define FY_CELL\n" + cellHelpers + runtimeHelpers }

// MIR verification has already bound each unsafe operation to its source
// scope. Keep only direct call sites to the validated scalar declarations.
func allowedLibraryUnsafe(fn mir.Function, helpers bool) bool {
	if len(fn.UnsafeOperations) == 0 {
		return true
	}
	if !helpers {
		return false
	}
	sites := map[string]bool{}
	for _, block := range fn.Blocks {
		t := block.Terminator
		if t.Kind == mir.TerminatorCall && t.ForeignABI == "C" {
			sites[t.Entity] = true
		}
	}
	for _, op := range fn.UnsafeOperations {
		if !sites[op.Entity] {
			return false
		}
	}
	return true
}

func (o CABILibraryOptions) allowForeign() func(mir.ForeignFunction) bool {
	if o.BrowserRuntime {
		return backend.IsABI5Runtime
	}
	if o.BrowserCells {
		return backend.IsCellHelper
	}
	if o.BrowserF32Bits {
		return backend.IsBrowserMath
	}
	return nil
}
