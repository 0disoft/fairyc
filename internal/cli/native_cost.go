package cli

import (
	"sort"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type nativeCost struct {
	span              hir.Span
	cpu               string
	heap              *int
	foreign, cleanups int
}

// Direct sites only. External implementations with unknown allocation
// behavior cannot be treated as allocation-free.
func nativeCosts(p mir.Program) map[string]nativeCost {
	names := map[hir.SymbolID]string{}
	for _, f := range p.ForeignFunctions {
		names[f.Symbol] = f.LinkName
	}
	result := map[string]nativeCost{}
	for _, f := range p.Functions {
		c := nativeCost{span: f.Span, cpu: f.CPU, heap: new(int)}
		for _, path := range f.CleanupPaths {
			if len(path.Actions) > 0 {
				c.cleanups++
			}
		}
		for _, block := range f.Blocks {
			t := block.Terminator
			if name, ok := names[t.Callee]; ok && t.Kind == mir.TerminatorCall {
				c.foreign++
				switch name {
				case "malloc", "calloc", "realloc", "aligned_alloc":
					if c.heap != nil {
						*c.heap++
					}
				case "free":
				default:
					c.heap = nil
				}
			}
		}
		result[f.Name] = c
	}
	return result
}

// Index each snapshot once. Optimization remarks may be attached to an
// inlined caller, so this is the function line, never a guessed loop line.
func functionLines(w workspaceloader.Workspace) func(hir.Span) *int {
	type key struct {
		pkg    hir.PackageID
		source string
	}
	indices := map[key][]int{}
	return func(span hir.Span) *int {
		pkg, path := span.SourceFile()
		k := key{pkg, path}
		ends, ok := indices[k]
		if !ok {
			if _, data, found := w.DiagnosticSource(pkg, path); found {
				for i, b := range data {
					if b == '\n' {
						ends = append(ends, i)
					}
				}
				ends = append(ends, len(data))
			}
			indices[k] = ends
		}
		if len(ends) == 0 || span.StartByte < 0 || span.StartByte >= ends[len(ends)-1] {
			return nil
		}
		n := sort.SearchInts(ends, span.StartByte) + 1
		return &n
	}
}
