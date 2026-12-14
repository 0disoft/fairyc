package syntax

import (
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/lexer"
)

func (p *parser) parseSource() NodeID {
	if !p.enter() {
		return NoNode
	}
	defer p.leave()
	start := p.currentFullIndex()
	children := p.restoreEditorPrefix()
	if children == nil {
		children = []NodeID{p.parseModule()}
		for !p.budget.Exhausted() && p.at("import") {
			children = append(children, p.parseImport())
		}
		if p.editor != nil {
			p.recordEditorPrefix(len(children))
		}
	}
	p.prepareEditorSuffix()
	for p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		if suffix := p.restoreEditorSuffix(children); suffix != nil {
			children = suffix
			break
		}
		children = append(children, p.parseItem())
		if p.editor != nil {
			p.recordEditorPrefix(len(children))
		}
	}
	return p.addNode(KindSource, start, children, "", "")
}

func (p *parser) parseModule() NodeID {
	start := p.currentFullIndex()
	p.expect("module")
	pathID, modulePath, ok := p.pathNode()
	p.expect(";")
	p.tree.Module = modulePath
	if ok && p.mode != parseFormatting {
		expected, err := p.file.ExpectedModule()
		if err != nil || expected != modulePath {
			span := diagnostic.Span{}
			if node, found := p.tree.Node(pathID); found {
				span = node.Span
			}
			p.emit("E0002", span, diagnostic.RepairNone, "")
		}
	}
	return p.addNode(KindModule, start, []NodeID{pathID}, modulePath, "")
}

func (p *parser) parseImport() NodeID {
	start := p.currentFullIndex()
	startByte := p.current().Span.StartByte
	p.advance()
	pathID, importedPath, _ := p.pathNode()
	children := []NodeID{pathID}
	alias := ""
	if !p.match("as") {
		p.synchronize(";", "}")
		endByte := p.current().Span.EndByte
		if p.current().Kind == lexer.EOF {
			endByte = p.current().Span.StartByte
		}
		p.emit("E0003", diagnostic.Span{StartByte: startByte, EndByte: endByte}, diagnostic.RepairSynchronize, ";")
		p.match(";")
		return p.addNode(KindImport, start, children, importedPath, "")
	}
	if p.atKind(lexer.Identifier) {
		alias = p.currentText()
		p.advance()
	} else {
		children = append(children, p.unexpected())
	}
	p.expect(";")
	return p.addNode(KindImport, start, children, importedPath, alias)
}

func (p *parser) parseItem() NodeID {
	start := p.currentFullIndex()
	children := make([]NodeID, 0, 4)
	for !p.budget.Exhausted() && p.at("@") {
		children = append(children, p.parseAttribute())
	}
	p.match("pub")
	if p.at("unsafe") {
		switch p.peekText(1) {
		case "extern":
			p.advance()
			return p.parseForeignFunction(start, children)
		case "fn":
			p.advance()
		default:
			children = append(children, p.unexpected())
		}
	}
	switch p.currentText() {
	case "const":
		return p.parseConst(start, children)
	case "static_assert":
		if !p.isPreviousRevision() {
			return p.parseStaticAssert(start, children)
		}
	case "state":
		if !p.isPreviousRevision() {
			return p.parseState(start, children)
		}
	case "struct":
		return p.parseStruct(start, children)
	case "resource":
		return p.parseResource(start, children)
	case "enum":
		return p.parseEnum(start, children)
	case "impl":
		if p.acceptsPreviousRevision() {
			return p.parseImpl(start, children)
		}
	case "fn":
		return p.parseFunction(start, children, false)
	}
	children = append(children, p.unexpected())
	p.synchronize(";", "}")
	p.match(";")
	return p.addNode(KindError, start, children, "item", "")
}

