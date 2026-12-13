package syntax

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/diagnostic"
)

// Local constant dimensions are materialized before ordinary type-only
// specialization. Keep the lossless tokens and all written byte spans.
type valueExpander struct {
	*parser
	templates map[string]Node
	records   map[string]Node
	names     map[string]bool
	generated []NodeID
}

func (p *parser) expandValues(items []NodeID) []NodeID {
	x := valueExpander{parser: p, templates: map[string]Node{}, records: map[string]Node{}, names: map[string]bool{}}
	var keep []NodeID
	declared := map[string]bool{}
	for _, id := range items {
		n := p.tree.Nodes[id]
		if n.Kind == KindModule || n.Kind == KindImport {
			keep = append(keep, id)
			continue
		}
		if n.Text == "SoA" || strings.HasPrefix(n.Text, "fyv2_") {
			x.invalid(n)
			return items
		}
		params := x.parameters(n)
		if slices.ContainsFunc(params, func(id NodeID) bool { return p.tree.Nodes[id].Cooked == "const" }) {
			if declared[n.Text] {
				x.invalid(n)
				return items
			}
			x.templates[n.Text] = n
		} else {
			if _, exists := x.templates[n.Text]; exists {
				x.invalid(n)
				return items
			}
			if n.Kind == KindStruct && len(params) == 0 {
				x.records[n.Text] = n
			}
			keep = append(keep, id)
		}
		declared[n.Text] = true
	}
	for _, id := range keep {
		x.visit(id, nil)
		if p.budget.Exhausted() || !p.tree.ErrorFree() {
			return items
		}
	}
	return append(keep, x.generated...)
}

func (x *valueExpander) parameters(n Node) []NodeID {
	for _, id := range n.Children {
		if c := x.tree.Nodes[id]; c.Kind == KindTypeParameters {
			return c.Children
		}
	}
	return nil
}

func (x *valueExpander) invalid(n Node) {
	x.emit("E0008", n.Span, diagnostic.RepairNone, "value specialization")
}

func (x *valueExpander) put(n Node) NodeID {
	if !x.budget.ChargeNode() {
		x.emitExhausted()
		return NoNode
	}
	x.tree.Nodes = append(x.tree.Nodes, n)
	return NodeID(len(x.tree.Nodes) - 1)
}

func (x *valueExpander) visit(id NodeID, env map[string]Node) NodeID {
	if !x.tree.ErrorFree() || !x.enter() {
		return NoNode
	}
	defer x.leave()
	n, ok := x.tree.Node(id)
	if !ok || !x.budget.ChargeWork(1) {
		return NoNode
	}
	if env != nil {
		if (n.Kind == KindBinding || n.Kind == KindParameter) && env[n.Text].Kind != "" {
			x.invalid(n)
			return NoNode
		}
		if n.Kind == KindPath {
			if arg, found := env[n.Text]; found {
				n.Kind, n.Text, n.Cooked = arg.Kind, arg.Text, arg.Cooked
			}
		}
		n.Children = slices.Clone(n.Children)
	}
	for i, child := range n.Children {
		rewritten := x.visit(child, env)
		if rewritten == NoNode {
			return NoNode
		}
		n.Children[i] = rewritten
	}
	if (n.Kind == KindRecord || n.Kind == KindSpecialize || n.Kind == KindType && n.Cooked == string(TypeFormNamed)) && len(n.Children) > 1 {
		path := x.tree.Nodes[n.Children[0]]
		template, found := x.templates[path.Text]
		if found || path.Text == "SoA" {
			count := 0
			for _, arg := range n.Children[1:] {
				if x.tree.Nodes[arg].Kind != KindType {
					break
				}
				count++
			}
			name := x.instantiate(template, path, n.Children[1:1+count], n.Kind)
			if name == "" {
				return NoNode
			}
			path.Text = name
			if n.Kind == KindSpecialize {
				return x.put(path)
			}
			n.Text = name
			n.Children = append([]NodeID{x.put(path)}, n.Children[1+count:]...)
		}
	}
	if env != nil {
		return x.put(n)
	}
	x.tree.Nodes[id] = n
	return id
}

func (x *valueExpander) instantiate(t, path Node, args []NodeID, kind Kind) string {
	soa := path.Text == "SoA"
	params := x.parameters(t)
	if soa && (len(args) != 2 || kind == KindSpecialize) || !soa && (len(args) != len(params) || (kind == KindSpecialize) != (t.Kind == KindFunction)) {
		x.invalid(path)
		return ""
	}
	env := map[string]Node{}
	name := "fyv2_" + strconv.Itoa(len(path.Text)) + "_" + path.Text
	for i, id := range args {
		typ := x.tree.Nodes[id]
		if typ.Cooked != string(TypeFormNamed) || len(typ.Children) != 1 {
			x.invalid(typ)
			return ""
		}
		arg := x.tree.Nodes[typ.Children[0]]
		param := Node{Text: "T"}
		if !soa {
			param = x.tree.Nodes[params[i]]
		} else if i == 1 {
			param = Node{Text: "N", Cooked: "const"}
		}
		if _, exists := env[param.Text]; exists {
			x.invalid(param)
			return ""
		}
		if param.Cooked == "const" {
			length, err := strconv.ParseUint(arg.Text, 10, 32)
			if arg.Kind != KindLiteral || err != nil || length == 0 || length > 4096 {
				x.invalid(typ)
				return ""
			}
			arg.Text = strconv.FormatUint(length, 10)
		} else if arg.Kind != KindPath || (!soa && !slices.Contains([]string{"bool", "u8", "i32", "i64", "u32", "usize"}, arg.Text)) {
			x.invalid(typ)
			return ""
		}
		env[param.Text] = arg
		name += fmt.Sprintf("_%d_%s", len(arg.Text), arg.Text)
	}
	if x.names[name] {
		return name
	}
	if len(x.names) >= 256 || len(name) > 200 {
		x.invalid(path)
		return ""
	}
	x.names[name] = true
	if soa {
		if !x.makeColumns(name, env["T"], env["N"]) {
			return ""
		}
	} else {
		children := t.Children
		t.Text = name
		t.Children = nil
		for _, id := range children {
			if x.tree.Nodes[id].Kind == KindTypeParameters {
				continue
			}
			child := x.visit(id, env)
			if child == NoNode {
				return ""
			}
			t.Children = append(t.Children, child)
		}
		x.generated = append(x.generated, x.put(t))
	}
	return name
}

func (x *valueExpander) makeColumns(name string, element, length Node) bool {
	record, ok := x.records[element.Text]
	if !ok || len(record.Children) == 0 {
		x.invalid(element)
		return false
	}
	fields := record.Children
	record.Text = name
	record.Children = nil
	for _, id := range fields {
		field := x.tree.Nodes[id]
		if field.Kind != KindField || len(field.Children) != 1 {
			x.invalid(field)
			return false
		}
		typ := x.tree.Nodes[field.Children[0]]
		if typ.Cooked != string(TypeFormNamed) || len(typ.Children) != 1 || !slices.Contains([]string{"bool", "u8", "i32", "i64", "u32", "usize"}, x.tree.Nodes[typ.Children[0]].Text) {
			x.invalid(field)
			return false
		}
		array := typ
		array.Cooked = string(TypeFormArray)
		array.Text = "[" + length.Text + "]" + typ.Text
		array.Children = []NodeID{field.Children[0], x.put(length)}
		field.Children = []NodeID{x.put(array)}
		record.Children = append(record.Children, x.put(field))
		if x.budget.Exhausted() {
			return false
		}
	}
	x.generated = append(x.generated, x.put(record))
	return true
}
