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
	return MigrateV2WithMoves(file, nil)
}

// MigrateV2WithMoves accepts exact start/end byte pairs from verified MIR.
// Only single named operands may receive an explicit transfer marker.
func MigrateV2WithMoves(file source.File, moves map[int]int) ([]byte, error) {
	return MigrateV2Mapped(file, moves, nil)
}

// MigrateV2Mapped records the original one-based line for each emitted line.
// Entries identify the first non-whitespace token, with zero for blank lines.
func MigrateV2Mapped(file source.File, moves map[int]int, lines *[]int) ([]byte, error) {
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
			for j := i + 1; j < len(tokens); j++ {
				token := tokens[j]
				if token.Kind == lexer.Trivia {
					if strings.Contains(token.Text(file.Bytes), "\n") || token.Trivia != lexer.TriviaWhitespace {
						break
					}
					continue
				}
				if token.Kind != lexer.EOF && token.Text(file.Bytes) != "}" {
					text[i] = "\n"
				}
				break
			}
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
	renamePrefixLocals(tree, text, names)
	clearTokens := func(start, end int) error {
		for i := start; i < end; i++ {
			if tokens[i].Kind == lexer.Trivia && tokens[i].Trivia != lexer.TriviaWhitespace {
				return fmt.Errorf("manual migration required for embedded comment")
			}
			text[i] = ""
		}
		return nil
	}
	propagating := map[syntax.NodeID]bool{}
	for _, n := range tree.Nodes {
		if len(n.Children) == 0 {
			continue
		}
		last := n.Children[len(n.Children)-1]
		switch n.Kind {
		case syntax.KindBinding, syntax.KindExprStmt, syntax.KindDiscard, syntax.KindAssignment, syntax.KindTail, syntax.KindPrefix:
			propagating[last] = true
		case syntax.KindBinary, syntax.KindCall:
			for _, id := range n.Children {
				propagating[id] = true
			}
		case syntax.KindBlock:
			// Removing a trailing semicolon must not turn a call into the value of the block.
			stmt := &tree.Nodes[last]
			if stmt.Kind == syntax.KindExprStmt && len(stmt.Children) == 1 && tree.Nodes[stmt.Children[0]].Kind == syntax.KindCall {
				text[stmt.TokenStart] = "discard " + text[stmt.TokenStart]
				stmt.Kind = syntax.KindDiscard
			}
		}
	}
	for index, n := range tree.Nodes {
		switch n.Kind {
		case syntax.KindPath:
			if end, ok := moves[n.Span.StartByte]; ok && n.Span.EndByte == end && n.TokenEnd == n.TokenStart+1 && tokens[n.TokenStart].Kind == lexer.Identifier {
				text[n.TokenStart] = "move " + text[n.TokenStart]
				tree.Nodes[index].Cooked = "move"
			}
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
		case syntax.KindTypeParameters:
			text[n.TokenStart], text[n.TokenEnd-1] = "[", "]"
		case syntax.KindSpecialize:
			if len(n.Children) < 2 {
				return nil, fmt.Errorf("missing type arguments")
			}
			start := tree.Nodes[n.Children[0]].TokenEnd
			var args []string
			for _, id := range n.Children[1:] {
				args = append(args, typeV2(tree, tree.Nodes[id]))
			}
			if err := clearTokens(start, n.TokenEnd); err != nil {
				return nil, err
			}
			text[start] = "@[" + strings.Join(args, ", ") + "]"
		case syntax.KindPropagate:
			if !propagating[syntax.NodeID(index)] || len(n.Children) != 1 || tree.Nodes[n.Children[0]].Kind != syntax.KindCall {
				return nil, fmt.Errorf("manual migration required for nested propagation at byte %d", n.Span.StartByte)
			}
			text[n.TokenStart] = "try " + text[n.TokenStart]
			text[n.TokenEnd-1] = ""
		case syntax.KindFor, syntax.KindByteFor:
			header, end, ok := rangeHeader(tree, n)
			if !ok {
				return nil, fmt.Errorf("manual migration required for loop at byte %d", n.Span.StartByte)
			}
			if err := clearTokens(n.TokenStart, end); err != nil {
				return nil, err
			}
			text[n.TokenStart] = header + " "

		}
	}
	joined := strings.Join(text, "")
	data := []byte(strings.TrimLeft(joined, "\r\n"))
	if lines != nil {
		result := []int{0}
		line := 1
		for i, part := range text {
			for _, c := range part {
				if c == '\n' {
					result = append(result, 0)
				} else if c != ' ' && c != '\t' && c != '\r' && result[len(result)-1] == 0 {
					result[len(result)-1] = line
				}
			}
			line += strings.Count(tokens[i].Text(file.Bytes), "\n")
		}
		*lines = result[strings.Count(joined[:len(joined)-len(data)], "\n"):]
	}
	after, err := AnalyzeSyntax(source.NewFile(file.RelativePath, data), source.DefaultLimits())
	if err != nil || after.AST == nil || !after.Tree.V2 || !sameProgram(tree, after.Tree) {
		if after.Tree != nil && len(after.Tree.Diagnostics) > 0 {
			issue := after.Tree.Diagnostics[0]
			offset := issue.Span.StartByte
			line := strings.Count(string(data[:offset]), "\n") + 1
			if lines != nil && line <= len(*lines) {
				return nil, fmt.Errorf("manual migration required: input line %d, converted line %d byte %d: %s near %q", (*lines)[line-1], line, offset, issue.Code, issue.Token)
			}
		}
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
		if x.Kind == syntax.KindFor || x.Kind == syntax.KindByteFor {
			if y.Kind != syntax.KindExprStmt || len(y.Children) != 1 {
				return false
			}
			block := b.Nodes[y.Children[0]]
			if block.Kind != syntax.KindBlock || len(block.Children) != 3 {
				return false
			}
			loop := b.Nodes[block.Children[2]]
			if loop.Kind != syntax.KindFor || len(loop.Children) != 4 {
				return false
			}
			oldBody := a.Nodes[x.Children[len(x.Children)-1]]
			newBody := b.Nodes[loop.Children[3]]
			if x.Kind == syntax.KindByteFor {
				if len(newBody.Children) == 0 || b.Nodes[newBody.Children[0]].Text != x.Text {
					return false
				}
				newBody.Children = newBody.Children[1:]
			}
			if len(oldBody.Children) != len(newBody.Children) {
				return false
			}
			for i, id := range oldBody.Children {
				pending = append(pending, [2]syntax.NodeID{id, newBody.Children[i]})
			}
			continue
		}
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
			next := y.Children[i]
			// Language 21 consumes the control delimiters. The name-first
			// parser retains that exact pair as an outer group.
			if i == 0 && (x.Kind == syntax.KindIf || x.Kind == syntax.KindWhile) {
				if group := b.Nodes[next]; group.Kind == syntax.KindGroup && len(group.Children) == 1 {
					next = group.Children[0]
				}
			}
			pending = append(pending, [2]syntax.NodeID{id, next})
		}
	}
	return true
}

