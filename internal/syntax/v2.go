package syntax

import (
	"bytes"
	"strings"

	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/lexer"
	"github.com/0disoft/fairyc/internal/parallel"
)

// A v2 file has no module declaration. All nodes refer to the original token
// stream, including nodes desugared for the shared ownership checker.
type surface struct {
	specialize bool
	namespaces map[string]bool
	fails      bool
	entry      bool
}

func (p *parser) startsV2() bool {
	switch p.currentText() {
	case "unsafe", "extern", "use", "export", "struct", "resource", "enum", "const", "@":
		return true
	}
	return p.atKind(lexer.Identifier) && (p.peekText(1) == "(" || p.peekText(1) == "[")
}

func (p *parser) newline() bool {
	end := p.current().Span.StartByte
	return p.lastEndByte >= 0 && end > p.lastEndByte && bytes.IndexByte(p.tree.Source[p.lastEndByte:end], '\n') >= 0
}
func (p *parser) boundary() bool { return p.at("}") || p.atKind(lexer.EOF) || p.newline() }
func (p *parser) rejectV2() {
	p.emit("E0008", p.current().Span, diagnostic.RepairNone, p.currentText())
}

// RejectedV2Token identifies legacy spellings excluded from language 22.
func RejectedV2Token(text string) bool {
	switch text {
	case ";", "::", "?", "fn", "pub", "let", "ref", "mut", "ptr", "module", "import", "while", "cleanup", "this":
		return true
	}
	return false
}

func (p *parser) sourceV2() NodeID {
	p.tree.V2 = true
	for _, index := range p.significant {
		t := p.tree.Tokens[index]
		if text := t.Text(p.tree.Source); RejectedV2Token(text) {
			p.emit("E0008", t.Span, diagnostic.RepairNone, text)
			return NoNode
		}
	}
	p.v2 = &surface{namespaces: map[string]bool{"mem": true, "simd": true, "atomic": true, "cpu": true, "thread": true, "mmio": true}}
	start := p.currentFullIndex()
	module, err := p.file.ExpectedModule()
	if err != nil {
		if p.mode != parseFormatting {
			p.emit("E0002", diagnostic.Span{}, diagnostic.RepairNone, "")
		}
		module = "main"
	}
	p.tree.Module = module
	children := []NodeID{p.addNode(KindModule, start, nil, module, "")}
	for p.at("use") && !p.budget.Exhausted() {
		s := p.currentFullIndex()
		p.advance()
		pathStart := p.currentFullIndex()
		name, span := p.parseNameWithSpan()
		parts := []string{name}
		for p.match(".") && !p.budget.Exhausted() {
			name, span = p.parseNameWithSpan()
			parts = append(parts, name)
		}
		path := strings.Join(parts, "::")
		id := p.addNode(KindPath, pathStart, nil, path, "")
		if p.match("as") {
			name, span = p.parseNameWithSpan()
		}
		if p.v2.namespaces[name] {
			p.emit("E0008", span, diagnostic.RepairNone, name)
		}
		p.v2.namespaces[name] = true
		p.expectStatementTerminator()
		children = append(children, p.addNamedNode(KindImport, s, []NodeID{id}, path, name, span))
	}
	for !p.atKind(lexer.EOF) && !p.budget.Exhausted() {
		before := p.position
		if p.at("extern") && p.peekText(1) == "C" && p.peekText(2) == "{" {
			p.advance()
			p.advance()
			p.advance()
			for !p.at("}") && !p.atKind(lexer.EOF) && !p.budget.Exhausted() {
				start := p.currentFullIndex()
				var attrs []NodeID
				for p.at("@") && !p.budget.Exhausted() {
					attrs = append(attrs, p.parseAttribute())
				}
				children = append(children, p.signatureV2(start, attrs, true))
			}
			p.expect("}")
		} else {
			children = append(children, p.itemV2())
		}
		if before == p.position {
			p.unexpected()
		}
	}
	if p.v2.specialize && p.tree.ErrorFree() && !p.budget.Exhausted() {
		children = p.expandValues(children)
	}
	return p.addNode(KindSource, start, children, "", "")
}

