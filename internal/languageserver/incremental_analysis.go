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

func (a *analysis) checkEditedModule(ctx context.Context, prepared workspacecompiler.PreparedWorkspace, current *workspaceloader.FileSnapshot, previous *analysis) (editorSemanticFacts, bool) {
	if previous == nil || !previous.clean || !previous.result.verified || previous.result.RequiresGenericProvenance || previous.root != a.root ||
		!previous.snapshot.SameEditorConfiguration(current) ||
		len(previous.files) != len(a.files) || !maps.Equal(previous.imports, a.imports) {
		return editorSemanticFacts{}, false
	}
	var edited sourceKey
	changed := false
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
		if changed || file.Path == "" || !singleFunctionBodyEdit(old, file) {
			return editorSemanticFacts{}, false
		}
		changed, edited = true, key
	}
	if !changed {
		return editorSemanticFacts{}, false
	}
	result, usable, err := prepared.CheckEditorModuleContext(ctx, edited.Package, edited.Path)
	if err != nil || !usable || ctx.Err() != nil {
		return editorSemanticFacts{}, false
	}
	// Semantic preparation also updates some AST nodes used by navigation.
	// Preserve the already checked trees from the unchanged source views.
	for key, file := range a.files {
		if key != edited {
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
		verified:            true,
		Resolutions:         replaceEditorFileFacts(paths, fresh.Resolutions, edited, resolutionSource),
		SelectorResolutions: replaceEditorFileFacts(old.SelectorResolutions, fresh.SelectorResolutions, edited, resolutionSource),
		Types: replaceEditorFileFacts(old.Types, fresh.Types, edited, func(fact semantic.TypeFact) sourceKey {
			return spanSourceKey(fact.Expression)
		}),
		members: replaceEditorFileFacts(old.members, fresh.members, edited, func(member editorMember) sourceKey {
			return member.source
		}),
	}, true
}

func singleFunctionBodyEdit(old, current sourceView) bool {
	if old.Module == nil || current.Module == nil ||
		len(old.Module.Functions) != len(current.Module.Functions) {
		return false
	}
	start := 0
	for start < min(len(old.Text), len(current.Text)) && old.Text[start] == current.Text[start] {
		start++
	}
	for i, fn := range old.Module.Functions {
		next := current.Module.Functions[i]
		if fn.Body == nil || next.Body == nil {
			continue
		}
		before, after := fn.Body.Span, next.Body.Span
		if before.StartByte == after.StartByte && before.StartByte <= start &&
			start < before.EndByte && start < after.EndByte {
			return bytes.Equal(old.Text[before.EndByte:], current.Text[after.EndByte:])
		}
	}
	return false
}

func resolutionSource(resolution semantic.Resolution) sourceKey { return spanSourceKey(resolution.Use) }

func spanSourceKey(span hir.Span) sourceKey {
	pkg, path := span.SourceFile()
	return sourceKey{pkg, path}
}

func replaceEditorFileFacts[T any](previous, fresh []T, edited sourceKey, keyOf func(T) sourceKey) []T {
	compare := func(value T) int {
		key := keyOf(value)
		if order := cmp.Compare(key.Package, edited.Package); order != 0 {
			return order
		}
		return cmp.Compare(key.Path, edited.Path)
	}
	segment := func(values []T) (start, end int) {
		start, _ = slices.BinarySearchFunc(values, edited, func(value T, _ sourceKey) int {
			return compare(value)
		})
		for end = start; end < len(values) && compare(values[end]) == 0; end++ {
		}
		return start, end
	}
	start, end := segment(previous)
	newStart, newEnd := segment(fresh)
	return slices.Concat(previous[:start], fresh[newStart:newEnd], previous[end:])
}