func (p *parser) parseState(start int, leading []NodeID) NodeID {
	p.advance()
	p.expect("{")
	children := append([]NodeID(nil), leading...)
	for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		fieldStart := p.currentFullIndex()
		kind := KindStateCell
		if p.match("cell") {
			kind = KindStateCell
		} else if p.match("map") {
			kind = KindStateMap
		} else {
			children = append(children, p.unexpected())
			p.synchronize(";", "}")
			p.match(";")
			continue
		}
		fieldChildren := []NodeID{p.parseType()}
		if kind == KindStateMap {
			fieldChildren = append(fieldChildren, p.parseType())
		}
		name, nameSpan := p.parseNameWithSpan()
		p.expect(";")
		children = append(children, p.addNamedNode(kind, fieldStart, fieldChildren, name, "", nameSpan))
	}
	p.expect("}")
	return p.addNode(KindState, start, children, "", "")
}

func (p *parser) parseAttribute() NodeID {
	start := p.currentFullIndex()
	p.advance()
	pathID, value, _ := p.pathNode()
	children := []NodeID{pathID}
	if p.match("(") {
		for !p.at(")") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
			switch p.current().Kind {
			case lexer.Integer, lexer.String, lexer.ByteString, lexer.CString:
				children = append(children, p.parseLiteral())
			default:
				argument, _, _ := p.pathNode()
				children = append(children, argument)
			}
			if !p.match(",") {
				break
			}
		}
		p.expect(")")
	}
	return p.addNode(KindAttribute, start, children, value, "")
}

func (p *parser) parseConst(start int, leading []NodeID) NodeID {
	p.advance()
	var name string
	var nameSpan diagnostic.Span
	var typeID NodeID
	if p.acceptsPreviousRevision() && p.atKind(lexer.Identifier) && p.peekText(1) == ":" {
		name, nameSpan = p.parseNameWithSpan()
		p.expect(":")
		typeID = p.parseType()
	} else {
		typeID = p.parseType()
		name, nameSpan = p.parseNameWithSpan()
	}
	p.expect("=")
	expression := p.parseExpression(0, true)
	p.expect(";")
	children := append(append([]NodeID(nil), leading...), typeID, expression)
	return p.addNamedNode(KindConst, start, children, name, "", nameSpan)
}

func (p *parser) parseStaticAssert(start int, leading []NodeID) NodeID {
	p.advance()
	p.expect("(")
	expression := p.parseExpression(0, true)
	p.expect(")")
	if p.v2 != nil {
		p.expectStatementTerminator()
	} else {
		p.expect(";")
	}
	children := append(append([]NodeID(nil), leading...), expression)
	return p.addNode(KindStaticAssert, start, children, "", "")
}

func (p *parser) parseStruct(start int, leading []NodeID) NodeID {
	p.advance()
	name, nameSpan := p.parseNameWithSpan()
	typeParameters := p.parseTypeParameters()
	p.expect("{")
	children := append([]NodeID(nil), leading...)
	if typeParameters != NoNode {
		children = append(children, typeParameters)
	}
	for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		children = append(children, p.parseField())
	}
	p.expect("}")
	return p.addNamedNode(KindStruct, start, children, name, "", nameSpan)
}

func (p *parser) parseResource(start int, leading []NodeID) NodeID {
	p.advance()
	name, nameSpan := p.parseNameWithSpan()
	typeParameters := p.parseTypeParameters()
	p.expect("{")
	children := append([]NodeID(nil), leading...)
	if typeParameters != NoNode {
		children = append(children, typeParameters)
	}
	for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		if p.v2 != nil && p.at("drop") || p.v2 == nil && p.at("cleanup") {
			children = append(children, p.parseCleanup(nil))
			break
		}
		if p.at("@") {
			attributeStart := p.currentFullIndex()
			attributes := make([]NodeID, 0, 2)
			for p.at("@") && !p.budget.Exhausted() {
				attributes = append(attributes, p.parseAttribute())
			}
			if p.at("cleanup") {
				children = append(children, p.parseCleanup(attributes))
				break
			}
			p.expect("cleanup")
			children = append(children, p.addNode(KindError, attributeStart, attributes, "cleanup attributes", ""))
			continue
		}
		if p.acceptsPreviousRevision() && p.at("drop") {
			children = append(children, p.parseDrop())
			break
		}
		children = append(children, p.parseField())
	}
	p.expect("}")
	return p.addNamedNode(KindResource, start, children, name, "", nameSpan)
}

