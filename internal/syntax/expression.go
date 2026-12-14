package syntax

import (
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/lexer"
)

type infixInfo struct {
	leftBindingPower  int
	rightBindingPower int
	comparison        bool
}

var infixOperators = map[string]infixInfo{
	"*":  {110, 111, false},
	"/":  {110, 111, false},
	"%":  {110, 111, false},
	"+":  {100, 101, false},
	"-":  {100, 101, false},
	"<<": {90, 91, false},
	">>": {90, 91, false},
	"&":  {80, 81, false},
	"^":  {70, 71, false},
	"|":  {60, 61, false},
	"==": {50, 51, true},
	"!=": {50, 51, true},
	"<":  {50, 51, true},
	"<=": {50, 51, true},
	">":  {50, 51, true},
	">=": {50, 51, true},
	"&&": {40, 41, false},
	"||": {30, 31, false},
}

func (p *parser) parseExpression(minBindingPower int, allowRecord bool) NodeID {
	if !p.enter() {
		return NoNode
	}
	defer p.leave()
	left := p.parsePrefix(allowRecord)
	comparisonSeen := false
	for p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		if p.v2 != nil && (p.newline() || p.at("catch") || p.at("repeat")) {
			return left
		}
		start := p.nodeStart(left)
		if p.at("{") && !allowRecord {
			return left
		}
		switch p.currentText() {
		case "@":
			if p.v2 != nil && minBindingPower <= 140 {
				p.advance()
				children := append([]NodeID{left}, p.argsV2()...)
				left = p.addNode(KindSpecialize, start, children, "", "")
				continue
			}
		case "<":
			if p.v2 == nil && 140 >= minBindingPower && p.explicitTypeArgumentsAhead(left, "(") {
				children := append([]NodeID{left}, p.parseTypeArguments()...)
				left = p.addNode(KindSpecialize, start, children, "", "")
				continue
			}
		case "(":
			if 140 < minBindingPower {
				return left
			}
			p.advance()
			children := []NodeID{left}
			for !p.at(")") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
				children = append(children, p.parseCallArgument())
				if !p.match(",") {
					break
				}
			}
			p.expect(")")
			if p.v2 != nil {
				children = p.hardwareCall(children)
			}
			left = p.addNode(KindCall, start, children, "", "")
			continue
		case "[":
			if 140 < minBindingPower {
				return left
			}
			p.advance()
			if p.at("..") {
				omittedStartToken := p.currentFullIndex()
				p.advance()
				omittedStart := p.addNode(KindOmitBound, omittedStartToken, nil, "start", "")
				end := NoNode
				if p.at("]") {
					end = p.addNode(KindOmitBound, p.currentFullIndex(), nil, "end", "")
				} else {
					end = p.parseExpression(0, true)
				}
				p.expect("]")
				left = p.addNode(KindSlice, start, []NodeID{left, omittedStart, end}, "..", "")
				continue
			}
			first := p.parseExpression(0, true)
			if p.match("..") {
				end := NoNode
				if p.at("]") {
					end = p.addNode(KindOmitBound, p.currentFullIndex(), nil, "end", "")
				} else {
					end = p.parseExpression(0, true)
				}
				p.expect("]")
				left = p.addNode(KindSlice, start, []NodeID{left, first, end}, "..", "")
				continue
			}
			p.expect("]")
			left = p.addNode(KindIndex, start, []NodeID{left, first}, "", "")
			continue
		case ".":
			if 140 < minBindingPower {
				return left
			}
			p.advance()
			name := p.parseName()
			left = p.addNode(KindFieldExpr, start, []NodeID{left}, name, "")
			continue
		case "?":
			if 140 < minBindingPower {
				return left
			}
			p.advance()
			left = p.addNode(KindPropagate, start, []NodeID{left}, "?", "")
			continue
		case "as":
			if 120 < minBindingPower {
				return left
			}
			p.advance()
			typeID := p.parseType()
			// Parentheses around a direct borrow preserve its origin for MIR.
			if p.v2 != nil {
				candidate := left
				for {
					n, ok := p.tree.Node(candidate)
					if !ok {
						break
					}
					if n.Kind == KindPrefix && (n.Text == "&" || n.Text == "&mut") {
						left = candidate
					}
					if n.Kind != KindGroup || len(n.Children) != 1 {
						break
					}
					candidate = n.Children[0]
				}
			}
			left = p.addNode(KindCast, start, []NodeID{left, typeID}, "as", "")
			continue
		}

		operator := p.currentText()
		info, found := infixOperators[operator]
		if found {
			if info.leftBindingPower < minBindingPower {
				return left
			}
			operatorToken := p.current()
			p.advance()
			if info.comparison && comparisonSeen {
				p.emit("E0009", operatorToken.Span, diagnostic.RepairNone, "")
			}
			right := p.parseExpression(info.rightBindingPower, allowRecord)
			left = p.addNode(KindBinary, start, []NodeID{left, right}, operator, "")
			comparisonSeen = comparisonSeen || info.comparison
			continue
		}

		// A block-shaped expression may also be a semicolon-free statement. Once
		// all legal postfix and infix continuations have been ruled out, leave the
		// next token to the enclosing block parser instead of consuming the first
		// token of the following statement as expression recovery.
		if node, ok := p.tree.Node(left); ok && isBlockStatement(node.Kind) {
			return left
		}

		if isExpressionTerminator(p.currentText()) {
			return left
		}
		unexpected := p.current()
		if unexpected.Kind == lexer.Invalid {
			p.advance()
		} else {
			p.emit("E0008", unexpected.Span, diagnostic.RepairSkip, unexpected.Text(p.tree.Source))
			p.advance()
		}
		children := []NodeID{left}
		if canStartExpression(p.current(), p.currentText()) {
			children = append(children, p.parseExpression(0, allowRecord))
		}
		left = p.addNode(KindError, start, children, "expression", "")
	}
	return left
}

