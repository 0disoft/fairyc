package languageserver

import (
	"bytes"
	"slices"

	"github.com/0disoft/fairyc/internal/repair"
)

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
		for _, fix := range repair.Candidates(module, d.Text, diag) {
			if budget == 0 {
				return actions, nil
			}
			if fix.At < 0 || fix.At > len(d.Text) || len(d.Text)+len(fix.Text) > s.documentByteLimit(d.URI) {
				continue
			}
			budget--
			candidate := slices.Concat(d.Text[:fix.At], []byte(fix.Text), d.Text[fix.At:])
			checked, err := s.probeDocuments(d, map[string][]byte{d.Path: candidate})
			if s.ctx != nil && s.ctx.Err() != nil {
				return nil, s.ctx.Err()
			}
			if err != nil || checked == nil || !semanticBaseline(checked, key, candidate) || !repair.Preserves(diagnostics, i, checked.result.Diagnostics, diag.Primary, fix) {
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
			action := codeAction{Title: fix.Title, Kind: "quickfix", Diagnostics: []lspDiagnostic{current[index]}}
			action.Edit.DocumentChanges = []documentEdit{{TextDocument: editableDocumentID{URI: d.URI, Version: new(d.Version)}, Edits: []textEdit{{Range: textRange(d.Text, fix.At, fix.At), NewText: fix.Text}}}}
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

func (s *server) verifyCompanions(d *document, a *analysis, key sourceKey, text []byte) (bool, error) {
	module := a.files[key].Module
	if module == nil {
		return false, nil
	}
	var companions []repair.Insertion
	size := len(text)
	for _, diag := range a.result.Diagnostics {
		fixes := repair.Candidates(module, text, diag)
		if len(fixes) != 1 || fixes[0].At < 0 || fixes[0].At > len(text) {
			return false, nil
		}
		size += len(fixes[0].Text)
		if size > s.documentByteLimit(d.URI) {
			return false, nil
		}
		companions = append(companions, fixes[0])
	}
	slices.SortFunc(companions, func(a, b repair.Insertion) int { return b.At - a.At })
	for i, fix := range companions {
		if i > 0 && companions[i-1].At == fix.At {
			return false, nil
		}
		text = slices.Concat(text[:fix.At], []byte(fix.Text), text[fix.At:])
	}
	probe, err := s.probeDocuments(d, map[string][]byte{d.Path: text})
	if s.ctx != nil && s.ctx.Err() != nil {
		return false, s.ctx.Err()
	}
	return err == nil && probe != nil && probe.clean && probe.result.verified, nil
}