// Range bounds are evaluated once in language 22. Only literals can
// replace re-evaluated numeric bounds without additional flow analysis.
func rangeHeader(t *syntax.Tree, n syntax.Node) (string, int, bool) {
	end := t.Nodes[n.Children[len(n.Children)-1]].TokenStart
	var v []string
	for _, token := range t.Tokens[n.TokenStart:end] {
		if token.Kind != lexer.Trivia {
			v = append(v, token.Text(t.Source))
		}
	}
	if n.Kind == syntax.KindByteFor && len(v) == 8 && v[2] == "let" && v[3] == "u8" && t.Nodes[n.Children[1]].Kind == syntax.KindPath {
		return "for " + v[4] + " in " + v[6], end, true
	}
	if len(v) != 16 || v[2] != "var" || v[3] != "usize" || v[5] != "=" || v[8] != v[4] || v[9] != "<" || v[12] != v[4] || v[13] != "+=" || v[14] != "1" {
		return "", 0, false
	}
	for _, bound := range []string{v[6], v[10]} {
		if bound == "" || strings.Trim(bound, "0123456789") != "" {
			return "", 0, false
		}
	}
	return "for " + v[4] + " in " + v[6] + ".." + v[10], end, true
}

// Prefix operators can shadow a v1 local in expression position. Only
// rename direct function-body locals when every occurrence in that
// function is either the declaration or a subsequent bare path. A nested
// declaration, capture, shorthand or ambiguous use stays manual.
func renamePrefixLocals(tree *syntax.Tree, text []string, names map[int]int) {
	paths := map[int]int{}
	taken := map[string]bool{}
	for i, tok := range tree.Tokens {
		if tok.Kind == lexer.Identifier {
			taken[text[i]] = true
		}
	}
	for i, n := range tree.Nodes {
		if n.Kind == syntax.KindPath && n.TokenEnd == n.TokenStart+1 {
			paths[n.TokenStart] = i
		}
	}
	for _, fn := range tree.Nodes {
		if fn.Kind != syntax.KindFunction {
			continue
		}
		for _, child := range fn.Children {
			body := tree.Nodes[child]
			if body.Kind != syntax.KindBlock {
				continue
			}
			for _, id := range body.Children {
				b := &tree.Nodes[id]
				if b.Kind != syntax.KindBinding {
					continue
				}
				switch b.Text {
				case "edit", "view", "move", "try":
				default:
					continue
				}
				name := names[b.NameSpan.StartByte]
				var refs []int
				ok := true
				for i := fn.TokenStart; i < fn.TokenEnd; i++ {
					if i == name || tree.Tokens[i].Text(tree.Source) != b.Text {
						continue
					}
					index, found := paths[i]
					if !found || i < b.TokenEnd || tree.Nodes[index].Text != b.Text {
						ok = false
						break
					}
					refs = append(refs, i)
				}
				if !ok || len(refs) == 0 {
					continue
				}
				fresh := "local_" + b.Text
				for taken[fresh] {
					fresh += "_"
				}
				b.Text = fresh
				text[name] = fresh
				for _, i := range refs {
					tree.Nodes[paths[i]].Text = fresh
					text[i] = fresh
				}
			}
		}
	}
}
