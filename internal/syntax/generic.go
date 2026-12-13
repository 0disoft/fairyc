package syntax

import (
	"strings"

	"github.com/0disoft/fairyc/internal/lexer"
)

func (p *parser) parseTypeParameters() NodeID {
	open, close := "<", ">"
	if p.v2 != nil {
		open, close = "[", "]"
	}
	if !p.at(open) {
		return NoNode
	}
	start := p.currentFullIndex()
	p.advance()
	var names []NodeID
	if p.at(close) {
		p.parseName()
	}
	for !p.at(close) && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		parameterStart := p.currentFullIndex()
		isValue := p.v2 != nil && p.match("const")
		name, span := p.parseNameWithSpan()
		mode := ""
		if isValue {
			p.expect(":")
			p.expect("usize")
			mode = "const"
			p.v2.specialize = true
		}
		names = append(names, p.addNamedNode(KindPath, parameterStart, nil, name, mode, span))
		if !p.match(",") {
			break
		}
	}
	if p.v2 != nil {
		p.expect(close)
	} else {
		p.expectTypeClose()
	}
	return p.addNode(KindTypeParameters, start, names, "", "")
}

// Only a closed angle list with the requested continuation is specialization.
// The caller separately decides whether records are legal in this expression context.
func (p *parser) explicitTypeArgumentsAhead(left NodeID, continuation string) bool {
	node, found := p.tree.Node(left)
	if !found || node.Kind != KindPath || strings.HasPrefix(node.Text, ".") {
		return false
	}
	depth := 0
	for offset := 0; offset < 256; offset++ {
		switch p.peekText(offset) {
		case "<":
			depth++
		case ">":
			depth--
		case ">>":
			depth -= 2
		case "", ";", "{", "}", "=", "+", "-", "/", "%", "&&", "||":
			return false
		}
		if depth <= 0 {
			return depth == 0 && offset > 0 && p.peekText(offset+1) == continuation
		}
	}
	return false
}

func (p *parser) parseTypeArguments() []NodeID {
	p.expect("<")
	var arguments []NodeID
	if p.at(">") || p.at(">>") {
		p.expect("type")
	}
	for !p.at(">") && !p.at(">>") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		arguments = append(arguments, p.parseType())
		if !p.match(",") {
			break
		}
	}
	p.expectTypeClose()
	return arguments
}
