package mir

import "github.com/0disoft/fairyc/internal/hir"

// ReachableSDK retains application exports, closure targets, callback edges,
// parallel callees and live drop glue. Both sides must satisfy the same
// verifier before the projection can replace the source program.
func ReachableSDK(p Program, sdk hir.PackageID, storage bool) (Program, string) {
	if sdk == 0 {
		return p, "no-sdk"
	}
	live := map[hir.SymbolID]bool{}
	referenced := map[hir.SymbolID]bool{}
	funcs := map[hir.SymbolID]*Function{}
	var queue []hir.SymbolID
	drops := map[hir.Type]hir.SymbolID{}
	for _, r := range p.ResourceTypes {
		drops[r.Type] = r.DropSymbol
	}
	used := map[hir.Type]bool{}
	var mark func(hir.Type)
	mark = func(t hir.Type) {
		if t == (hir.Type{}) || used[t] {
			return
		}
		used[t] = true
		if sym := drops[t]; sym != 0 {
			queue = append(queue, sym)
		}
		d := t.Descriptor()
		mark(d.Element)
		mark(d.Failure)
	}
	for _, r := range p.ResourceTypes {
		owner, _ := r.Span.SourceFile()
		if owner != sdk {
			mark(r.Type)
		}
		for _, f := range r.Fields {
			mark(f.Type)
		}
	}
	for _, s := range p.StructTypes {
		for _, f := range s.Fields {
			mark(f.Type)
		}
	}
	for _, e := range p.EnumTypes {
		for _, v := range e.Variants {
			for _, f := range v.Fields {
				mark(f.Type)
			}
		}
	}
	for i := range p.Functions {
		f := &p.Functions[i]
		funcs[f.Symbol] = f
		owner, _ := f.Span.SourceFile()
		if owner != sdk || f.ClosureTarget {
			queue = append(queue, f.Symbol)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		referenced[id] = true
		f := funcs[id]
		if f == nil || live[id] {
			continue
		}
		live[id] = true
		mark(f.DropGlueFor)
		mark(f.ResultType)
		for _, t := range f.ParameterTypes {
			mark(t)
		}
		for _, r := range f.Resources {
			mark(r.Type)
		}
		for _, b := range f.Blocks {
			// Parallel calls carry their target in Callee. Atomic jobs
			// have no function target. Callback symbols are operation edges.
			queue = append(queue, b.Terminator.Callee)
			for _, op := range b.Operations {
				mark(op.Type)
				mark(op.OwnerType)
				mark(op.IndexType)
				if op.Symbol != 0 {
					queue = append(queue, op.Symbol)
				}
			}
		}
	}
	verify := Verify
	if storage {
		verify = VerifyStorageTransfers
	}
	if len(live) == len(p.Functions) {
		return p, "all-reachable"
	}
	if len(verify(p)) != 0 {
		return p, "input-verification"
	}
	q := p
	q.Functions = nil
	for _, f := range p.Functions {
		if live[f.Symbol] {
			q.Functions = append(q.Functions, f)
		}
	}
	q.ResourceTypes = nil
	for _, r := range p.ResourceTypes {
		if used[r.Type] || live[r.DropSymbol] {
			q.ResourceTypes = append(q.ResourceTypes, r)
		}
	}
	q.ForeignFunctions = nil
	for _, f := range p.ForeignFunctions {
		owner, _ := f.Span.SourceFile()
		if owner != sdk || referenced[f.Symbol] {
			q.ForeignFunctions = append(q.ForeignFunctions, f)
		}
	}
	// Elide unused private SDK records only if re-verification accepts the
	// remaining declaration set (including transitive field dependencies).
	candidate := q
	candidate.StructTypes = nil
	for _, s := range q.StructTypes {
		owner, _ := s.Span.SourceFile()
		if owner != sdk || s.ReprC {
			candidate.StructTypes = append(candidate.StructTypes, s)
		}
	}
	if len(candidate.StructTypes) != len(q.StructTypes) && len(verify(candidate)) == 0 {
		return candidate, "projected-records"
	}
	if len(verify(q)) != 0 {
		return p, "projection-verification"
	}
	return q, "projected"
}
