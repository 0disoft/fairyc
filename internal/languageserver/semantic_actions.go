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
			if module.V2 {
				return []semanticInsertion{{at, "view ", "Pass a shared reference"}}
			}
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
						call := closer.Name + "(" + diag.DependentName + ");"
						if module.V2 {
							call = closer.Name + "(move " + diag.DependentName + ")"
							if sep == " " {
								sep = "\n"
							}
						}
						fixes = append(fixes, semanticInsertion{pos, call + sep, "Close " + diag.DependentName + " before " + diag.ResourceName})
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
	diagnostics := view.result.Diagnostics
	if module == nil || len(diagnostics) == 0 || len(diagnostics) > 4 || !semanticBaseline(view, key, d.Text) {
		return actions, nil
	}
	budget := 4
	for i, diag := range diagnostics {
		span := diag.Primary
		if span.EndByte < start || span.StartByte > end {
			continue
		}
		r := textRange(d.Text, span.StartByte, span.EndByte)
		matches := func(x lspDiagnostic) bool { return x.Code == diag.Code && x.Range == r }
		current := view.diagnostics[d.Path]
		index := slices.IndexFunc(current, matches)
		if index < 0 || len(requested.Diagnostics) > 0 && !slices.ContainsFunc(requested.Diagnostics, matches) {
			continue
		}
		for _, fix := range semanticInsertions(module, d.Text, diag) {
			if budget == 0 {
				return actions, nil
			}
			if fix.at < 0 || fix.at > len(d.Text) || len(d.Text)+len(fix.text) > s.documentByteLimit(d.URI) {
				continue
			}
			budget--
			candidate := slices.Concat(d.Text[:fix.at], []byte(fix.text), d.Text[fix.at:])
			checked, err := s.probeDocuments(d, map[string][]byte{d.Path: candidate})
			if s.ctx != nil && s.ctx.Err() != nil {
				return nil, s.ctx.Err()
			}
			if err != nil || checked == nil || !semanticBaseline(checked, key, candidate) || !preservesDiagnostics(diagnostics, i, checked.result.Diagnostics, key, fix) {
				continue
			}
			if len(diagnostics) == 1 {
				if !checked.clean || !checked.result.verified {
					continue
				}
			} else {
				// Type errors can suppress flow checking. Require a second, fully
				// verified probe with independent companions, never returned as edits.
				ok, err := s.verifyCompanions(d, checked, key, candidate)
				if err != nil {
					return nil, err
				}
				if !ok {
					continue
				}
			}
			action := codeAction{Title: fix.title, Kind: "quickfix", Diagnostics: []lspDiagnostic{current[index]}}
			action.Edit.DocumentChanges = []documentEdit{{TextDocument: editableDocumentID{URI: d.URI, Version: new(d.Version)}, Edits: []textEdit{{Range: textRange(d.Text, fix.at, fix.at), NewText: fix.text}}}}
			actions = append(actions, action)
			break
		}
	}
	return actions, nil
}

func semanticBaseline(a *analysis, key sourceKey, text []byte) bool {
	if a.repair != nil || a.budgetExceeded || a.unsynchronized || len(a.result.Unsupported) > 0 || !bytes.Equal(a.files[key].Text, text) {
		return false
	}
	count := 0
	for _, ds := range a.diagnostics {
		count += len(ds)
	}
	if count != len(a.result.Diagnostics) {
		return false
	}
	for _, diag := range a.result.Diagnostics {
		if spanSourceKey(diag.Primary) != key {
			return false
		}
	}
	return true
}

func preservesDiagnostics(before []semantic.Diagnostic, target int, after []semantic.Diagnostic, key sourceKey, fix semanticInsertion) bool {
	if len(before) != len(after)+1 {
		return false
	}
	shifted := func(at hir.Span) hir.Span {
		if spanSourceKey(at) == key {
			if at.StartByte >= fix.at {
				at.StartByte += len(fix.text)
			}
			if at.EndByte > fix.at {
				at.EndByte += len(fix.text)
			}
		}
		return at
	}
	j := 0
	for i, d := range before {
		if i == target {
			continue
		}
		got := after[j]
		j++
		if shifted(d.Primary) != got.Primary || d.Code != got.Code || d.ExpectedType != got.ExpectedType || d.ActualType != got.ActualType || d.ResourceName != got.ResourceName || d.DependentName != got.DependentName || !slices.Equal(d.MissingEffects, got.MissingEffects) || len(d.Related) != len(got.Related) {
			return false
		}
		for k, related := range d.Related {
			if related.Role != got.Related[k].Role || shifted(related.Span) != got.Related[k].Span {
				return false
			}
		}
	}
	return true
}

func (s *server) verifyCompanions(d *document, a *analysis, key sourceKey, text []byte) (bool, error) {
	module := a.files[key].Module
	if module == nil {
		return false, nil
	}
	var companions []semanticInsertion
	size := len(text)
	for _, diag := range a.result.Diagnostics {
		fixes := semanticInsertions(module, text, diag)
		if len(fixes) != 1 || fixes[0].at < 0 || fixes[0].at > len(text) {
			return false, nil
		}
		size += len(fixes[0].text)
		if size > s.documentByteLimit(d.URI) {
			return false, nil
		}
		companions = append(companions, fixes[0])
	}
	slices.SortFunc(companions, func(a, b semanticInsertion) int { return b.at - a.at })
	for i, fix := range companions {
		if i > 0 && companions[i-1].at == fix.at {
			return false, nil
		}
		text = slices.Concat(text[:fix.at], []byte(fix.text), text[fix.at:])
	}
	probe, err := s.probeDocuments(d, map[string][]byte{d.Path: text})
	if s.ctx != nil && s.ctx.Err() != nil {
		return false, s.ctx.Err()
	}
	return err == nil && probe != nil && probe.clean && probe.result.verified, nil
}