func (p *parser) itemV2() NodeID {
	start := p.currentFullIndex()
	var children []NodeID
	for p.at("@") && !p.budget.Exhausted() {
		children = append(children, p.parseAttribute())
	}
	p.match("export")
	switch p.currentText() {
	case "struct":
		return p.parseStruct(start, children)
	case "resource":
		return p.parseResource(start, children)
	case "enum":
		return p.parseEnum(start, children)
	case "static_assert":
		return p.parseStaticAssert(start, children)
	case "const":
		p.advance()
		if p.peekText(1) == "(" {
			label := p.addNode(KindPath, start, nil, "const_eval", "")
			attr := p.addNode(KindAttribute, start, []NodeID{label}, "const_eval", "")
			return p.signatureV2(start, append(children, attr), false)
		}
		name, span := p.parseNameWithSpan()
		typ := NoNode
		if p.match(":") {
			typ = p.parseType()
		} else {
			typ = p.namedV2(p.currentFullIndex(), "i32")
		}
		p.expect("=")
		children = append(children, typ, p.parseExpression(0, true))
		p.expectStatementTerminator()
		return p.addNamedNode(KindConst, start, children, name, "", span)
	}
	if p.match("unsafe") {
		return p.signatureV2(start, children, false)
	}
	foreign := p.match("extern")
	if foreign {
		p.expect("C")
	}
	return p.signatureV2(start, children, foreign)
}
func (p *parser) signatureV2(start int, children []NodeID, foreign bool) NodeID {
	if !p.atKind(lexer.Identifier) {
		return p.unexpected()
	}
	name, span := p.parseNameWithSpan()
	if params := p.parseTypeParameters(); params != NoNode {
		children = append(children, params)
	}
	conditional := false
	p.expect("(")
	for !p.at(")") && !p.atKind(lexer.EOF) && !p.budget.Exhausted() {
		s := p.currentFullIndex()
		arg, at := p.parseNameWithSpan()
		p.expect(":")
		mode := ""
		if foreign {
			switch p.currentText() {
			case "borrow", "consume", "retain":
				mode = p.currentText()
				p.advance()
			case "out":
				p.advance()
				p.expect("owned")
				mode = "out_owned"
			}
		}
		typ := p.parseType()
		if mode != "" {
			if p.match("on") {
				if mode != "consume" && mode != "out_owned" {
					p.rejectV2()
				}
				p.expect("success")
				mode += "_success"
				conditional = true
			}
			children = append(children, p.ownershipV2(s, mode, arg))
		}
		children = append(children, p.addNamedNode(KindParameter, s, []NodeID{typ}, arg, "", at))
		if !p.match(",") {
			break
		}
	}
	p.expect(")")
	resultStart := p.currentFullIndex()
	result := NoNode
	if p.match("->") {
		if foreign && (p.at("owned") || p.at("borrow")) {
			mode := p.currentText()
			p.advance()
			children = append(children, p.ownershipV2(resultStart, mode, "Result"))
		}
		result = p.parseType()
	} else {
		p.v2.entry = !foreign && name == "main" && p.tree.Module == "main"
		if p.v2.entry {
			result = p.namedV2(resultStart, "i32")
		} else {
			result = p.namedV2(resultStart, "void")
		}
	}
	if foreign {
		if conditional {
			p.expect("success")
			p.expect("0")
		}
		if p.at("effects") {
			s := p.currentFullIndex()
			label, _, _ := p.pathNode()
			args := []NodeID{label}
			p.expect("(")
			for !p.at(")") && !p.atKind(lexer.EOF) && !p.budget.Exhausted() {
				arg, _, _ := p.pathNode()
				args = append(args, arg)
				if !p.match(",") {
					break
				}
			}
			p.expect(")")
			children = append(children, p.addNode(KindAttribute, s, args, "effects", ""))
		}
		p.expectStatementTerminator()
		return p.addNamedNode(KindForeign, start, append(children, result), name, "", span)
	}
	if p.match("from") {
		s := p.currentFullIndex()
		label := p.addNode(KindPath, s, nil, "returns_borrow", "")
		arg, _, _ := p.pathNode()
		children = append(children, p.addNode(KindAttribute, s, []NodeID{label, arg}, "returns_borrow", ""))
	}
	p.v2.fails = p.match("fails")
	if p.v2.fails {
		tag := p.addNode(KindPath, p.currentFullIndex(), nil, "Result", "")
		errType := p.parseType()
		result = p.addTypeNode(resultStart, []NodeID{tag, result, errType}, TypeFormNamed)
	}
	if p.v2.entry && p.v2.fails {
		p.rejectV2()
	}
	body := p.parseBlockWithTail(false)
	if p.v2.entry && body != NoNode {
		// Native entry points return an exit status even when the source omits it.
		statements := p.tree.Nodes[body].Children
		last := NoNode
		if len(statements) > 0 {
			last = statements[len(statements)-1]
		}
		if n, ok := p.tree.Node(last); !ok || n.Kind != KindReturn {
			at := p.lastFullIndex
			zero := p.addNode(KindLiteral, at, nil, "0", "0")
			ret := p.addNode(KindReturn, at, []NodeID{zero}, "", "")
			p.tree.Nodes[body].Children = append(statements, ret)
		}
	}
	children = append(children, result, body)
	p.v2.fails = false
	p.v2.entry = false
	return p.addNamedNode(KindFunction, start, children, name, "", span)
}

