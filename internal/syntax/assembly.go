package syntax

import "github.com/0disoft/fairyc/internal/lexer"

// Only the statement prefix "asm { target" is contextual. Existing calls
// and record constructors named asm keep their ordinary grammar.
func (p *parser) parseAssembly() NodeID {
	start := p.currentFullIndex()
	p.advance()
	p.expect("{")
	p.expect("target")
	target, _ := p.parseNameWithSpan()
	p.expect(";")
	p.expect("instruction")
	instruction := ""
	if p.atKind(lexer.String) && len(p.currentText()) >= 2 {
		text := p.currentText()
		instruction = text[1 : len(text)-1]
		p.advance()
	} else {
		p.unexpected()
	}
	p.expect(";")
	var clauses []NodeID
	for !p.at("}") && !p.atKind(lexer.EOF) && !p.budget.Exhausted() {
		at := p.currentFullIndex()
		kind := p.currentText()
		switch kind {
		case "in", "inout", "out":
			p.advance()
			p.expect("reg")
		case "memory", "clobber":
			p.advance()
		default:
			p.unexpected()
			continue
		}
		name, span := p.parseNameWithSpan()
		p.expect(";")
		clauses = append(clauses, p.addNamedNode(KindAsmClause, at, nil, kind, name, span))
	}
	p.expect("}")
	p.match(";")
	return p.addNode(KindAsm, start, clauses, instruction, target)
}
