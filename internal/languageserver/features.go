package languageserver

import (
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/lexer"
	"github.com/0disoft/fairyc/internal/syntax"
)

type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}
type Completion struct {
	Label  string `json:"label"`
	Kind   int    `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

func (s *server) definition(d *document, offset int) []Location {
	locations := []Location{}
	if d.View == nil {
		return locations
	}
	s.touchAnalysis(d.View)
	var scratch [8]int
	for _, index := range d.View.definitionCandidates(d.Path, offset, scratch[:0]) {
		r := d.View.result.resolutionAt(index)
		if target, ok := d.View.sourceLocation(r.Target.Declaration); ok {
			locations = append(locations, target)
		}
	}
	return locations
}
func identifierByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
func (s *server) completion(d *document, offset int) []Completion {
	out := []Completion{}
	if d.blocksCompletion(offset) {
		return out
	}
	start := offset
	for start > 0 && identifierByte(d.Text[start-1]) {
		start--
	}
	prefix := string(d.Text[start:offset])
	separatorEnd := d.beforeCompletionTrivia(start)
	dot := separatorEnd > 0 && d.Text[separatorEnd-1] == '.'
	if dot && d.View == nil {
		return s.memberCompletion(d, separatorEnd-1, prefix)
	}
	symbols := completionCandidates{}
	add := func(label string, kind int, detail string) {
		if strings.HasPrefix(label, prefix) {
			symbols.add(Completion{label, kind, detail})
		}
	}
	var v2 bool
	if d.View != nil {
		local, _ := d.View.completionLocal(d.Path)
		if local == nil && d.LastClean != nil {
			local, _ = d.LastClean.completionLocal(d.Path)
		}
		v2 = local != nil && local.V2
	}
	words, _ := lexer.EditorVocabulary()
	for _, word := range words {
		if v2 && syntax.RejectedV2Token(word) {
			continue
		}
		add(word, 14, "keyword")
	}
	for _, word := range []string{
		"void", "bool", "i8", "i16", "i32", "i64", "isize", "u8", "u16", "u32", "u64", "usize",
		"f32", "f64", "str", "CStr", "Region",
	} {
		add(word, 7, "built-in type")
	}
	view := d.View
	if view != nil {
		s.touchAnalysis(view)
		local, localKey := view.completionLocal(d.Path)
		if local == nil && d.LastClean != nil {
			local, localKey = d.LastClean.completionLocal(d.Path)
		}
		if dot || separatorEnd >= 2 && string(d.Text[separatorEnd-2:separatorEnd]) == "::" {
			// Qualified completion requires an exact source import alias.
			aliasEnd := separatorEnd - 2
			if dot {
				aliasEnd++
			}
			aliasEnd = d.beforeCompletionTrivia(aliasEnd)
			qualified := false
			aliasStart := aliasEnd
			for aliasStart > 0 && identifierByte(d.Text[aliasStart-1]) {
				aliasStart--
			}
			alias := string(d.Text[aliasStart:aliasEnd])
			symbols = completionCandidates{}
			if local != nil {
				for _, imported := range local.Imports {
					if imported.Alias == alias && (!dot || local.V2) {
						qualified = true
						provider, exact := view.imports[sourceKey{localKey.Package, imported.Path}]
						if exact {
							for _, module := range view.importedCompletionModules(sourceKey{provider, imported.Path}) {
								moduleSymbols(module, true, add)
							}
						}
					}
				}
			}
			if dot && !qualified {
				return s.memberCompletion(d, separatorEnd-1, prefix)
			}
		} else if local != nil {
			if local.V2 {
				for _, word := range []string{"parallel", "spawn", "edit", "view", "move", "export", "use", "try", "catch", "when", "fails", "drop", "fail", "from", "repeat", "self", "result", "option"} {
					detail := "language 22 keyword"
					if word == "parallel" || word == "spawn" {
						var targets []string
						for _, id := range backend.Targets() {
							if backend.Policy(backend.C, id, backend.Parallel).Available() {
								targets = append(targets, string(id))
							}
						}
						detail += " (scoped C jobs: " + strings.Join(targets, ", ") + ")"
					}
					add(word, 14, detail)
				}
			}
			moduleSymbols(local, false, add)
			for _, imported := range local.Imports {
				add(imported.Alias, 9, "module")
			}
			for _, fn := range local.Functions {
				if fn.Body != nil && fn.Body.Span.StartByte <= offset && offset <= fn.Body.Span.EndByte {
					for _, p := range fn.Parameters {
						add(p.Name, 6, "parameter")
					}
					blockSymbols(fn.Body, offset, add)
				}
			}
		}
	}
	return symbols.sorted()
}
func moduleSymbols(m *ast.Module, publicOnly bool, add func(string, int, string)) {
	for _, f := range m.Functions {
		if !publicOnly || f.Public {
			if f.Owner == "" {
				add(f.Name, 3, "function")
			}
		}
	}
	for _, f := range m.ForeignFunctions {
		if !publicOnly || f.Public {
			add(f.Name, 3, "foreign function")
		}
	}
	for _, t := range m.Structs {
		if !publicOnly || t.Public {
			add(t.Name, 22, "struct")
		}
	}
	for _, t := range m.Resources {
		if !publicOnly || t.Public {
			add(t.Name, 7, "resource")
		}
	}
	for _, t := range m.Enums {
		if !publicOnly || t.Public {
			add(t.Name, 13, "enum")
		}
	}
	for _, c := range m.Constants {
		if !publicOnly || c.Public {
			add(c.Name, 21, "constant")
		}
	}
}
func blockSymbols(b *ast.Block, pos int, add func(string, int, string)) {
	if b == nil || pos < b.Span.StartByte || pos > b.Span.EndByte {
		return
	}
	for _, stmt := range b.Statements {
		if stmt.Span.StartByte >= pos {
			break
		}
		if binding := stmt.Binding; binding != nil {
			if stmt.Span.EndByte <= pos {
				add(binding.Name, 6, "local")
			} else {
				expressionSymbols(binding.Expression, pos, add)
			}
		}
		if stmt.For != nil && stmt.For.Span.StartByte <= pos && pos <= stmt.For.Span.EndByte {
			if init := stmt.For.Initializer; init != nil && init.Binding != nil {
				add(init.Binding.Name, 6, "loop local")
			}
			blockSymbols(stmt.For.Body, pos, add)
		}
		if stmt.ByteFor != nil && stmt.ByteFor.Body != nil && stmt.ByteFor.Body.Span.StartByte <= pos && pos <= stmt.ByteFor.Body.Span.EndByte {
			add(stmt.ByteFor.Name, 6, "loop local")
			blockSymbols(stmt.ByteFor.Body, pos, add)
		}
		expressionSymbols(stmt.Expression, pos, add)
	}
	expressionSymbols(b.Tail, pos, add)
}
func expressionSymbols(e *ast.Expression, pos int, add func(string, int, string)) {
	if e == nil || pos < e.Span.StartByte || pos > e.Span.EndByte {
		return
	}
	blockSymbols(e.Block, pos, add)
	for _, child := range e.Children {
		expressionSymbols(child, pos, add)
	}
}