func (p *parser) parsePrefix(allowRecord bool) NodeID {
	operator := p.currentText()
	if p.v2 != nil {
		s := p.currentFullIndex()
		switch operator {
		case "ref":
			return p.unexpected()
		case "view", "edit", "try", "move":
			p.advance()
			child := p.parseExpression(130, allowRecord)
			switch operator {
			case "try":
				return p.addNode(KindPropagate, s, []NodeID{child}, "?", "")
			case "move":
				node, ok := p.tree.Node(child)
				if !ok || node.Kind != KindPath {
					p.rejectV2()
				} else {
					p.tree.Nodes[child].Cooked = "move"
				}
				return child
			case "view":
				operator = "&"
			case "edit":
				operator = "&mut"
			}
			return p.addNode(KindPrefix, s, []NodeID{child}, operator, "")
		}
	}
	if isPrefixOperator(operator) && (operator != "&" || p.acceptsPreviousRevision()) {
		start := p.currentFullIndex()
		p.advance()
		if operator == "&" || operator == "ref" {
			if p.match("mut") {
				operator = "&mut"
			} else {
				operator = "&"
			}
		}
		operand := p.parseExpression(130, allowRecord)
		return p.addNode(KindPrefix, start, []NodeID{operand}, operator, "")
	}
	return p.parsePrimary(allowRecord)
}