func (p *parser) parseCleanup(leading []NodeID) NodeID {
	start := p.currentFullIndex()
	p.advance()
	block := p.parseBlockWithTail(false)
	children := append(append([]NodeID(nil), leading...), block)
	return p.addNode(KindCleanup, start, children, "cleanup", "")
}

func (p *parser) parseDrop() NodeID {
	start := p.currentFullIndex()
	p.advance()
	p.expect("fn")
	p.expect("(")
	p.expect("self")
	p.expect(":")
	p.expect("&")
	p.expect("mut")
	if !p.at("Self") {
		p.expect("Self")
	} else {
		p.advance()
	}
	p.expect(")")
	block := p.parseBlock()
	return p.addNode(KindFunction, start, []NodeID{block}, "drop", "")
}

func (p *parser) parseEnum(start int, leading []NodeID) NodeID {
	p.advance()
	name, nameSpan := p.parseNameWithSpan()
	p.expect("{")
	children := append([]NodeID(nil), leading...)
	for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		variantStart := p.currentFullIndex()
		variantName, variantNameSpan := p.parseNameWithSpan()
		variantChildren := make([]NodeID, 0, 2)
		if p.match("{") {
			for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
				variantChildren = append(variantChildren, p.parseEnumField())
			}
			p.expect("}")
		}
		if p.v2 != nil {
			p.expectStatementTerminator()
		} else {
			p.expect(";")
		}
		children = append(children, p.addNamedNode(KindVariant, variantStart, variantChildren, variantName, "", variantNameSpan))
	}
	p.expect("}")
	return p.addNamedNode(KindEnum, start, children, name, "", nameSpan)
}

func (p *parser) parseEnumField() NodeID {
	start := p.currentFullIndex()
	name, nameSpan, typeID := p.parseFieldHead()
	p.expectStatementTerminator()
	return p.addNamedNode(KindField, start, []NodeID{typeID}, name, "", nameSpan)
}

func (p *parser) parseImpl(start int, leading []NodeID) NodeID {
	p.advance()
	typeID := p.parseType()
	p.expect("{")
	children := append(append([]NodeID(nil), leading...), typeID)
	for !p.at("}") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		methodStart := p.currentFullIndex()
		methodLeading := make([]NodeID, 0, 2)
		for !p.budget.Exhausted() && p.at("@") {
			methodLeading = append(methodLeading, p.parseAttribute())
		}
		p.match("pub")
		p.match("unsafe")
		children = append(children, p.parseFunction(methodStart, methodLeading, true))
	}
	p.expect("}")
	return p.addNode(KindImpl, start, children, "", "")
}

func (p *parser) parseFunction(start int, leading []NodeID, method bool) NodeID {
	p.expect("fn")
	var name string
	var nameSpan diagnostic.Span
	var resultType NodeID
	var parameters []NodeID
	owner := NoNode
	typeParameters := NoNode
	legacyHeader := p.acceptsPreviousRevision() && p.atKind(lexer.Identifier) && p.peekText(1) == "("
	if legacyHeader {
		name, nameSpan = p.parseNameWithSpan()
		parameters = p.parseParameters(method, true)
		p.expect("->")
		resultType = p.parseType()
	} else {
		resultType = p.parseType()
		firstName, firstSpan := p.parseNameWithSpan()
		if p.match("::") {
			owner = p.addNamedNode(KindOwner, start, nil, firstName, "", firstSpan)
			name, nameSpan = p.parseNameWithSpan()
		} else {
			name, nameSpan = firstName, firstSpan
		}
		typeParameters = p.parseTypeParameters()
		parameters = p.parseParameters(method, true)
	}
	body := p.parseBlockWithTail(legacyHeader)
	children := append([]NodeID(nil), leading...)
	if typeParameters != NoNode {
		children = append(children, typeParameters)
	}
	if owner != NoNode {
		children = append(children, owner)
	}
	children = append(children, parameters...)
	children = append(children, resultType, body)
	return p.addNamedNode(KindFunction, start, children, name, "", nameSpan)
}

