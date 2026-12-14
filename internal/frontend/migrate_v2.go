package frontend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/lexer"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/syntax"
)

// MigrateV2 edits only clean syntax. Reject conversions that cannot be shown
// to preserve the executable tree, including changes in expression grouping.
func MigrateV2(file source.File) ([]byte, error) {
	parsed, err := AnalyzeSyntax(file, source.DefaultLimits())
	if err != nil || parsed.AST == nil || parsed.Tree.V2 {
		return nil, fmt.Errorf("expected valid language 21 source")
	}
	tree := parsed.Tree
	tokens := tree.Tokens
	text := make([]string, len(tokens))
	names := map[int]int{}
	for i, t := range tokens {
		names[t.Span.StartByte] = i
		text[i] = t.Text(file.Bytes)
		switch text[i] {
		case ";":
			text[i] = ""
		case "::":
			text[i] = "."
		case "pub":
			text[i] = "export"
		case "import":
			text[i] = "use"
		case "cleanup":
			text[i] = "drop"
		case "this":
			text[i] = "self"
		case "while":
			text[i] = "for"
		case "ref":
			text[i] = "view"
		case "mut":
			text[i] = ""
		}
	}
	clearTokens := func(start, end int) error {
		for i := start; i < end; i++ {
			if tokens[i].Kind == lexer.Trivia && tokens[i].Trivia != lexer.TriviaWhitespace {
				return fmt.Errorf("manual migration required for embedded comment")
			}
			text[i] = ""
		}
		return nil
	}
	for _, n := range tree.Nodes {
		switch n.Kind {
		case syntax.KindModule:
			if err := clearTokens(n.TokenStart, n.TokenEnd); err != nil {
				return nil, err
			}
		case syntax.KindFunction, syntax.KindForeign:
			fn := n.TokenStart
			for fn < n.TokenEnd && text[fn] != "fn" {
				fn++
			}
			if fn == n.TokenEnd {
				return nil, fmt.Errorf("missing function name")
			}
			var result string
			for _, id := range n.Children {
				child := tree.Nodes[id]
				if child.Kind == syntax.KindType {
					result = typeV2(tree, child)
				}
			}
			name := names[n.NameSpan.StartByte]
			if err := clearTokens(fn, name); err != nil {
				return nil, err
			}
			if n.Kind == syntax.KindForeign {
				for i := n.TokenStart; i < fn; i++ {
					if text[i] == "unsafe" {
						if err := clearTokens(i, fn); err != nil {
							return nil, err
						}
						text[fn] = "extern C "
						break
					}
				}
			}
			if result != "void" {
				end := name
				for end < n.TokenEnd && text[end] != ")" {
					end++
				}
				if end == n.TokenEnd {
					return nil, fmt.Errorf("unsupported signature")
				}
				text[end] += " -> " + result
			}
		case syntax.KindBinding, syntax.KindParameter, syntax.KindField, syntax.KindConst:
			if len(n.Children) == 0 {
				continue
			}
			name, found := names[n.NameSpan.StartByte]
			if !found {
				return nil, fmt.Errorf("missing name position")
			}
			if n.Kind == syntax.KindField && text[n.TokenStart] == "." {
				text[n.TokenStart] = ""
				for i := name + 1; i < n.TokenEnd; i++ {
					if text[i] == "=" {
						text[i] = ":"
						break
					}
				}
				continue
			}
			start := n.TokenStart
			if n.Kind == syntax.KindBinding {
				if n.Cooked == "var" {
					start++
				}
			} else if n.Kind == syntax.KindConst || text[start] == "export" {
				start++
			}
			typ := ""
			for _, id := range n.Children {
				child := tree.Nodes[id]
				if child.Kind == syntax.KindType {
					typ = typeV2(tree, child)
				}
			}
			if err := clearTokens(start, name); err != nil {
				return nil, err
			}
			if start != n.TokenStart {
				text[name] = " " + text[name]
			}
			if typ == "" && n.Kind == syntax.KindBinding {
				for i := name + 1; i < n.TokenEnd; i++ {
					if text[i] == "=" {
						text[i] = ":="
						break
					}
				}
			} else {
				text[name] += ": " + typ
			}
		case syntax.KindPrefix:
			if n.Text == "&mut" {
				text[n.TokenStart] = "edit"
			}
		case syntax.KindArray:
			if n.Text == "repeat" && len(n.Children) == 2 {
				for i := tree.Nodes[n.Children[0]].TokenEnd; i < tree.Nodes[n.Children[1]].TokenStart; i++ {
					if tokens[i].Text(file.Bytes) == ";" {
						text[i] = " repeat "
					}
				}
			}
		case syntax.KindCast:
			if len(n.Children) == 2 {
				typ := tree.Nodes[n.Children[1]]
				formatted := typeV2(tree, typ)
				if err := clearTokens(typ.TokenStart, typ.TokenEnd); err != nil {
					return nil, err
				}
				text[typ.TokenStart] = formatted
			}
		case syntax.KindFor, syntax.KindByteFor, syntax.KindTypeParameters, syntax.KindSpecialize, syntax.KindPropagate:
			return nil, fmt.Errorf("manual migration required for %s at byte %d", n.Kind, n.Span.StartByte)
		}
	}
	data := []byte(strings.TrimLeft(strings.Join(text, ""), "\r\n"))
	after, err := AnalyzeSyntax(source.NewFile(file.RelativePath, data), source.DefaultLimits())
	if err != nil || after.AST == nil || !after.Tree.V2 || !sameProgram(tree, after.Tree) {
		return nil, fmt.Errorf("manual migration required: normalized syntax differs")
	}
	return data, nil
}

func typeV2(t *syntax.Tree, n syntax.Node) string {
	if len(n.Children) == 0 {
		return ""
	}
	first := t.Nodes[n.Children[0]]
	switch syntax.TypeForm(n.Cooked) {
	case syntax.TypeFormReference:
		return "view " + typeV2(t, first)
	case syntax.TypeFormReferenceMut:
		return "edit " + typeV2(t, first)
	case syntax.TypeFormPointer:
		return "*const " + typeV2(t, first)
	case syntax.TypeFormPointerMut:
		return "*" + typeV2(t, first)
	case syntax.TypeFormSlice:
		return "[]" + typeV2(t, first)
	case syntax.TypeFormArray:
		return "[" + t.Nodes[n.Children[1]].Text + "]" + typeV2(t, first)
	case syntax.TypeFormNamed:
		name := strings.ReplaceAll(first.Text, "::", ".")
		if len(n.Children) == 1 {
			return name
		}
		args := []string{}
		for _, id := range n.Children[1:] {
			args = append(args, typeV2(t, t.Nodes[id]))
		}
		if name == "Result" || name == "Option" {
			name = strings.ToLower(name)
		}
		return name + "[" + strings.Join(args, ", ") + "]"
	}
	return ""
}

func sameProgram(a, b *syntax.Tree) bool {
	pending := [][2]syntax.NodeID{{a.Root, b.Root}}
	for len(pending) > 0 {
		pair := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		x, y := a.Nodes[pair[0]], b.Nodes[pair[1]]
		if x.Kind != y.Kind || x.Cooked != y.Cooked || (x.Kind != syntax.KindType && x.Text != y.Text) {
			return false
		}
		if x.Kind == syntax.KindModule {
			continue
		}
		if len(x.Children) != len(y.Children) {
			return false
		}
		for i, id := range x.Children {
			pending = append(pending, [2]syntax.NodeID{id, y.Children[i]})
		}
	}
	return true
}
