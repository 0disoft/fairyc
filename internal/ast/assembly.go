package ast

import "github.com/0disoft/fairyc/internal/syntax"

type Assembly struct {
	Target      string
	Instruction string
	Outputs     []string
	InOut       bool
	Clobbers    []string
	Memory      []string
}

// Model writeback as an ordinary assignment. This preserves all existing
// checks for mutable places, loans and definite initialization.
func lowerAssembly(tree *syntax.Tree, node syntax.Node) Statement {
	asm := &Assembly{Target: node.Cooked, Instruction: node.Text}
	expr := &Expression{Kind: syntax.KindAsm, Span: node.Span, Assembly: asm}
	result := Statement{Kind: syntax.KindExprStmt, Span: node.Span, Expression: expr}
	for _, id := range node.Children {
		clause, ok := tree.Node(id)
		if !ok {
			continue
		}
		name := clause.Cooked
		switch clause.Text {
		case "memory":
			asm.Memory = append(asm.Memory, name)
		case "clobber":
			asm.Clobbers = append(asm.Clobbers, name)
		case "in", "out", "inout":
			path := Expression{Kind: syntax.KindPath, Span: clause.NameSpan, Text: name}
			if clause.Text != "out" {
				input := path
				expr.Children = append(expr.Children, &input)
			}
			if clause.Text != "in" {
				asm.Outputs = append(asm.Outputs, name)
				asm.InOut = clause.Text == "inout"
				result.Kind, result.Operator, result.Target = syntax.KindAssignment, "=", &path
			}
		}
	}
	return result
}
