package cli

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

type nativeCost struct {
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
		c := nativeCost{heap: new(int)}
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
