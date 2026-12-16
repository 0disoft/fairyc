package cli

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// Executable links only. Keep all user functions, indirect targets and drops.
// Fail closed to the original verified module if projection loses any invariant.
func reachableSDK(p mir.Program, w workspaceloader.Workspace, storage bool) mir.Program {
	pkg, ok := w.Package(sdkstdlib.PackagePath)
	if !ok || pkg.SourceKind != workspaceloader.SourceKindSDK {
		return p
	}
	metadata, err := w.SemanticPackages()
	if err != nil {
		return p
	}
	var sdk hir.PackageID
	for _, m := range metadata {
		if m.Path == sdkstdlib.PackagePath {
			sdk = m.ID
		}
	}
	if sdk == 0 {
		return p
	}
	live := map[hir.SymbolID]bool{}
	funcs := map[hir.SymbolID]*mir.Function{}
	var queue []hir.SymbolID
	for i := range p.Functions {
		f := &p.Functions[i]
		funcs[f.Symbol] = f
		owner, _ := f.Span.SourceFile()
		if owner != sdk || f.ClosureTarget || f.DropGlueFor != (hir.Type{}) {
			queue = append(queue, f.Symbol)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		f := funcs[id]
		if f == nil || live[id] {
			continue
		}
		live[id] = true
		for _, b := range f.Blocks {
			if b.Terminator.Parallel != nil {
				return p
			}
			queue = append(queue, b.Terminator.Callee)
			for _, op := range b.Operations {
				if op.Symbol != 0 {
					queue = append(queue, op.Symbol)
				}
			}
		}
	}
	verify := mir.Verify
	if storage {
		verify = mir.VerifyStorageTransfers
	}
	if len(live) == len(p.Functions) || len(verify(p)) != 0 {
		return p
	}
	q := p
	q.Functions = nil
	for _, f := range p.Functions {
		if live[f.Symbol] {
			q.Functions = append(q.Functions, f)
		}
	}
	if len(verify(q)) != 0 {
		return p
	}
	return q
}
