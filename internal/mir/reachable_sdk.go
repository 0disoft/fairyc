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
	fields := map[hir.Type][]hir.Type{}
	var roots []hir.Type
	for _, r := range p.ResourceTypes {
		owner, _ := r.Span.SourceFile()
		if owner != sdk {
			roots = append(roots, r.Type)
		}
		for _, field := range r.Fields {
			fields[r.Type] = append(fields[r.Type], field.Type)
		}
	}
	for _, r := range p.StructTypes {
		owner, _ := r.Span.SourceFile()
		if owner != sdk {
			roots = append(roots, r.Type)
		}
		for _, field := range r.Fields {
			fields[r.Type] = append(fields[r.Type], field.Type)
		}
	}
	for _, r := range p.EnumTypes {
		owner, _ := r.Span.SourceFile()
		if owner != sdk {
			roots = append(roots, r.Type)
		}
		for _, v := range r.Variants {
			for _, field := range v.Fields {
				fields[r.Type] = append(fields[r.Type], field.Type)
			}
		}
	}
	used := map[hir.Type]bool{}
	var mark func(hir.Type)
	mark = func(t hir.Type) {
		if t == (hir.Type{}) || used[t] {
			return
		}
		used[t] = true
		if sym, ok := drops[t]; ok {
			queue = append(queue, sym)
		}
		d := t.Descriptor()
		mark(d.Element)
		mark(d.Failure)
		for _, field := range fields[t] {
			mark(field)
		}
	}
	for _, t := range roots {
		mark(t)
	}
	foreign := map[hir.SymbolID]ForeignFunction{}
	for _, e := range p.ForeignFunctions {
		foreign[e.Symbol] = e
		owner, _ := e.Span.SourceFile()
		if owner != sdk {
			queue = append(queue, e.Symbol)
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
		if referenced[id] {
			continue
		}
		referenced[id] = true
		if e, ok := foreign[id]; ok {
			mark(e.ResultType)
			for _, t := range e.ParameterTypes {
				mark(t)
			}
		}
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
			mark(b.Terminator.SwitchType)
			if b.Terminator.Kind == TerminatorCall || b.Terminator.Parallel != nil {
				queue = append(queue, b.Terminator.Callee)
			}
			for _, op := range b.Operations {
				mark(op.Type)
				mark(op.OwnerType)
				mark(op.IndexType)
				if op.Symbol != hir.NoSymbol {
					queue = append(queue, op.Symbol)
				}
			}
		}
	}
	verify := Verify
	if storage {
		verify = VerifyStorageTransfers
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
	q.StructTypes = nil
	for _, r := range p.StructTypes {
		if used[r.Type] {
			q.StructTypes = append(q.StructTypes, r)
		}
	}
	q.EnumTypes = nil
	for _, r := range p.EnumTypes {
		if used[r.Type] {
			q.EnumTypes = append(q.EnumTypes, r)
		}
	}
	if len(verify(q)) != 0 {
		return p, "projection-verification"
	}
	if len(q.StructTypes) != len(p.StructTypes) || len(q.EnumTypes) != len(p.EnumTypes) {
		return q, "projected-records"
	}
	return q, "projected"
}