func (p *parser) namedV2(start int, name string) NodeID {
	path := p.addNode(KindPath, start, nil, name, "")
	return p.addNode(KindType, start, []NodeID{path}, name, string(TypeFormNamed))
}

func (p *parser) typeV2(start int) NodeID {
	if p.at("vec") && p.peekText(1) == "[" {
		p.advance()
		p.advance()
		width := p.currentText()
		p.advance()
		p.expect(",")
		lane := p.parseName()
		p.expect("]")
		name := lane + "x" + width
		switch name {
		case "i32x4", "u32x4", "u8x16", "u8x32", "i32x8", "u32x8", "f32x4", "f32x8", "f64x2", "f64x4":
		default:
			p.rejectV2()
		}
		return p.namedV2(start, name)
	}
	var form TypeForm
	switch {
	case p.match("view"):
		form = TypeFormReference
	case p.match("edit"):
		form = TypeFormReferenceMut
	case p.match("*"):
		form = TypeFormPointerMut
		if p.match("const") {
			form = TypeFormPointer
		}
	case p.match("["):
		length := NoNode
		if !p.at("]") {
			length = p.parseConstExpression()
		}
		p.expect("]")
		elem := p.parseType()
		if length != NoNode {
			return p.addTypeNode(start, []NodeID{elem, length}, TypeFormArray)
		}
		return p.addTypeNode(start, []NodeID{elem}, TypeFormSlice)
	default:
		id, name, ok := p.pathNode()
		if ok && id != NoNode && (name == "result" || name == "option") {
			p.tree.Nodes[id].Text = strings.ToUpper(name[:1]) + name[1:]
		}
		children := []NodeID{id}
		if p.at("[") {
			children = append(children, p.argsV2()...)
		}
		return p.addTypeNode(start, children, TypeFormNamed)
	}
	return p.addTypeNode(start, []NodeID{p.parseType()}, form)
}

func (p *parser) argsV2() []NodeID {
	p.expect("[")
	parse := func() NodeID {
		if !p.atKind(lexer.Integer) && !(p.atKind(lexer.Identifier) && (p.peekText(1) == "+" || p.peekText(1) == "-" || p.peekText(1) == "*")) {
			return p.parseType()
		}
		p.v2.specialize = true
		s := p.currentFullIndex()
		literal := p.parseExpression(0, false)
		return p.addTypeNode(s, []NodeID{literal}, TypeFormNamed)
	}
	args := []NodeID{parse()}
	for p.match(",") && !p.at("]") && !p.budget.Exhausted() {
		args = append(args, parse())
	}
	p.expect("]")
	return args
}

func (p *parser) bindV2() NodeID {
	s := p.currentFullIndex()
	kind := "let"
	if p.match("var") {
		kind = "var"
	}
	name, span := p.parseNameWithSpan()
	p.expect(":")
	if p.at("=") && p.lastEndByte != p.current().Span.StartByte {
		p.rejectV2()
	}
	var children []NodeID
	if !p.at("=") {
		children = append(children, p.parseType())
	}
	p.expect("=")
	expr := p.parseExpression(0, true)
	if !p.newline() && p.at("catch") {
		expr = p.catchV2(s, expr)
	}
	children = append(children, expr)
	p.expectStatementTerminator()
	return p.addNamedNode(KindBinding, s, children, name, kind, span)
}

func (p *parser) returnV2() NodeID {
	s := p.currentFullIndex()
	fail := p.at("fail")
	if fail && !p.v2.fails {
		p.rejectV2()
	}
	p.advance()
	var children []NodeID
	if p.v2.entry {
		if !p.boundary() {
			p.rejectV2()
		}
		children = []NodeID{p.addNode(KindLiteral, s, nil, "0", "0")}
	} else if !p.boundary() {
		expr := p.parseExpression(0, true)
		if p.v2.fails {
			tag := ".ok"
			if fail {
				tag = ".err"
			}
			ctor := p.addNode(KindPath, s, nil, tag, "")
			expr = p.addNode(KindCall, s, []NodeID{ctor, expr}, "", "")
		}
		children = []NodeID{expr}
	} else if fail {
		p.rejectV2()
	}
	p.expectStatementTerminator()
	return p.addNode(KindReturn, s, children, "", "")
}

