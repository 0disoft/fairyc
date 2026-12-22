// Package repair generates source edits shared by interactive and batch clients.
package repair

import (
	"bytes"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/syntax"
)

type Insertion struct {
	At          int
	Text, Title string
}

func Candidates(module *ast.Module, text []byte, diag semantic.Diagnostic) []Insertion {
	at := diag.Primary.StartByte
	if diag.Code == "E1006" {
		if elem, mut, ok := hir.BorrowElement(diag.ExpectedType); ok && !mut && elem == diag.ActualType {
			if module.V2 {
				return []Insertion{{at, "view ", "Pass a shared reference"}}
			}
			return []Insertion{{at, "ref ", "Pass a shared reference"}}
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
					return []Insertion{{attr.Arguments[len(attr.Arguments)-1].Span.EndByte, ", " + effects, title}}
				}
			}
			return []Insertion{{fn.Span.StartByte, "@effects(" + effects + ") ", title}}
		case "E1110":
			// Only offer an explicit close before a standalone parent-consuming call.
			for _, st := range fn.Body.Statements {
				if st.Kind != syntax.KindExprStmt || st.Expression == nil || st.Expression.Kind != syntax.KindCall || st.Span.StartByte > at || at >= st.Span.EndByte {
					continue
				}
				var fixes []Insertion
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
						fixes = append(fixes, Insertion{pos, call + sep, "Close " + diag.DependentName + " before " + diag.ResourceName})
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

func Preserves(before []semantic.Diagnostic, target int, after []semantic.Diagnostic, file hir.Span, fix Insertion) bool {
	if len(before) != len(after)+1 {
		return false
	}
	shifted := func(at hir.Span) hir.Span {
		if at.Package == file.Package && at.Source == file.Source {
			if at.StartByte >= fix.At {
				at.StartByte += len(fix.Text)
			}
			if at.EndByte > fix.At {
				at.EndByte += len(fix.Text)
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
		if shifted(d.Primary) != got.Primary || d.Code != got.Code || d.ExecutionViolation != got.ExecutionViolation || d.ExpectedType != got.ExpectedType || d.ActualType != got.ActualType || d.ResourceName != got.ResourceName || d.DependentName != got.DependentName || !slices.Equal(d.MissingEffects, got.MissingEffects) || len(d.Related) != len(got.Related) {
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