func (p *parser) parsePrimary(allowRecord bool) NodeID {
	start := p.currentFullIndex()
	token := p.current()
	text := p.currentText()
	if isLiteralToken(token, text) {
		return p.parseLiteral()
	}
	if token.Kind == lexer.Invalid {
		p.advance()
		return p.addNode(KindError, start, nil, text, "")
	}
	if p.acceptsPreviousRevision() && text == "self" {
		p.advance()
		return p.addNode(KindPath, start, nil, text, "")
	}
	if text == "." {
		p.advance()
		name := p.parseName()
		path := p.addNode(KindPath, start, nil, "."+name, "")
		if allowRecord && p.match("{") {
			children := []NodeID{path}
			for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
				fieldStart := p.currentFullIndex()
				if p.v2 == nil {
					p.expect(".")
				}
				nameStart := p.currentFullIndex()
				field, fieldSpan := p.parseNameWithSpan()
				var value NodeID
				if p.v2 != nil {
					p.expect(":")
					value = p.parseExpression(0, true)
				} else {
					value = p.parseFieldValue(nameStart, field)
				}
				children = append(children, p.addNamedNode(KindField, fieldStart, []NodeID{value}, field, "", fieldSpan))
				if !p.match(",") {
					break
				}
			}
			p.expect("}")
			return p.addNode(KindRecord, start, children, "."+name, "")
		}
		return path
	}
	if token.Kind == lexer.Identifier {
		pathID, value, _ := p.pathNode()
		var typeArguments []NodeID
		if p.v2 != nil && allowRecord && p.at("[") && p.recordArgsAhead() {
			typeArguments = p.argsV2()
		}
		if p.v2 == nil && allowRecord && p.at("<") && p.explicitTypeArgumentsAhead(pathID, "{") {
			typeArguments = p.parseTypeArguments()
		}
		if allowRecord && p.match("{") {
			children := append([]NodeID{pathID}, typeArguments...)
			for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
				fieldStart := p.currentFullIndex()
				if p.v2 != nil {
					field, span := p.parseNameWithSpan()
					p.expect(":")
					value := p.parseExpression(0, true)
					children = append(children, p.addNamedNode(KindField, fieldStart, []NodeID{value}, field, "", span))
					if !p.match(",") {
						break
					}
					continue
				}
				if p.match(".") {
					nameStart := p.currentFullIndex()
					name, nameSpan := p.parseNameWithSpan()
					valueID := p.parseFieldValue(nameStart, name)
					children = append(children, p.addNamedNode(KindField, fieldStart, []NodeID{valueID}, name, "", nameSpan))
					if !p.match(",") {
						break
					}
					continue
				}
				if !p.acceptsPreviousRevision() {
					children = append(children, p.unexpected())
					p.synchronize(",", "}")
					p.match(",")
					continue
				}
				name, nameSpan := p.parseNameWithSpan()
				p.expect(":")
				valueID := p.parseExpression(0, true)
				children = append(children, p.addNamedNode(KindField, fieldStart, []NodeID{valueID}, name, "", nameSpan))
				if !p.match(",") {
					break
				}
			}
			p.expect("}")
			return p.addNode(KindRecord, start, children, value, "")
		}
		return pathID
	}
	switch text {
	case "fn":
		if p.isPreviousRevision() {
			return p.unexpected()
		}
		return p.parseClosure()
	case "(":
		p.advance()
		expression := p.parseExpression(0, true)
		p.expect(")")
		return p.addNode(KindGroup, start, []NodeID{expression}, "", "")
	case "[":
		return p.parseArray()
	case "{":
		return p.parseBlock()
	case "if":
		return p.parseIf()
	case "match":
		if p.acceptsPreviousRevision() {
			return p.parseMatch()
		}
		return p.unexpected()
	case "switch":
		return p.parseSwitch()
	case "unsafe":
		p.advance()
		block := p.parseBlock()
		return p.addNode(KindUnsafe, start, []NodeID{block}, "", "")
	default:
		return p.unexpected()
	}
}

func (p *parser) parseSwitch() NodeID {
	start := p.currentFullIndex()
	p.advance()
	p.expect("(")
	scrutinee := p.parseExpression(0, true)
	p.expect(")")
	p.expect("{")
	children := []NodeID{scrutinee}
	for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		armStart := p.currentFullIndex()
		p.expect("case")
		pattern := p.parseSwitchPattern()
		p.expect(":")
		body := p.parseBlock()
		children = append(children, p.addNode(KindPattern, armStart, []NodeID{pattern, body}, "arm", ""))
	}
	p.expect("}")
	return p.addNode(KindSwitch, start, children, "", "")
}

func (p *parser) parseSwitchPattern() NodeID {
	start := p.currentFullIndex()
	p.expect(".")
	name := p.parseName()
	path := p.addNode(KindPath, start, nil, "."+name, "")
	children := []NodeID{path}
	if p.match("(") {
		nameStart := p.currentFullIndex()
		binding := p.parseName()
		children = append(children, p.addNode(KindPath, nameStart, nil, binding, ""))
		p.expect(")")
	} else if p.match("{") {
		for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
			fieldStart := p.currentFullIndex()
			if p.v2 != nil || p.acceptsPreviousRevision() {
				if p.v2 == nil {
					p.match(".")
				}
			} else {
				p.expect(".")
			}
			field, fieldSpan := p.parseNameWithSpan()
			if p.v2 != nil || p.acceptsPreviousRevision() && !p.match("=") {
				p.expect(":")
			} else if !p.acceptsPreviousRevision() {
				p.expect("=")
			}
			binding := p.parseName()
			children = append(children, p.addNamedNode(KindField, fieldStart, nil, field, binding, fieldSpan))
			if !p.match(",") {
				break
			}
		}
		p.expect("}")
	}
	return p.addNode(KindPattern, start, children, "."+name, "")
}