func (p *parser) forV2() NodeID {
	start := p.currentFullIndex()
	p.advance()
	if !p.at("{") && p.peekText(1) != "in" && p.peekText(1) != "," {
		cond := p.parseExpression(0, false)
		return p.addNode(KindWhile, start, []NodeID{cond, p.parseBlockForStatement()}, "", "")
	}
	var init, cond, post []NodeID
	item, bound, begin := NoNode, NoNode, NoNode
	if !p.at("{") {
		s := p.currentFullIndex()
		name, span := p.parseNameWithSpan()
		itemName, itemSpan := "", span
		if p.match(",") {
			itemName, itemSpan = p.parseNameWithSpan()
		}
		p.expect("in")
		lower := p.parseExpression(0, false)
		upper := NoNode
		if p.match("..") {
			if itemName != "" {
				p.rejectV2()
			}
			upper = p.parseExpression(0, false)
		} else {
			if n, ok := p.tree.Node(lower); !ok || n.Kind != KindPath {
				p.rejectV2()
			}
			if itemName == "" {
				itemName = name
				name = "\x00v2_index"
			}
			array := lower
			lower = p.addNode(KindLiteral, s, nil, "0", "0")
			upper = p.addNode(KindFieldExpr, s, []NodeID{array}, "len", "")
			idx := p.addNamedNode(KindPath, s, nil, name, "", span)
			access := p.addNode(KindIndex, s, []NodeID{array, idx}, "", "")
			item = p.addNamedNode(KindBinding, s, []NodeID{access}, itemName, "let", itemSpan)
		}
		first := "\x00v2_begin"
		begin = p.addNode(KindBinding, s, []NodeID{p.namedV2(s, "usize"), lower}, first, "let")
		lower = p.addNode(KindPath, s, nil, first, "")
		limit := "\x00v2_bound"
		bound = p.addNode(KindBinding, s, []NodeID{p.namedV2(s, "usize"), upper}, limit, "let")
		upper = p.addNode(KindPath, s, nil, limit, "")
		typ := p.namedV2(s, "usize")
		binding := p.addNamedNode(KindBinding, s, []NodeID{typ, lower}, name, "var", span)
		index := p.addNamedNode(KindPath, s, nil, name, "", span)
		one := p.addNode(KindLiteral, s, nil, "1", "1")
		init = []NodeID{binding}
		cond = []NodeID{p.addNode(KindBinary, s, []NodeID{index, upper}, "<", "")}
		post = []NodeID{p.addNode(KindAssignment, s, []NodeID{index, one}, "+=", "")}
	}
	children := []NodeID{p.addNode(KindForInit, start, init, "", ""), p.addNode(KindForCond, start, cond, "", ""), p.addNode(KindForPost, start, post, "", ""), p.parseBlockForStatement()}
	if body := children[3]; item != NoNode && body != NoNode {
		node := &p.tree.Nodes[body]
		node.Children = append([]NodeID{item}, node.Children...)
	}
	loop := p.addNode(KindFor, start, children, "", "")
	if bound == NoNode {
		return loop
	}
	block := p.addNode(KindBlock, start, []NodeID{begin, bound, loop}, "", "")
	return p.addNode(KindExprStmt, start, []NodeID{block}, "", "")
}

// catch lowers to the existing exhaustive Result switch. The ok payload name
// cannot be spelled by user code. The err block must return or yield a value.
func (p *parser) catchV2(start int, expr NodeID) NodeID {
	s := p.currentFullIndex()
	p.advance()
	errName := p.parseName()
	failure := p.parseBlock()
	payload := "\x00v2_ok"
	path := p.addNode(KindPath, s, nil, payload, "")
	tail := p.addNode(KindTail, s, []NodeID{path}, "", "")
	success := p.addNode(KindBlock, s, []NodeID{tail}, "", "")
	arm := func(tag, name string, body NodeID) NodeID {
		label := p.addNode(KindPath, s, nil, tag, "")
		bind := p.addNode(KindPath, s, nil, name, "")
		pat := p.addNode(KindPattern, s, []NodeID{label, bind}, tag, "")
		return p.addNode(KindPattern, s, []NodeID{pat, body}, "arm", "")
	}
	return p.addNode(KindSwitch, start, []NodeID{expr, arm(".ok", payload, success), arm(".err", errName, failure)}, "", "")
}

