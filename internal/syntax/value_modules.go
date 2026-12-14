package syntax

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/source"
)

// Dimension expressions are deliberately bounded before allocating any nodes.
func (x *valueExpander) dimension(id NodeID, depth int) (uint64, bool) {
	if depth > 32 || !x.budget.ChargeWork(1) {
		return 0, false
	}
	n, ok := x.tree.Node(id)
	if !ok {
		return 0, false
	}
	switch n.Kind {
	case KindLiteral:
		v, err := strconv.ParseUint(strings.ReplaceAll(n.Text, "_", ""), 10, 64)
		return v, err == nil
	case KindPath:
		if next, ok := x.constants[n.Text]; ok {
			return x.dimension(next, depth+1)
		}
	case KindGroup:
		if len(n.Children) == 1 {
			return x.dimension(n.Children[0], depth+1)
		}
	case KindBinary:
		if len(n.Children) != 2 {
			return 0, false
		}
		a, ok := x.dimension(n.Children[0], depth+1)
		if !ok {
			return 0, false
		}
		b, ok := x.dimension(n.Children[1], depth+1)
		if !ok {
			return 0, false
		}
		switch n.Text {
		case "+":
			return a + b, a+b >= a
		case "-":
			return a - b, a >= b
		case "*":
			return a * b, b == 0 || a <= ^uint64(0)/b
		case "/":
			if b != 0 {
				return a / b, true
			}
		case "%":
			if b != 0 {
				return a % b, true
			}
		}
	}
	return 0, false
}

// Resolve values at the use site. Generated definitions keep the provider's
// token ranges and visibility. Never copy consumer token indices into it.
func (x *valueExpander) importArguments(from *valueExpander, t Node, args []NodeID) []NodeID {
	params := x.parameters(t)
	if len(params) != len(args) {
		return nil
	}
	var result []NodeID
	for i, id := range args {
		typ := from.tree.Nodes[id]
		if len(typ.Children) != 1 || typ.Cooked != string(TypeFormNamed) {
			return nil
		}
		arg := from.tree.Nodes[typ.Children[0]]
		param := x.tree.Nodes[params[i]]
		if param.Cooked == "const" {
			v, ok := from.dimension(typ.Children[0], 0)
			if !ok {
				return nil
			}
			param.Kind = KindLiteral
			param.Text = strconv.FormatUint(v, 10)
		} else {
			if arg.Kind != KindPath {
				return nil
			}
			param.Kind = KindPath
			param.Text = arg.Text
			if prefix, name, qualified := strings.Cut(arg.Text, "::"); qualified {
				record, found := x.records[name]
				if from.imports[prefix] != x || !found || !x.exported(record) {
					return nil
				}
				param.Text = name
			} else if _, record := x.records[arg.Text]; record {
				return nil
			}
		}
		param.Children = nil
		param.Cooked = ""
		child := x.put(param)
		if child == NoNode {
			return nil
		}
		param.Kind = KindType
		param.Cooked = string(TypeFormNamed)
		param.Children = []NodeID{child}
		next := x.put(param)
		if next == NoNode {
			return nil
		}
		result = append(result, next)
	}
	return result
}

func (x *valueExpander) exported(n Node) bool {
	for _, token := range x.tree.Tokens[n.TokenStart:n.TokenEnd] {
		if token.Span.StartByte >= n.NameSpan.StartByte {
			break
		}
		if token.Text(x.tree.Source) == "export" {
			return true
		}
	}
	return false
}

// LinkValues expands same-package imported templates once in their defining
// module. The frontend may share trees across editor snapshots.
func LinkValues(trees map[string]*Tree) (map[string]*Tree, error) {
	needed := false
	for _, tree := range trees {
		needed = needed || len(tree.valueDeclarations) > 0
	}
	if !needed || len(trees) < 2 {
		return nil, nil
	}
	files := slices.Sorted(maps.Keys(trees))
	modules := map[string]*valueExpander{}
	byPath := map[string]*valueExpander{}
	for _, path := range files {
		t := *trees[path]
		t.Nodes = slices.Clone(t.Nodes)
		for i := range t.Nodes {
			t.Nodes[i].Children = slices.Clone(t.Nodes[i].Children)
		}
		p := newParser(source.NewFile(path, t.Source), &t, source.NewBudget(source.DefaultLimits(), len(t.Source)), parseCurrent)
		x := &valueExpander{parser: p, templates: map[string]Node{}, records: map[string]Node{}, constants: map[string]NodeID{}, imports: map[string]*valueExpander{}}
		for _, id := range t.valueDeclarations {
			n := t.Nodes[id]
			x.templates[n.Text] = n
		}
		for _, id := range t.Nodes[t.Root].Children {
			n := t.Nodes[id]
			if n.Kind == KindModule {
				modules[n.Text] = x
			}
			if n.Kind == KindStruct && len(x.parameters(n)) == 0 {
				x.records[n.Text] = n
			}
			if strings.HasPrefix(n.Text, "fyv2_") {
				x.plan.Existing(n.Text)
			}
			if n.Kind == KindConst && len(n.Children) == 2 && t.Nodes[n.Children[0]].Text == "usize" {
				x.constants[n.Text] = n.Children[1]
			}
		}
		byPath[path] = x
	}
	for _, x := range byPath {
		for _, id := range x.tree.Nodes[x.tree.Root].Children {
			n := x.tree.Nodes[id]
			if n.Kind == KindImport {
				x.imports[n.Cooked] = modules[n.Text]
			}
		}
	}
	out := map[string]*Tree{}
	for _, path := range files {
		x := byPath[path]
		if len(x.imports) > 0 {
			x.visit(x.tree.Root, nil)
		}
	}
	for _, path := range files {
		x := byPath[path]
		if !x.tree.ErrorFree() || x.budget.Exhausted() {
			return nil, fmt.Errorf("%s: invalid or excessive value specialization", path)
		}
		root := &x.tree.Nodes[x.tree.Root]
		root.Children = append(root.Children, x.generated...)
		out[path] = x.tree
	}
	return out, nil
}
