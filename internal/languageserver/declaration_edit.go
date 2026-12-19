package languageserver

import (
	"crypto/sha256"
	"fmt"
	"reflect"

	"github.com/0disoft/fairyc/internal/ast"
)

// Source-level editor fingerprint, not a package ABI. Keep public bodies,
// attributes and coordinates because effects and navigation depend on them.
// More complex modules always invalidate callers.
func editorSurface(file sourceView) ([32]byte, bool) {
	m := file.Module
	if len(m.ForeignFunctions)+len(m.Resources)+len(m.Constants)+len(m.Enums)+len(m.States)+len(m.StaticAssertions) > 0 {
		return [32]byte{}, false
	}
	for _, s := range m.Structs {
		if s.Public {
			return [32]byte{}, false
		}
	}
	h := sha256.New()
	for _, f := range m.Functions {
		if !f.Public {
			continue
		}
		start, end := f.Span.StartByte, f.Span.EndByte
		for _, attr := range f.Attributes {
			start = min(start, attr.Span.StartByte)
		}
		if start < 0 || start >= end || end > len(file.Text) {
			return [32]byte{}, false
		}
		fmt.Fprintf(h, "%v/%d/%d/", f.NameSpan, start, end)
		h.Write(file.Text[start:end])
	}
	var sum [32]byte
	h.Sum(sum[:0])
	return sum, true
}

func editorDeclarationEdit(old, next sourceView) (local, ok bool) {
	a, b := old.Module, next.Module
	if a == nil || b == nil || a.Path != b.Path || a.V2 != b.V2 || !reflect.DeepEqual(a.Imports, b.Imports) {
		return false, false
	}
	// Template changes may remove the last global specialization requirement.
	names := func(m *ast.Module) ([]string, bool) {
		var public []string
		for _, f := range m.Functions {
			if len(f.TypeParameters) > 0 || f.SourceGeneric || f.LiftedClosure != nil {
				return nil, false
			}
			if f.Public {
				public = append(public, f.Name)
			}
		}
		for _, s := range m.Structs {
			if len(s.TypeParameters) > 0 {
				return nil, false
			}
		}
		for _, s := range m.Resources {
			if len(s.TypeParameters) > 0 {
				return nil, false
			}
		}
		return public, true
	}
	x, valid := names(a)
	y, alsoValid := names(b)
	if !valid || !alsoValid || !reflect.DeepEqual(x, y) {
		return false, false
	}
	before, first := editorSurface(old)
	after, second := editorSurface(next)
	return first && second && before == after, true
}
