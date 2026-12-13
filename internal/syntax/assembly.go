package syntax

import "github.com/0disoft/fairyc/internal/lexer"

// Language 22 puts the target before the block and omits the register marker.
func (p *parser) parseAssembly() []NodeID {
	start := p.currentFullIndex()
	p.advance()
	if p.v2 == nil {
		p.expect("{")
		p.expect("target")
	}
	target, _ := p.parseNameWithSpan()
	if p.v2 == nil {
		p.expect(";")
		p.expect("instruction")
	} else {
		p.expect("{")
	}
	var starts []int
	var instructions []string
	for {
		starts = append(starts, start)
		instruction := ""
		if p.atKind(lexer.String) && len(p.currentText()) >= 2 {
			text := p.currentText()
			instruction = text[1 : len(text)-1]
			p.advance()
		} else {
			p.unexpected()
		}
		if p.v2 != nil {
			p.expectStatementTerminator()
		} else {
			p.expect(";")
		}
		instructions = append(instructions, instruction)
		if p.v2 == nil || !p.atKind(lexer.String) || p.budget.Exhausted() {
			break
		}
		if len(instructions) >= 8 {
			p.rejectV2()
			break
		}
		start = p.currentFullIndex()
	}
	var clauses []NodeID
	for !p.at("}") && !p.atKind(lexer.EOF) && !p.budget.Exhausted() {
		at := p.currentFullIndex()
		kind := p.currentText()
		switch kind {
		case "in", "inout", "out":
			p.advance()
			if p.v2 == nil {
				p.expect("reg")
			}
		case "memory", "clobber":
			p.advance()
		default:
			p.unexpected()
			continue
		}
		name, span := p.parseNameWithSpan()
		if p.v2 != nil {
			p.expectStatementTerminator()
		} else {
			p.expect(";")
		}
		clauses = append(clauses, p.addNamedNode(KindAsmClause, at, nil, kind, name, span))
	}
	p.expect("}")
	p.match(";")
	var nodes []NodeID
	for i, op := range instructions {
		nodes = append(nodes, p.addNode(KindAsm, starts[i], clauses, op, target))
	}
	return nodes
}
