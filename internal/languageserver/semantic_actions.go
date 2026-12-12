package languageserver

import (
	"bytes"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/syntax"
)

type semanticInsertion struct {
	at          int
	text, title string
}

func semanticInsertions(module *ast.Module, text []byte, diag semantic.Diagnostic) []semanticInsertion {
	at := diag.Primary.StartByte
	if diag.Code == "E1006" {
		if elem, mut, ok := hir.BorrowElement(diag.ExpectedType); ok && !mut && elem == diag.ActualType {
			return []semanticInsertion{{at, "ref ", "Pass a shared reference"}}
		}
		return nil
	}
	for _, fn := range module.Functions {
		if fn.Body == nil || at < fn.Body.Span.StartByte || at >= fn.Body.Span.EndByte {
			continue
		}
		switch diag.Code {
		case "E7102":
			if len(diag.MissingEffects) == 0 {
				return nil
			}
			var names []string
			for _, effect := range diag.MissingEffects {
				names = append(names, string(effect))
			}
			effects := strings.Join(names, ", ")
			title := "Declare required effects (" + effects + ")"
			for _, attr := range fn.Attributes {
				if attr.Name == "effects" && len(attr.Arguments) > 0 {
					return []semanticInsertion{{attr.Arguments[len(attr.Arguments)-1].Span.EndByte, ", " + effects, title}}
				}
			}
			return []semanticInsertion{{fn.Span.StartByte, "@effects(" + effects + ") ", title}}
		case "E1110":
			// Only offer an explicit close before a standalone parent-consuming call.
			for _, st := range fn.Body.Statements {
				if st.Kind != syntax.KindExprStmt || st.Expression == nil || st.Expression.Kind != syntax.KindCall || st.Span.StartByte > at || at >= st.Span.EndByte {
					continue
				}
				var fixes []semanticInsertion
				for _, closer := range module.Functions {
					for _, attr := range closer.Attributes {
						if attr.Name != "closes" || closer.Owner != "" {
							continue
						}
						pos := st.Span.StartByte
						indent := text[bytes.LastIndexByte(text[:pos], '\n')+1 : pos]
						sep := " "
						if len(bytes.TrimSpace(indent)) == 0 {
							sep = "\n" + string(indent)
						}
						fixes = append(fixes, semanticInsertion{pos, closer.Name + "(" + diag.DependentName + ");" + sep, "Close " + diag.DependentName + " before " + diag.ResourceName})
						if len(fixes) >= 4 {
							return fixes
						}
					}
				}
				return fixes
			}
		}
	}
	return nil
}

func (s *server) semanticActions(d *document, start, end int, requested codeActionContext) ([]codeAction, error) {
	actions := []codeAction{}
	view := d.View
	module, key := view.completionLocal(d.Path)
	if module == nil || len(view.result.Diagnostics) != 1 {
		return actions, nil
	}
	diag := view.result.Diagnostics[0]
	span := diag.Primary
	if spanSourceKey(span) != key || span.EndByte < start || span.StartByte > end {
		return actions, nil
	}
	r := textRange(d.Text, span.StartByte, span.EndByte)
	matches := func(x lspDiagnostic) bool { return x.Code == diag.Code && x.Range == r }
	current := view.diagnostics[d.Path]
	if len(current) != 1 || !matches(current[0]) || len(requested.Diagnostics) > 0 && !slices.ContainsFunc(requested.Diagnostics, matches) {
		return actions, nil
	}
	for _, fix := range semanticInsertions(module, d.Text, diag) {
		if fix.at < 0 || fix.at > len(d.Text) || len(d.Text)+len(fix.text) > s.documentByteLimit(d.URI) {
			continue
		}
		candidate := slices.Concat(d.Text[:fix.at], []byte(fix.text), d.Text[fix.at:])
		checked, err := s.probeDocuments(d, map[string][]byte{d.Path: candidate})
		if s.ctx != nil && s.ctx.Err() != nil {
			return nil, s.ctx.Err()
		}
		if err != nil || checked == nil || !checked.clean || !checked.result.verified {
			continue
		}
		action := codeAction{Title: fix.title, Kind: "quickfix", Diagnostics: current}
		action.Edit.DocumentChanges = []documentEdit{{TextDocument: editableDocumentID{URI: d.URI, Version: new(d.Version)}, Edits: []textEdit{{Range: textRange(d.Text, fix.at, fix.at), NewText: fix.text}}}}
		actions = append(actions, action)
		break
	}
	return actions, nil
}
