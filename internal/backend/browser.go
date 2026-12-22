package backend

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

type MissingBrowserExport string

func (name MissingBrowserExport) Error() string {
	return fmt.Sprintf("missing browser export %q", string(name))
}

// Walk only selected roots. A predecessor per symbol gives a bounded,
// deterministic diagnostic path even for recursive and shared helpers.
func CheckBrowserLibrary(p mir.Program, roots []string, allow func(mir.ForeignFunction) bool) error {
	names := map[string]*mir.Function{}
	symbols := map[hir.SymbolID]*mir.Function{}
	foreign := map[hir.SymbolID]mir.ForeignFunction{}
	for i := range p.Functions {
		f := &p.Functions[i]
		names[f.Name] = f
		symbols[f.Symbol] = f
	}
	for _, f := range p.ForeignFunctions {
		foreign[f.Symbol] = f
	}
	resources := mir.NewDropIndex(p.ResourceTypes)
	parent := map[*mir.Function]*mir.Function{}
	var queue []*mir.Function
	for _, name := range roots {
		f := names[name]
		if f == nil {
			return MissingBrowserExport(name)
		}
		parent[f] = nil
		queue = append(queue, f)
	}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		reject := func(feature string) error {
			var path []string
			for fn := f; fn != nil; fn = parent[fn] {
				path = append(path, fn.Name)
			}
			slices.Reverse(path)
			return fmt.Errorf("unsupported wasm32 dependency: %s -> %s", strings.Join(path, " -> "), feature)
		}
		if mir.HasParallel(f) {
			return reject("parallel/pthread")
		}
		if f.CPU != "" || f.InlineBody != "" {
			return reject("native CPU specialization or inline body")
		}
		var missingDrop bool
		drop := resources.Walker(f, func(id hir.SymbolID, _ mir.ExecutionSite) {
			next := symbols[id]
			if next == nil {
				missingDrop = true
				return
			}
			if _, seen := parent[next]; !seen {
				parent[next] = f
				queue = append(queue, next)
			}
		})
		for _, b := range f.Blocks {
			for _, op := range b.Operations {
				switch op.Kind {
				case mir.OperationDrop:
					drop(op.Symbol, op.Span)
					if missingDrop {
						return reject("unresolved cleanup")
					}
				case mir.OperationRegionPlace, mir.OperationRegionReset:
					return reject("region allocation")
				case mir.OperationAssembly:
					return reject("native assembly " + op.Field)
				case mir.OperationMemory:
					if _, ok := hir.Endian(op.Operator); ok {
						continue
					}
					if _, _, ok := hir.FixedIntegerSignature(op.Operator); ok {
						continue
					}
					return reject("memory operation " + op.Operator)
				case mir.OperationCCallback, mir.OperationClosureCreate:
					return reject(op.Kind.String())
				}
			}
			term := b.Terminator
			if term.Kind != mir.TerminatorCall {
				continue
			}
			if term.ForeignABI != "" {
				fn := foreign[term.Callee]
				if allow != nil && term.ForeignABI == "C" && allow(fn) {
					continue
				}
				return reject("extern " + fn.LinkName)
			}
			next := symbols[term.Callee]
			if next == nil {
				return reject("unresolved call")
			}
			if _, seen := parent[next]; !seen {
				parent[next] = f
				queue = append(queue, next)
			}
		}
	}
	return nil
}

// IsCellHelper admits only signatures implemented inside the Wasm translation unit.
func IsCellHelper(f mir.ForeignFunction) bool {
	if f.ABI != "C" || f.Ownership != "" {
		return false
	}
	switch f.LinkName {
	case "bc5_cell_low", "bc5_cell_high":
		return f.ResultType == hir.TypeU32 && slices.Equal(f.ParameterTypes, []hir.Type{hir.TypeI64})
	case "bc5_cell_from_words":
		return f.ResultType == hir.TypeI64 && slices.Equal(f.ParameterTypes, []hir.Type{hir.TypeU32, hir.TypeU32})
	case "bc5_add":
		return f.ResultType == hir.TypeI64 && slices.Equal(f.ParameterTypes, []hir.Type{hir.TypeI64, hir.TypeI64})
	}
	return false
}

// IsBrowserMath limits the f32 profile to scalar functions supplied by emcc.
func IsBrowserMath(f mir.ForeignFunction) bool {
	if f.ABI != "C" || f.Ownership != "" || f.ResultType != hir.TypeF32 {
		return false
	}
	switch f.LinkName {
	case "sinf", "cosf", "sqrtf":
		return slices.Equal(f.ParameterTypes, []hir.Type{hir.TypeF32})
	case "atan2f":
		return slices.Equal(f.ParameterTypes, []hir.Type{hir.TypeF32, hir.TypeF32})
	}
	return false
}

// IsABI5Runtime admits the reviewed scalar runtime only. No host pointers,
// clock, allocation or arbitrary C symbols cross this boundary.
func IsABI5Runtime(f mir.ForeignFunction) bool {
	if IsCellHelper(f) {
		return true
	}
	if f.ABI != "C" || f.Ownership != "" {
		return false
	}
	switch f.LinkName {
	case "bc5_sub", "bc5_mul", "bc5_div", "bc5_rem":
		return f.ResultType == hir.TypeI64 && slices.Equal(f.ParameterTypes, []hir.Type{hir.TypeI64, hir.TypeI64})
	case "bc5_extend":
		return f.ResultType == hir.TypeI64 && slices.Equal(f.ParameterTypes, []hir.Type{hir.TypeI64, hir.TypeU32, hir.TypeU32})
	case "bc5_bounded_word":
		return f.ResultType == hir.TypeU32 && slices.Equal(f.ParameterTypes, []hir.Type{hir.TypeUSize})
	case "bc5_width":
		return f.ResultType == hir.TypeU32 && len(f.ParameterTypes) == 0
	}
	return false
}
