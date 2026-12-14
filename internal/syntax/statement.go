package syntax

import (
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/lexer"
)

func (p *parser) parseBlock() NodeID {
	return p.parseBlockWithTail(true)
}

func (p *parser) parseBlockWithTail(allowTail bool) NodeID {
	if !p.enter() {
		return NoNode
	}
	defer p.leave()
	start := p.currentFullIndex()
	p.expect("{")
	children := make([]NodeID, 0, 8)
	for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		if p.v2 != nil {
			switch {
			case p.at("parallel") && p.peekText(1) == "{":
				children = append(children, p.parallelV2()...)
				continue
			case p.at("when"):
				children = append(children, p.whenV2())
				continue
			case p.at("asm") && p.peekText(2) == "{":
				children = append(children, p.parseAssembly()...)
				continue
			case p.at("var") || p.atKind(lexer.Identifier) && p.peekText(1) == ":":
				children = append(children, p.bindV2())
				continue
			case p.at("return"), p.at("fail"):
				children = append(children, p.returnV2())
				continue
			case p.at("for"):
				children = append(children, p.forV2())
				continue
			}
		}
		if p.v2 == nil && !p.isPreviousRevision() && p.at("asm") && p.peekText(1) == "{" && p.peekText(2) == "target" {
			children = append(children, p.parseAssembly()...)
			continue
		}
		switch p.currentText() {
		case "let", "var":
			children = append(children, p.parseBinding())
		case "return":
			children = append(children, p.parseReturn())
		case "assert":
			children = append(children, p.parseAssert())
		case "defer":
			if p.isPreviousRevision() {
				children = append(children, p.unexpected())
				p.synchronize(";", "}")
				p.match(";")
				continue
			}
			children = append(children, p.parseDefer())
		case "discard":
			children = append(children, p.parseDiscard())
		case "burn":
			if p.isPreviousRevision() {
				children = append(children, p.unexpected())
				p.synchronize(";", "}")
				p.match(";")
				continue
			}
			children = append(children, p.parseBurn())
		case "while":
			children = append(children, p.parseWhile())
		case "for":
			children = append(children, p.parseFor())
		case "break":
			statementStart := p.currentFullIndex()
			p.advance()
			p.expectStatementTerminator()
			children = append(children, p.addNode(KindBreak, statementStart, nil, "", ""))
		case "continue":
			statementStart := p.currentFullIndex()
			p.advance()
			p.expectStatementTerminator()
			children = append(children, p.addNode(KindContinue, statementStart, nil, "", ""))
		case "region":
			children = append(children, p.parseRegion())
		default:
			statementStart := p.currentFullIndex()
			expression := p.parseExpression(0, true)
			if operator := p.matchAssignmentOperator(); operator != "" {
				right := p.parseExpression(0, true)
				p.expectStatementTerminator()
				children = append(children, p.addNode(KindAssignment, statementStart, []NodeID{expression, right}, operator, ""))
				continue
			}
			if p.v2 != nil && p.boundary() && !(allowTail && p.at("}")) || p.v2 == nil && p.match(";") {
				children = append(children, p.addNode(KindExprStmt, statementStart, []NodeID{expression}, "", ""))
				continue
			}
			expressionNode, expressionFound := p.tree.Node(expression)
			if expressionFound && isBlockStatement(expressionNode.Kind) && (!p.at("}") || !allowTail) {
				children = append(children, p.addNode(KindExprStmt, statementStart, []NodeID{expression}, "", ""))
				if p.at("}") {
					break
				}
				continue
			}
			if p.at("}") {
				if allowTail {
					children = append(children, p.addNode(KindTail, statementStart, []NodeID{expression}, "", ""))
					break
				}
				p.expectStatementTerminator()
				children = append(children, p.addNode(KindExprStmt, statementStart, []NodeID{expression}, "", ""))
				break
			}
			p.expectStatementTerminator()
			children = append(children, p.addNode(KindExprStmt, statementStart, []NodeID{expression}, "", ""))
		}
	}
	p.expect("}")
	return p.addNode(KindBlock, start, children, "", "")
}

func isBlockStatement(kind Kind) bool {
	switch kind {
	case KindBlock, KindIf, KindUnsafe:
		return true
	default:
		return false
	}
}

func (p *parser) parseAssert() NodeID {
	start := p.currentFullIndex()
	p.advance()
	p.expect("(")
	condition := p.parseExpression(0, true)
	p.expect(")")
	p.expectStatementTerminator()
	return p.addNode(KindAssert, start, []NodeID{condition}, "", "")
}

func (p *parser) parseDefer() NodeID {
	start := p.currentFullIndex()
	p.advance()
	call := p.parseExpression(0, true)
	p.expectStatementTerminator()
	return p.addNode(KindDefer, start, []NodeID{call}, "", "")
}

func (p *parser) parseBinding() NodeID {
	return p.parseBindingClause(true)
}

func (p *parser) parseBindingClause(terminated bool) NodeID {
	start := p.currentFullIndex()
	bindingKind := p.currentText()
	p.advance()
	var name string
	var nameSpan diagnostic.Span
	children := make([]NodeID, 0, 2)
	if p.atKind(lexer.Identifier) && p.peekText(1) == "=" {
		name, nameSpan = p.parseNameWithSpan()
	} else if p.acceptsPreviousRevision() && p.atKind(lexer.Identifier) && p.peekText(1) == ":" {
		name, nameSpan = p.parseNameWithSpan()
		p.expect(":")
		children = append(children, p.parseType())
	} else {
		children = append(children, p.parseType())
		name, nameSpan = p.parseNameWithSpan()
	}
	p.expect("=")
	children = append(children, p.parseExpression(0, true))
	if terminated {
		p.expectStatementTerminator()
	}
	return p.addNamedNode(KindBinding, start, children, name, bindingKind, nameSpan)
}