// Use the same slot contract and path verifier for either FFI surface.
func (p *parser) ownershipV2(start int, mode, name string) NodeID {
	label := "ffi_" + mode
	tag := p.addNode(KindPath, start, nil, label, "")
	arg := p.addNode(KindPath, start, nil, name, "")
	return p.addNode(KindAttribute, start, []NodeID{tag, arg}, label, "")
}

// A bracket after a path is an index unless a complete argument list
// introduces a record literal. No symbol lookup is needed.
func (p *parser) recordArgsAhead() bool {
	depth := 0
	for i := 0; p.budget.ChargeWork(1); i++ {
		switch p.peekText(i) {
		case "[":
			depth++
		case "]":
			depth--
			if depth == 0 {
				return p.peekText(i+1) == "{"
			}
		case "", "{", "}":
			return false
		}
	}
	return false
}

// Both arms must parse. Selection takes place before name resolution.
func (p *parser) whenV2() NodeID {
	start := p.currentFullIndex()
	p.tree.HasWhen = true
	p.advance()
	p.expect("target")
	p.expect(".")
	key := p.parseName()
	if key == "has" {
		p.expect("(")
	} else {
		p.expect("==")
	}
	value := p.currentText()
	switch key + "." + value {
	case "has.sse2", "has.neon", "has.rv64gc", "arch.x86_64", "arch.aarch64", "arch.riscv64", "os.none", "env.elf", "os.linux", "os.windows", "os.darwin", "env.gnu", "env.msvc", "env.apple":
	default:
		p.rejectV2()
	}
	p.parseName()
	if key == "has" {
		p.expect(")")
	}
	children := []NodeID{p.parseBlockForStatement()}
	if p.match("else") {
		children = append(children, p.parseBlockForStatement())
	}
	return p.addNode(KindWhen, start, children, key, value)
}

// Feature and order names are compile-time tokens. Preserve their spans in
// the token stream but keep them out of ordinary binding resolution.
func (p *parser) hardwareCall(args []NodeID) []NodeID {
	callee, ok := p.tree.Node(args[0])
	if !ok || callee.Kind != KindPath {
		return args
	}
	count := 1
	switch {
	case callee.Text == "cpu::has":
		if len(args) != 2 {
			p.rejectV2()
			return args
		}
	case callee.Text == "atomic::new":
		return args
	case callee.Text == "atomic::compare_exchange":
		count = 2
	case strings.HasPrefix(callee.Text, "atomic::"):
	default:
		return args
	}
	if len(args) <= count {
		p.rejectV2()
		return args
	}
	end := len(args) - count
	for _, id := range args[end:] {
		token, ok := p.tree.Node(id)
		if !ok || token.Kind != KindPath || strings.Contains(token.Text, "::") {
			p.rejectV2()
			return args
		}
		callee.Text += "." + token.Text
	}
	p.tree.Nodes[args[0]] = callee
	return args[:end]
}

// Parallel bodies contain only direct calls. Nothing can return, release a
// capture or branch away between collecting the first job and joining it.
func (p *parser) parallelV2() []NodeID {
	start := p.currentFullIndex()
	p.advance()
	p.expect("{")
	var jobs []NodeID
	for !p.at("}") && !p.atKind(lexer.EOF) && !p.budget.Exhausted() {
		s := p.currentFullIndex()
		name := ""
		span := p.current().Span
		if !p.at("spawn") && p.atKind(lexer.Identifier) && p.peekText(1) == ":" {
			name, span = p.parseNameWithSpan()
			p.expect(":")
			if p.lastEndByte != p.current().Span.StartByte {
				p.rejectV2()
			}
			p.expect("=")
		}
		if !p.match("spawn") || len(jobs) >= parallel.MaxJobs {
			p.rejectV2()
			break
		}
		id := p.parseExpression(0, true)
		n, ok := p.tree.Node(id)
		if !ok || n.Kind != KindCall {
			p.rejectV2()
			break
		}
		p.expectStatementTerminator()
		p.tree.Nodes[id].Parallel = &parallel.Position{Scope: parallel.ScopeID(start + 1), Begin: len(jobs) == 0}
		if name == "" {
			jobs = append(jobs, p.addNode(KindExprStmt, s, []NodeID{id}, "", ""))
		} else {
			jobs = append(jobs, p.addNamedNode(KindBinding, s, []NodeID{id}, name, "let", span))
		}
	}
	if len(jobs) == 0 || !p.at("}") {
		p.rejectV2()
		p.synchronize("}")
		p.match("}")
		return nil
	}
	p.advance()
	last, ok := p.tree.Node(jobs[len(jobs)-1])
	if !ok {
		return nil
	}
	p.tree.Nodes[last.Children[0]].Parallel.Join = true
	return jobs
}