func (p *parser) parseLiteral() NodeID {
	start := p.currentFullIndex()
	token := p.advance()
	return p.addNode(KindLiteral, start, nil, token.Text(p.tree.Source), token.Cooked)
}

func (p *parser) parseArray() NodeID {
	start := p.currentFullIndex()
	p.advance()
	children := make([]NodeID, 0, 4)
	form := "empty"
	if !p.at("]") {
		form = "list"
		children = append(children, p.parseExpression(0, true))
		if p.v2 != nil && p.match("repeat") || p.v2 == nil && p.match(";") {
			form = "repeat"
			children = append(children, p.parseConstExpression())
		} else {
			for !p.budget.Exhausted() && p.match(",") && !p.at("]") {
				children = append(children, p.parseExpression(0, true))
			}
		}
	}
	p.expect("]")
	return p.addNode(KindArray, start, children, form, "")
}

func (p *parser) parseIf() NodeID {
	start := p.currentFullIndex()
	p.advance()
	condition := p.parseControlExpression()
	thenBlock := p.parseBlock()
	children := []NodeID{condition, thenBlock}
	if p.match("else") {
		if p.at("if") {
			children = append(children, p.parseIf())
		} else {
			children = append(children, p.parseBlock())
		}
	}
	return p.addNode(KindIf, start, children, "", "")
}

func (p *parser) parseMatch() NodeID {
	start := p.currentFullIndex()
	p.advance()
	scrutinee := p.parseExpression(0, false)
	p.expect("{")
	children := []NodeID{scrutinee}
	for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		armStart := p.currentFullIndex()
		pattern := p.parsePattern()
		p.expect("=>")
		expression := p.parseExpression(0, true)
		p.expect(",")
		children = append(children, p.addNode(KindPattern, armStart, []NodeID{pattern, expression}, "arm", ""))
	}
	p.expect("}")
	return p.addNode(KindMatch, start, children, "", "")
}

func (p *parser) parsePattern() NodeID {
	start := p.currentFullIndex()
	pathID, value, _ := p.pathNode()
	children := []NodeID{pathID}
	if p.match("(") {
		nameStart := p.currentFullIndex()
		name := p.parseName()
		children = append(children, p.addNode(KindPath, nameStart, nil, name, ""))
		p.expect(")")
	} else if p.match("{") {
		for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
			fieldStart := p.currentFullIndex()
			field := p.parseName()
			p.expect(":")
			binding := p.parseName()
			children = append(children, p.addNode(KindField, fieldStart, nil, field, binding))
			if !p.match(",") {
				break
			}
		}
		p.expect("}")
	}
	return p.addNode(KindPattern, start, children, value, "")
}

func (p *parser) nodeStart(id NodeID) int {
	if node, found := p.tree.Node(id); found {
		return node.TokenStart
	}
	return p.currentFullIndex()
}

func isPrefixOperator(value string) bool {
	switch value {
	case "-", "+", "!", "~", "&", "*", "ref":
		return true
	default:
		return false
	}
}

func isExpressionTerminator(value string) bool {
	switch value {
	case "", ";", ",", ")", "]", "}", "=", "+=", "-=", "*=", "/=", "%=", "<<=", ">>=", "&=", "^=", "|=", "=>", ":", "case", "..", "let", "var", "return", "discard", "burn", "while", "for", "break", "continue", "region":
		return true
	default:
		return false
	}
}

func canStartExpression(token lexer.Token, text string) bool {
	if token.Kind == lexer.Identifier || token.Kind == lexer.Integer || token.Kind == lexer.Float || token.Kind == lexer.String || token.Kind == lexer.ByteString || token.Kind == lexer.CString {
		return true
	}
	switch text {
	case "fn", "true", "false", "null", "self", ".", "(", "[", "{", "if", "match", "switch", "unsafe", "-", "+", "!", "~", "&", "*", "ref":
		return true
	default:
		return false
	}
}

func isLiteralToken(token lexer.Token, text string) bool {
	switch token.Kind {
	case lexer.Integer, lexer.Float, lexer.String, lexer.ByteString, lexer.CString:
		return true
	case lexer.Keyword:
		return text == "true" || text == "false" || text == "null"
	default:
		return false
	}
}
