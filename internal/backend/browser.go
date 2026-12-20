package backend

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// Walk only selected roots. A predecessor per symbol gives a bounded,
// deterministic diagnostic path even for recursive and shared helpers.
func checkBrowserLibrary(p mir.Program, roots []string) error {
	names := map[string]*mir.Function{}
	symbols := map[hir.SymbolID]*mir.Function{}
	foreign := map[hir.SymbolID]string{}
	for i := range p.Functions {
		f := &p.Functions[i]
		names[f.Name] = f
		symbols[f.Symbol] = f
	}
	for _, f := range p.ForeignFunctions {
		foreign[f.Symbol] = f.LinkName
	}
	parent := map[*mir.Function]*mir.Function{}
	var queue []*mir.Function
	for _, name := range roots {
		f := names[name]
		if f == nil {
			return fmt.Errorf("missing browser export %q", name)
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
		for _, b := range f.Blocks {
			for _, op := range b.Operations {
				switch op.Kind {
				case mir.OperationAssembly:
					return reject("native assembly " + op.Field)
				case mir.OperationMemory:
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
				return reject("extern " + foreign[term.Callee])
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
