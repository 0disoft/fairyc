package languageserver

import (
	"sort"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

type hoverResult struct {
	Contents hoverContents `json:"contents"`
	Range    Range         `json:"range"`
}

type hoverContents struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

const maxHoverBytes = 4096

func (s *server) hover(d *document, offset int) *hoverResult {
	view := d.View
	if view == nil {
		return nil
	}
	s.touchAnalysis(view)
	fact, detail := view.ownershipAt(d.Path, offset)
	_, source := view.completionLocal(d.Path)
	if view.clean {
		if span, review := view.callerReviewAt(source, d.Text, offset); review != "" {
			if detail == "" {
				fact = span
			} else {
				detail += "\n"
			}
			detail += review
		}
	}
	for _, p := range view.result.ffiPaths {
		for _, step := range p.Steps {
			if spanSourceKey(step.At) == source && step.At.StartByte <= offset && offset < step.At.EndByte {
				if detail == "" {
					fact = step.At
				} else {
					detail += "\n"
				}
				detail += "FFI " + p.Name + " (" + p.Status + "): " + step.Kind
				break
			}
		}
	}
	if !view.clean {
		return newHover(d, fact.StartByte, fact.EndByte, detail)
	}
	var scratch [8]int
	var selected *semantic.Resolution
	for _, index := range view.definitionCandidates(d.Path, offset, scratch[:0]) {
		resolution := view.result.resolutionAt(index)
		if selected != nil && selected.Target != resolution.Target {
			return nil
		}
		selected = &resolution
	}
	if selected != nil {
		target := selected.Target
		text := target.Kind + " " + target.Name
		if signature := view.hoverSignature(target.Declaration); signature != "" {
			text = signature
		} else if typ := view.hoverType(selected.Use); typ != "" {
			text += ": " + typ
		}
		if detail != "" {
			text += "\n" + detail
		}
		return newHover(d, selected.Use.StartByte, selected.Use.EndByte, text)
	}
	if detail != "" {
		return newHover(d, fact.StartByte, fact.EndByte, detail)
	}
	module, key := view.completionLocal(d.Path)
	if module == nil {
		return nil
	}
	for _, fn := range module.Functions {
		if fn.NameSpan.StartByte <= offset && offset < fn.NameSpan.EndByte {
			span := hir.Span{Package: key.Package, Source: key.Path, StartByte: fn.NameSpan.StartByte, EndByte: fn.NameSpan.EndByte}
			return newHover(d, span.StartByte, span.EndByte, view.hoverSignature(span))
		}
	}
	for _, fn := range module.ForeignFunctions {
		if fn.NameSpan.StartByte <= offset && offset < fn.NameSpan.EndByte {
			span := hir.Span{Package: key.Package, Source: key.Path, StartByte: fn.NameSpan.StartByte, EndByte: fn.NameSpan.EndByte}
			return newHover(d, span.StartByte, span.EndByte, view.hoverSignature(span))
		}
	}
	return nil
}

func newHover(d *document, start, end int, value string) *hoverResult {
	if value == "" || len(value) > maxHoverBytes || start < 0 || end <= start || end > len(d.Text) {
		return nil
	}
	return &hoverResult{hoverContents{"plaintext", value}, d.View.sourceRange(d.Path, d.Text, start, end)}
}

func (a *analysis) hoverSignature(declaration hir.Span) string {
	file, ok := a.file(declaration)
	if !ok || file.Module == nil {
		return ""
	}
	signature := func(start, end int) string {
		if start < 0 || end <= start || end > len(file.Text) || end-start > maxHoverBytes {
			return ""
		}
		return strings.TrimSpace(string(file.Text[start:end]))
	}
	for _, fn := range file.Module.Functions {
		if fn.NameSpan.StartByte == declaration.StartByte && fn.NameSpan.EndByte == declaration.EndByte && fn.Body != nil {
			return signature(fn.Span.StartByte, fn.Body.Span.StartByte)
		}
	}
	for _, fn := range file.Module.ForeignFunctions {
		if fn.NameSpan.StartByte == declaration.StartByte && fn.NameSpan.EndByte == declaration.EndByte {
			return signature(fn.Span.StartByte, fn.Span.EndByte)
		}
	}
	return ""
}

func (a *analysis) hoverType(use hir.Span) string {
	// Semantic facts retain package, source and byte order after file replacement.
	facts := a.result.Types
	first := sort.Search(len(facts), func(i int) bool {
		at := facts[i].Expression
		if at.Package != use.Package {
			return at.Package > use.Package
		}
		if at.Source != use.Source {
			return at.Source > use.Source
		}
		if at.StartByte != use.StartByte {
			return at.StartByte > use.StartByte
		}
		return at.EndByte >= use.EndByte
	})
	typ := hir.TypeInvalid
	for _, fact := range facts[first:] {
		if fact.Expression != use {
			break
		}
		if fact.CanonicalType == hir.TypeInvalid {
			continue
		}
		if typ != hir.TypeInvalid && typ != fact.CanonicalType {
			return ""
		}
		typ = fact.CanonicalType
	}
	if typ == hir.TypeInvalid {
		return ""
	}
	return typ.String()
}

func (a *analysis) ownershipAt(path string, offset int) (hir.Span, string) {
	facts := a.result.ownership
	if len(facts) == 0 {
		return hir.Span{}, ""
	}
	_, key := a.completionLocal(path)
	i := sort.Search(len(facts), func(i int) bool {
		at := facts[i].At
		n := compareSourceKey(spanSourceKey(at), key)
		return n > 0 || n == 0 && at.StartByte > offset
	}) - 1
	if i < 0 {
		return hir.Span{}, ""
	}
	f := facts[i]
	if spanSourceKey(f.At) != key || offset >= f.At.EndByte {
		return hir.Span{}, ""
	}
	for j := i - 1; j >= 0 && facts[j].At == f.At; j-- {
		if !facts[j].SameEvent(f) {
			return hir.Span{}, ""
		}
	}
	if f.Action == "cleanup edge" {
		return hir.Span{}, ""
	}
	if f.State == "" {
		return f.At, f.Action
	}
	// Ownership events are local to a binding's source file. The hit at
	// i splits the ordered facts into two monotonic boundary searches.
	first := sort.Search(i, func(j int) bool { return spanSourceKey(facts[j].At) == key })
	end := i + sort.Search(len(facts)-i, func(j int) bool { return spanSourceKey(facts[i+j].At) != key })
	trace := semantic.OwnershipTrace(a.files[key].Text, facts[first:end], f.Declaration, 16)
	text := "Ownership: " + f.Name + " " + string(f.State)
	if !a.clean {
		for _, diag := range a.result.Diagnostics {
			if diag.Code == "E1110" && diag.Primary == f.At {
				return f.At, text + " | blocked by " + diag.DependentName + trace
			}
		}
	}
	if f.Branch != "" {
		text += " | path " + f.Branch
	}
	if f.Parent != "" {
		text += " | depends on " + f.Parent
		for i, edge := range semantic.BranchOwnerGraph(facts[first:end], []*semantic.OwnershipUse{&f}, f.Branch) {
			if i >= 16 {
				break
			}
			if edge.ChildByte != f.Declaration.StartByte {
				trace += "\n" + edge.Child + " -> " + edge.Owner
			}
		}
	}
	if f.Action != "" {
		text += " | " + f.Action
	}
	return f.At, text + trace + semantic.OwnerLocations(a.files[key].Text, f)
}

// Keep a call's review off its arguments, especially nested calls.
func (a *analysis) callerReviewAt(key sourceKey, text []byte, offset int) (hir.Span, string) {
	for span, v := range a.callerReviews {
		if spanSourceKey(span) != key || span.StartByte < 0 || span.EndByte > len(text) || offset < span.StartByte || offset >= span.EndByte {
			continue
		}
		if pos := strings.IndexByte(string(text[span.StartByte:span.EndByte]), '('); pos > 0 {
			span.EndByte = span.StartByte + pos
		}
		if offset >= span.EndByte {
			continue
		}
		detail := "Ownership review [" + v.Status + "] " + v.Path + ": " + v.Reason
		if v.Before != "" || v.After != "" {
			detail += "\nBefore: " + v.Before + "\nAfter: " + v.After
		}
		return span, detail
	}
	return hir.Span{}, ""
}