func (p *parser) parseReturn() NodeID {
	start := p.currentFullIndex()
	p.advance()
	children := make([]NodeID, 0, 1)
	if !p.at(";") {
		children = append(children, p.parseExpression(0, true))
	}
	p.expectStatementTerminator()
	return p.addNode(KindReturn, start, children, "", "")
}

func (p *parser) parseDiscard() NodeID {
	start := p.currentFullIndex()
	p.advance()
	expression := p.parseExpression(0, true)
	p.expectStatementTerminator()
	return p.addNode(KindDiscard, start, []NodeID{expression}, "", "")
}

func (p *parser) parseBurn() NodeID {
	start := p.currentFullIndex()
	p.advance()
	expression := p.parseExpression(0, true)
	p.expectStatementTerminator()
	return p.addNode(KindBurn, start, []NodeID{expression}, "", "")
}

func (p *parser) parseWhile() NodeID {
	start := p.currentFullIndex()
	p.advance()
	condition := p.parseControlExpression()
	body := p.parseBlockForStatement()
	return p.addNode(KindWhile, start, []NodeID{condition, body}, "", "")
}

func (p *parser) parseFor() NodeID {
	start := p.currentFullIndex()
	p.advance()
	p.expect("(")
	if p.looksLikeByteFor() {
		return p.parseByteFor(start)
	}

	initStart := p.currentFullIndex()
	var initChildren []NodeID
	if !p.at(";") {
		initChildren = append(initChildren, p.parseForClause(true))
	}
	p.expect(";")
	init := p.addNode(KindForInit, initStart, initChildren, "", "")

	conditionStart := p.currentFullIndex()
	var conditionChildren []NodeID
	if !p.at(";") {
		conditionChildren = append(conditionChildren, p.parseExpression(0, true))
	}
	p.expect(";")
	condition := p.addNode(KindForCond, conditionStart, conditionChildren, "", "")

	postStart := p.currentFullIndex()
	var postChildren []NodeID
	if !p.at(")") {
		postChildren = append(postChildren, p.parseForClause(false))
	}
	p.expect(")")
	post := p.addNode(KindForPost, postStart, postChildren, "", "")
	body := p.parseBlockForStatement()
	return p.addNode(KindFor, start, []NodeID{init, condition, post, body}, "", "")
}

// Parentheses in the item type do not end the loop header. Leave type
// validation to parseType once the form of the loop is known.
func (p *parser) looksLikeByteFor() bool {
	if !p.at("let") {
		return false
	}
	depth := 0
	for offset := 1; p.budget.ChargeWork(1); offset++ {
		switch p.peekText(offset) {
		case "in":
			return depth == 0
		case "(":
			depth++
		case ")":
			if depth == 0 {
				return false
			}
			depth--
		case "=", ";", "{", "}", "":
			return false
		}
	}
	p.emitExhausted()
	return false
}

func (p *parser) parseByteFor(start int) NodeID {
	if p.isPreviousRevision() {
		p.emit("E0008", p.current().Span, diagnostic.RepairNone, "byte-view for")
	}
	p.expect("let")
	itemType := p.parseType()
	name, nameSpan := p.parseNameWithSpan()
	p.expect("in")
	view := p.parseExpression(0, true)
	p.expect(")")
	body := p.parseBlockForStatement()
	return p.addNamedNode(KindByteFor, start, []NodeID{itemType, view, body}, name, "", nameSpan)
}

func (p *parser) parseForClause(allowBinding bool) NodeID {
	if allowBinding && (p.at("let") || p.at("var")) {
		return p.parseBindingClause(false)
	}
	start := p.currentFullIndex()
	left := p.parseExpression(0, true)
	if operator := p.matchAssignmentOperator(); operator != "" {
		right := p.parseExpression(0, true)
		return p.addNode(KindAssignment, start, []NodeID{left, right}, operator, "")
	}
	p.expect("=")
	return p.addNode(KindError, start, []NodeID{left}, "for assignment", "")
}

func (p *parser) matchAssignmentOperator() string {
	for _, operator := range []string{"=", "+=", "-=", "*=", "/=", "%=", "<<=", ">>=", "&=", "^=", "|="} {
		if p.match(operator) {
			return operator
		}
	}
	return ""
}

func (p *parser) parseControlExpression() NodeID {
	if p.v2 != nil {
		return p.parseExpression(0, false)
	}
	if !p.acceptsPreviousRevision() {
		p.expect("(")
		condition := p.parseExpression(0, true)
		p.expect(")")
		return condition
	}
	if p.parenthesizedControlHeader() {
		p.expect("(")
		condition := p.parseExpression(0, true)
		p.expect(")")
		return condition
	}
	return p.parseExpression(0, false)
}

func (p *parser) parenthesizedControlHeader() bool {
	if !p.at("(") {
		return false
	}
	depth := 0
	for offset := 0; ; offset++ {
		token := p.peek(offset)
		if token.Kind == lexer.EOF {
			return false
		}
		switch token.Text(p.tree.Source) {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return p.peekText(offset+1) == "{"
			}
			if depth < 0 {
				return false
			}
		}
	}
}

func (p *parser) parseRegion() NodeID {
	start := p.currentFullIndex()
	p.advance()
	name := p.parseName()
	p.expect("in")
	arena := p.parseExpression(0, false)
	body := p.parseBlockForStatement()
	return p.addNode(KindRegion, start, []NodeID{arena, body}, name, "")
}

func (p *parser) parseBlockForStatement() NodeID {
	if p.acceptsPreviousRevision() {
		return p.parseBlock()
	}
	return p.parseBlockWithTail(false)
}