func (p *parser) parseForeignFunction(start int, leading []NodeID) NodeID {
	p.expect("extern")
	if !p.at("C") {
		p.expect("C")
	} else {
		p.advance()
	}
	p.expect("fn")
	var name string
	var nameSpan diagnostic.Span
	var resultType NodeID
	var parameters []NodeID
	if p.acceptsPreviousRevision() && p.atKind(lexer.Identifier) && p.peekText(1) == "(" {
		name, nameSpan = p.parseNameWithSpan()
		parameters = p.parseParameters(false, false)
		p.expect("->")
		resultType = p.parseType()
	} else {
		resultType = p.parseType()
		name, nameSpan = p.parseNameWithSpan()
		parameters = p.parseParameters(false, false)
	}
	p.expect(";")
	children := append(append([]NodeID(nil), leading...), parameters...)
	children = append(children, resultType)
	return p.addNamedNode(KindForeign, start, children, name, "", nameSpan)
}

func (p *parser) parseParameters(method bool, allowMutable bool) []NodeID {
	p.expect("(")
	parameters := make([]NodeID, 0, 4)
	if p.acceptsPreviousRevision() && method && p.at("self") {
		parameters = append(parameters, p.parseReceiver())
		if !p.match(",") {
			p.expect(")")
			return parameters
		}
	}
	for !p.at(")") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
		start := p.currentFullIndex()
		modifier := ""
		var name string
		var nameSpan diagnostic.Span
		var typeID NodeID
		legacy := p.acceptsPreviousRevision() && (allowMutable && p.at("mut") || p.atKind(lexer.Identifier) && p.peekText(1) == ":")
		if legacy {
			if allowMutable && p.match("mut") {
				modifier = "mut"
			}
			name, nameSpan = p.parseNameWithSpan()
			p.expect(":")
			typeID = p.parseType()
		} else {
			typeID = p.parseType()
			name, nameSpan = p.parseNameWithSpan()
		}
		parameters = append(parameters, p.addNamedNode(KindParameter, start, []NodeID{typeID}, name, modifier, nameSpan))
		if !p.match(",") {
			break
		}
	}
	p.expect(")")
	return parameters
}

func (p *parser) parseReceiver() NodeID {
	start := p.currentFullIndex()
	p.advance()
	p.expect(":")
	if p.match("&") {
		p.match("mut")
	}
	if !p.at("Self") {
		p.expect("Self")
	} else {
		p.advance()
	}
	return p.addNode(KindParameter, start, nil, "self", "")
}

func (p *parser) parseField() NodeID {
	start := p.currentFullIndex()
	if p.v2 != nil {
		p.match("export")
	} else {
		p.match("pub")
	}
	name, nameSpan, typeID := p.parseFieldHead()
	if p.v2 != nil {
		p.expectStatementTerminator()
	} else {
		p.expect(";")
	}
	return p.addNamedNode(KindField, start, []NodeID{typeID}, name, "", nameSpan)
}

func (p *parser) parseFieldHead() (string, diagnostic.Span, NodeID) {
	if p.v2 != nil {
		name, span := p.parseNameWithSpan()
		p.expect(":")
		return name, span, p.parseType()
	}
	if p.acceptsPreviousRevision() && p.atKind(lexer.Identifier) && p.peekText(1) == ":" {
		name, nameSpan := p.parseNameWithSpan()
		p.expect(":")
		return name, nameSpan, p.parseType()
	}
	typeID := p.parseType()
	name, nameSpan := p.parseNameWithSpan()
	return name, nameSpan, typeID
}

