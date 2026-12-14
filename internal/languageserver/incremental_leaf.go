package languageserver

import (
	"bytes"
	"context"
	"slices"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/syntax"
)

// A closed scalar return expression cannot introduce references, loans,
// effects or specialization dependencies. Recheck its values, including
// overflow, before reusing the previous editor facts at identical spans.
func scalarLeaf(fn ast.Function) bool {
	if fn.Public || fn.Unsafe || fn.Owner != "" || fn.SourceGeneric || fn.LiftedClosure != nil ||
		len(fn.TypeParameters)+len(fn.Attributes)+len(fn.Parameters) != 0 || fn.Body == nil ||
		len(fn.Body.Statements) != 1 || fn.Body.Tail != nil || fn.Body.Statements[0].Kind != syntax.KindReturn {
		return false
	}
	switch fn.ResultType.Text {
	case "bool", "i32", "i64", "u32", "u8", "usize":
	default:
		return false
	}
	todo := []*ast.Expression{fn.Body.Statements[0].Expression}
	for len(todo) > 0 {
		e := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if e == nil || e.Block != nil {
			return false
		}
		switch e.Kind {
		case syntax.KindLiteral, syntax.KindBinary, syntax.KindGroup:
		default:
			return false
		}
		todo = append(todo, e.Children...)
	}
	return true
}

func (a *analysis) checkLeafEdit(ctx context.Context, previous *analysis, key sourceKey) bool {
	old, now := previous.files[key], a.files[key]
	if previous.result.RequiresGenericProvenance || len(old.Text) != len(now.Text) || len(now.Module.Imports)+len(now.Module.Resources)+len(now.Module.Constants)+len(now.Module.StaticAssertions)+len(now.Module.States) != 0 {
		return false
	}
	var changed []ast.Function
	for i, fn := range now.Module.Functions {
		before := old.Module.Functions[i]
		if fn.Body == nil {
			continue
		}
		span := fn.Body.Span
		if span != before.Body.Span {
			return false
		}
		if bytes.Equal(old.Text[span.StartByte:span.EndByte], now.Text[span.StartByte:span.EndByte]) {
			continue
		}
		if !scalarLeaf(before) || !scalarLeaf(fn) {
			return false
		}
		changed = append(changed, fn)
	}
	if len(changed) == 0 {
		return false
	}
	m := *now.Module
	m.Functions = changed
	m.Structs = nil
	m.Enums = nil
	m.ForeignFunctions = nil
	input := semantic.PackageInput{Files: []semantic.File{{Package: key.Package, Path: key.Path, Module: &m}}}
	result, err := compiler.CheckPackagesContext(ctx, input)
	if err != nil || !result.Verified || ctx.Err() != nil {
		return false
	}
	var expected []semantic.TypeFact
	for _, fact := range previous.result.Types {
		if spanSourceKey(fact.Expression) != key {
			continue
		}
		for _, fn := range changed {
			s := fn.Body.Span
			if fact.Expression.StartByte >= s.StartByte && fact.Expression.EndByte <= s.EndByte {
				expected = append(expected, fact)
				break
			}
		}
	}
	if !slices.Equal(expected, result.Semantic.Types) {
		return false
	}
	for k, file := range previous.files {
		if k != key {
			a.files[k] = file
		}
	}
	a.moduleGraph = previous.moduleGraph
	a.moduleFallback = ""
	a.leavesChecked = len(changed)
	return true
}
