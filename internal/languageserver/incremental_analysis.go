package languageserver

import (
	"bytes"
	"cmp"
	"context"
	"maps"
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func (a *analysis) checkEditedModules(ctx context.Context, prepared workspacecompiler.PreparedWorkspace, current *workspaceloader.FileSnapshot, previous *analysis) (editorSemanticFacts, bool) {
	a.moduleFallback = "snapshot_changed"
	if previous == nil || !previous.clean || !previous.result.verified || previous.root != a.root ||
		!previous.snapshot.SameEditorConfiguration(current) ||
		len(previous.files) != len(a.files) || !maps.Equal(previous.imports, a.imports) {
		return editorSemanticFacts{}, false
	}
	var edited []workspacecompiler.ModuleSource
	local := make(map[workspacecompiler.ModuleSource]bool)
	bodyOnly := true
	for key, file := range a.files {
		if ctx.Err() != nil {
			return editorSemanticFacts{}, false
		}
		old, found := previous.files[key]
		if !found || old.Path != file.Path || old.SDKURI != file.SDKURI {
			return editorSemanticFacts{}, false
		}
		if bytes.Equal(old.Text, file.Text) {
			continue
		}
		source := workspacecompiler.ModuleSource{Package: key.Package, Path: key.Path}
		if file.Path == "" {
			return editorSemanticFacts{}, false
		}
		if !functionBodiesOnlyEdit(old, file) {
			bodyOnly = false
			private, ok := editorDeclarationEdit(old, file)
			if !ok {
				a.moduleFallback = "declaration_changed"
				return editorSemanticFacts{}, false
			}
			local[source] = private
		}
		edited = append(edited, source)
	}
	if len(edited) == 0 {
		a.moduleFallback = "unchanged"
		return editorSemanticFacts{}, false
	}
	if bodyOnly && len(edited) == 1 && a.checkLeafEdit(ctx, previous, sourceKey{edited[0].Package, edited[0].Path}) {
		// analyzeDocument appends selector resolutions during publication.
		facts := previous.result
		if n := len(facts.SelectorResolutions); n > 0 {
			facts.Resolutions = facts.Resolutions[:len(facts.Resolutions)-n]
		}
		return facts, true
	}
	result, affected, graph, err := prepared.CheckEditorModulesContext(ctx, edited, local, previous.moduleGraph)
	if err != nil || len(affected) == 0 || ctx.Err() != nil {
		a.moduleFallback = "full_check_required"
		if err != nil || ctx.Err() != nil {
			a.moduleFallback = "subset_error"
		}
		return editorSemanticFacts{}, false
	}
	a.moduleFallback = ""
	a.moduleGraph = graph
	replaced := make(map[sourceKey]bool, len(affected))
	ordered := make([]sourceKey, 0, len(affected))
	for _, source := range affected {
		key := sourceKey{source.Package, source.Path}
		replaced[key] = true
		ordered = append(ordered, key)
	}
	slices.SortFunc(ordered, compareSourceKey)
	// Semantic preparation also updates some AST nodes used by navigation.
	// Preserve the checked trees for sources whose semantic facts are reused.
	for key, file := range a.files {
		if !replaced[key] {
			file.Module = previous.files[key].Module
			a.files[key] = file
		}
	}
	fresh := projectEditorFacts(result)
	old := previous.result
	// Published resolutions have the selector facts appended. Merge each
	// category on its own so cursor tie-breaking keeps the original order.
	paths := old.Resolutions[:len(old.Resolutions)-len(old.SelectorResolutions)]
	return editorSemanticFacts{
		verified: true,
		// An eligible edit cannot remove generic declarations in reused files.
		RequiresGenericProvenance: old.RequiresGenericProvenance || fresh.RequiresGenericProvenance,
		Resolutions:               replaceEditorFileFacts(paths, fresh.Resolutions, ordered, resolutionSource),
		SelectorResolutions:       replaceEditorFileFacts(old.SelectorResolutions, fresh.SelectorResolutions, ordered, resolutionSource),
		ffiPaths:                  replaceEditorFileFacts(old.ffiPaths, fresh.ffiPaths, ordered, func(p semantic.FFIPath) sourceKey { return spanSourceKey(p.At) }),
		ownership:                 replaceEditorFileFacts(old.ownership, fresh.ownership, ordered, func(f semantic.OwnershipUse) sourceKey { return spanSourceKey(f.At) }),
		Types: replaceEditorFileFacts(old.Types, fresh.Types, ordered, func(fact semantic.TypeFact) sourceKey {
			return spanSourceKey(fact.Expression)
		}),
		members: replaceEditorFileFacts(old.members, fresh.members, ordered, func(member editorMember) sourceKey {
			return member.source
		}),
	}, true
}

// Compare every region outside function bodies byte for byte. Edits
// can move later declarations without changing their names, types, or effects.
func functionBodiesOnlyEdit(old, current sourceView) bool {
	if old.Module == nil || current.Module == nil ||
		len(old.Module.Functions) != len(current.Module.Functions) {
		return false
	}
	oldEnd, newEnd := 0, 0
	for i, fn := range old.Module.Functions {
		next := current.Module.Functions[i]
		if (fn.Body == nil) != (next.Body == nil) {
			return false
		}
		if fn.Body == nil {
			continue
		}
		before, after := fn.Body.Span, next.Body.Span
		if before.StartByte < oldEnd || before.StartByte >= before.EndByte || before.EndByte > len(old.Text) ||
			after.StartByte < newEnd || after.StartByte >= after.EndByte || after.EndByte > len(current.Text) ||
			!bytes.Equal(old.Text[oldEnd:before.StartByte], current.Text[newEnd:after.StartByte]) {
			return false
		}
		oldEnd, newEnd = before.EndByte, after.EndByte
	}
	return oldEnd != 0 && bytes.Equal(old.Text[oldEnd:], current.Text[newEnd:])
}

func resolutionSource(resolution semantic.Resolution) sourceKey { return spanSourceKey(resolution.Use) }

func spanSourceKey(span hir.Span) sourceKey {
	pkg, path := span.SourceFile()
	return sourceKey{pkg, path}
}

func compareSourceKey(left, right sourceKey) int {
	if order := cmp.Compare(left.Package, right.Package); order != 0 {
		return order
	}
	return cmp.Compare(left.Path, right.Path)
}

func replaceEditorFileFacts[T any](previous, fresh []T, affected []sourceKey, keyOf func(T) sourceKey) []T {
	compare := func(value T, source sourceKey) int { return compareSourceKey(keyOf(value), source) }
	segment := func(values []T, source sourceKey) (start, end int) {
		start, _ = slices.BinarySearchFunc(values, source, compare)
		for end = start; end < len(values) && compare(values[end], source) == 0; end++ {
		}
		return start, end
	}
	var merged []T
	for _, source := range affected {
		start, end := segment(previous, source)
		newStart, newEnd := segment(fresh, source)
		if start != end || newStart != newEnd {
			if merged == nil {
				merged = make([]T, 0, len(previous)-(end-start)+(newEnd-newStart))
			}
			merged = append(merged, previous[:start]...)
			merged = append(merged, fresh[newStart:newEnd]...)
			previous, fresh = previous[end:], fresh[newEnd:]
		}
	}
	if merged == nil {
		return previous
	}
	merged = append(merged, previous...)
	if len(merged) == 0 {
		return nil
	}
	return merged
}