func (p *parser) parseType() NodeID {
	if !p.enter() {
		return NoNode
	}
	defer p.leave()
	start := p.currentFullIndex()
	if p.v2 != nil {
		return p.typeV2(start)
	}
	var result NodeID
	switch {
	case p.match("ref"):
		form := TypeFormReference
		if p.match("mut") {
			form = TypeFormReferenceMut
		}
		child := p.parseType()
		result = p.addTypeNode(start, []NodeID{child}, form)
	case p.match("ptr"):
		form := TypeFormPointer
		if p.match("mut") {
			form = TypeFormPointerMut
		}
		child := p.parseType()
		result = p.addTypeNode(start, []NodeID{child}, form)
	case p.acceptsPreviousRevision() && p.match("&"):
		form := TypeFormReference
		if p.match("mut") {
			form = TypeFormReferenceMut
		}
		child := p.parseType()
		result = p.addTypeNode(start, []NodeID{child}, form)
	case p.acceptsPreviousRevision() && p.match("*"):
		form := TypeFormPointer
		if p.match("mut") {
			form = TypeFormPointerMut
		}
		child := p.parseType()
		result = p.addTypeNode(start, []NodeID{child}, form)
	case p.acceptsPreviousRevision() && p.match("["):
		children := []NodeID{p.parseType()}
		form := TypeFormSlice
		if p.match(";") {
			form = TypeFormArray
			children = append(children, p.parseConstExpression())
		}
		p.expect("]")
		result = p.addTypeNode(start, children, form)
	case p.match("("):
		child := p.parseType()
		p.expect(")")
		result = p.addTypeNode(start, []NodeID{child}, TypeFormGrouped)
	case !p.isPreviousRevision() && p.match("fn"):
		resultType := p.parseType()
		p.expect("(")
		var children []NodeID
		for !p.at(")") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
			children = append(children, p.parseType())
			if !p.match(",") {
				break
			}
		}
		p.expect(")")
		children = append(children, resultType)
		result = p.addTypeNode(start, children, TypeFormClosureFunction)
	case p.match("unsafe"):
		p.expect("extern")
		if p.at("C") {
			p.advance()
		} else {
			p.expect("C")
		}
		p.expect("fn")
		children := make([]NodeID, 0, 4)
		legacyFunctionType := p.acceptsPreviousRevision() && p.at("(")
		var resultType NodeID
		if !legacyFunctionType {
			resultType = p.parseType()
		}
		p.expect("(")
		for !p.at(")") && p.current().Kind != lexer.EOF && !p.budget.Exhausted() {
			children = append(children, p.parseType())
			if !p.match(",") {
				break
			}
		}
		p.expect(")")
		if !legacyFunctionType {
			children = append(children, resultType)
		} else {
			p.expect("->")
			children = append(children, p.parseType())
		}
		result = p.addTypeNode(start, children, TypeFormForeignFunction)
	default:
		pathID, _, _ := p.pathNode()
		children := []NodeID{pathID}
		if p.at("<") {
			children = append(children, p.parseTypeArguments()...)
		}
		result = p.addTypeNode(start, children, TypeFormNamed)
	}
	return p.parseTypePostfix(result)
}

func (p *parser) parseTypePostfix(base NodeID) NodeID {
	for !p.budget.Exhausted() && p.match("[") {
		start := p.nodeStart(base)
		children := []NodeID{base}
		form := TypeFormSlice
		if !p.at("]") {
			form = TypeFormArray
			children = append(children, p.parseConstExpression())
		}
		p.expect("]")
		base = p.addTypeNode(start, children, form)
	}
	return base
}

func (p *parser) parseConstExpression() NodeID {
	if p.atKind(lexer.Integer) {
		return p.parseLiteral()
	}
	pathID, _, _ := p.pathNode()
	return pathID
}

func (p *parser) addTypeNode(start int, children []NodeID, form TypeForm) NodeID {
	return p.addNode(KindType, start, children, p.rawFrom(start), string(form))
}

func (p *parser) rawFrom(startFull int) string {
	if startFull < 0 || startFull >= len(p.tree.Tokens) || p.lastFullIndex < startFull || p.lastFullIndex >= len(p.tree.Tokens) {
		return ""
	}
	start := p.tree.Tokens[startFull].Span.StartByte
	end := p.lastEndByte
	return string(p.tree.Source[start:end])
}

func (p *parser) parseName() string {
	name, _ := p.parseNameWithSpan()
	return name
}

func (p *parser) parseNameWithSpan() (string, diagnostic.Span) {
	if p.atKind(lexer.Identifier) {
		name := p.currentText()
		span := p.current().Span
		p.advance()
		return name, span
	}
	p.unexpected()
	return "", diagnostic.Span{}
}
