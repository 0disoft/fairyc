package main

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type span = [2]int
type lexeme struct {
	text       string
	start, end int
}

var word = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*`)

func tokenize(src string) (out []lexeme) {
	for i := 0; i < len(src); {
		a := i
		switch {
		case strings.ContainsRune(" \r\t\n", rune(src[i])):
			i++
			continue
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\r' && src[i] != '\n' {
				i++
			}
			continue
		case strings.HasPrefix(src[i:], "/*"):
			i += 2
			for depth := 1; depth > 0; {
				must(i < len(src), "unterminated comment")
				if strings.HasPrefix(src[i:], "/*") {
					depth++
					i += 2
				} else if strings.HasPrefix(src[i:], "*/") {
					depth--
					i += 2
				} else {
					i++
				}
			}
			continue
		case src[i] == '"' || strings.HasPrefix(src[i:], "b\"") || strings.HasPrefix(src[i:], "c\""):
			if src[i] != '"' {
				i++
			}
			i++
			for i < len(src) && src[i] != '"' {
				if src[i] == '\\' {
					i++
				}
				i++
			}
			must(i < len(src), "string")
			i++
		default:
			i += max(1, len(word.FindString(src[i:])))
		}
		out = append(out, lexeme{src[a:i], a, i})
	}
	return
}

type decl struct {
	name                string
	ordinal, start, end int
}

func functions(src string) map[span]*decl {
	t := tokenize(src)
	r := map[span]*decl{}
	var current *decl
	ordinal, depth := 0, 0
	for i, x := range t {
		if depth == 0 && slices.Contains([]string{"module", "import", "fn", "struct", "enum", "resource", "const"}, x.text) {
			ordinal++
			if x.text == "fn" {
				name := t[i+2]
				must(identifier.MatchString(name.text) && t[i+3].text == "(", "function name")
				begin := x.start
				if i > 0 && t[i-1].text == "pub" {
					begin = t[i-1].start
				}
				current = &decl{name.text, ordinal, begin, 0}
				r[span{name.start, name.end}] = current
			}
		}
		if x.text == "{" {
			depth++
		} else if x.text == "}" {
			depth--
			must(depth >= 0, "braces")
			if depth == 0 && current != nil {
				current.end = x.end
				current = nil
			}
		}
	}
	must(depth == 0 && current == nil, "incomplete function")
	return r
}
func (t ir) fieldsMatch(s M, id int, types map[int]string) {
	n := t.get("N", id)
	fs := optionalRows(s["Fields"])
	must(len(fs) == n["field_count"], "field count")
	for i, x := range fs {
		d := t.get("D", n["field_start"]+i+1)
		sp := x["Span"].(M)
		start, end := number(sp, "StartByte"), number(sp, "EndByte")
		tokens := tokenize(t.src[start:end])
		name := tokens[len(tokens)-2]
		typ := types[d["type"]]
		if types == nil {
			typ = t.word("D", d["id"], "type")
		}
		must(d["owner"] == id && name.text == x["Name"] && start+name.start == d["start"] && start+name.end == d["end"] && typ == x["Type"], "field mismatch")
	}
}
func sortedLocals(xs []M) []M {
	slices.SortFunc(xs, func(a, b M) int { return bytes.Compare(encode(a["target"]), encode(b["target"])) })
	return xs
}

type treeReader struct {
	ir
	declarations map[span]*decl
	used, active map[string]bool
	owners       map[int]int
}

func (h treeReader) fetch(tag string, id int) fields {
	h.used[tag+fmt.Sprint(id)] = true
	return h.get(tag, id)
}
func (h treeReader) enter(tag string, id int) func() {
	k := tag + fmt.Sprint(id)
	must(!h.active[k], "cycle ", k)
	h.active[k] = true
	return func() { delete(h.active, k) }
}
func (h treeReader) scope(i, owner int) {
	must(i > 0 && h.owners[i] == 0, "reused scope")
	h.owners[i] = owner
}
func (h treeReader) identity(id int) []any {
	b := h.fetch("B", id)
	k := h.word("B", id, "kind")
	name := h.name(b)
	start, end := b["start"], b["end"]
	must(b["module_index"] == 0, "module")
	if k == "function" {
		d := h.declarations[span{start, end}]
		must(b["owner"] == 0 && b["scope"] == 0 && d != nil && d.name == name && d.ordinal == b["declaration"], b)
		return []any{k, name, start, end, 0, d.ordinal}
	}
	must((k == "parameter" || k == "let" || k == "var") && b["owner"] > 0 && b["declaration"] == 0 && h.word("B", b["owner"], "kind") == "function", b)
	if k != "parameter" {
		k = "local"
	}
	return []any{k, h.identity(b["owner"]), name, start, end}
}
func (h treeReader) edges(m fields, prefix string) []int {
	var values []int
	for i := range m[prefix+"_count"] {
		values = append(values, h.fetch("A", m[prefix+"_start"]+i)["value"])
	}
	return values
}
func (h treeReader) signature(m fields, i int) string {
	idx := m["signature_start"] + i
	h.fetch("T", idx)
	return h.word("T", idx, "type")
}
func (h treeReader) node(tag string, id, owner, loop int, scopes []int, header bool) M {
	if id == 0 {
		must(tag != "K", "missing block")
		return nil
	}
	defer h.enter(tag, id)()
	x := h.fetch(tag, id)
	k := h.word(tag, id, "kind")
	typ := h.word(tag, id, "type")
	op := h.word(tag, id, "operator")
	start, end := x["start"], x["end"]
	if header {
		tokens := tokenize(h.src[start:end])
		if len(tokens) > 0 && tokens[len(tokens)-1].text == ";" {
			end = start + tokens[len(tokens)-2].end
		}
	}
	v := M{"kind": k, "span": span{start, end}}
	call := func(tag string, id int) M { return h.node(tag, id, owner, loop, scopes, false) }
	expr := func(id int) M { return call("E", id) }
	current := scopes[len(scopes)-1]
	binding := x["binding"]
	if tag == "K" {
		must(x["owner"] == owner && x["parent_scope"] == current, x)
		h.scope(x["scope"], owner)
		scopes = append(scopes, x["scope"])
		delete(v, "kind")
		stmts := []M{}
		for _, i := range h.edges(x, "edge") {
			stmts = append(stmts, call("S", i))
		}
		v["statements"] = stmts
		v["tail"] = expr(x["tail"])
		return v
	}
	if tag == "S" {
		if k == "for" {
			current = x["scope"]
			h.scope(current, owner)
			scopes = append(scopes, current)
		}
		must(x["scope"] == current, x)
		switch k {
		case "binding":
			b := h.fetch("B", binding)
			must(b["owner"] == owner && b["scope"] == current, x)
			v["target"] = h.identity(binding)
			v["expression"] = expr(x["expression"])
		case "assignment":
			v["target"] = expr(x["target"])
			root := h.fetch("E", x["target"])
			for h.word("E", root["id"], "kind") == "field" {
				root = h.fetch("E", root["left"])
			}
			must(h.word("E", root["id"], "kind") == "reference" && h.word("B", root["binding"], "kind") == "var", x)
			v["operator"] = op
			v["expression"] = expr(x["expression"])
		case "return", "expression", "assert", "discard", "defer":
			e := expr(x["expression"])
			if k == "defer" {
				must(e["kind"] == "call" && e["type"] == "void", e)
			}
			v["expression"] = e
		case "while", "for":
			if k == "for" {
				v["initial"] = h.node("S", x["initial"], owner, loop, scopes, true)
				v["post"] = call("S", x["post"])
			}
			v["condition"] = expr(x["expression"])
			v["body"] = h.node("K", x["body"], owner, id, scopes, false)
		case "break", "continue":
			must(loop != 0 && x["loop_target"] == loop, x)
		default:
			panic(k)
		}
		return v
	}
	v["type"] = typ
	l, r := x["left"], x["right"]
	switch k {
	case "integer":
		s := h.word("E", id, "value")
		must(integerLiteral.MatchString(s), s)
		v["value"] = s
	case "boolean":
		v["value"] = x["boolean"] == 1
	case "reference":
		b := h.fetch("B", binding)
		must(b["owner"] == owner && slices.Contains(scopes, b["scope"]) && typ == h.word("B", binding, "type"), b)
		v["target"] = h.identity(binding)
	case "unary":
		v["operator"] = op
		v["child"] = expr(l)
	case "binary":
		v["operator"] = op
		v["left"] = expr(l)
		v["right"] = expr(r)
	case "call":
		b := h.fetch("B", binding)
		must(h.word("B", binding, "kind") == "function" && typ == h.word("B", binding, "type") && b["signature_count"] == x["edge_count"], x)
		v["target"] = h.identity(binding)
		args := []M{}
		for i, a := range h.edges(x, "edge") {
			child := expr(a)
			must(child["type"] == h.signature(b, i), child)
			args = append(args, child)
		}
		v["arguments"] = args
	case "block":
		v["block"] = call("K", x["block"])
	case "if":
		must(r == 0, x)
		v["condition"] = expr(l)
		v["then"] = call("K", x["block"])
		v["otherwise"] = expr(x["alternative"])
	case "construct":
		h.fetch("B", binding)
		must(h.word("B", binding, "kind") == "struct" && h.word("B", binding, "type") == typ, x)
		var shape fields
		for _, m := range h.data["N"] {
			if m["binding"] == binding {
				shape = m
			}
		}
		must(shape != nil && shape["field_count"] == x["edge_count"], x)
		seen := map[int]bool{}
		fields := []M{}
		for _, i := range h.edges(x, "edge") {
			init := h.fetch("E", i)
			key := init["binding"]
			must(h.word("E", i, "kind") == "initializer" && !seen[key], init)
			seen[key] = true
			d := h.fetch("D", key)
			child := expr(init["left"])
			must(d["owner"] == shape["id"] && h.word("E", i, "type") == h.word("D", key, "type") && child["type"] == h.word("D", key, "type"), d)
			fields = append(fields, M{"name": h.name(d), "expression": child})
		}
		v["fields"] = fields
	case "field":
		d := h.fetch("D", binding)
		child := expr(l)
		must(child["type"] == h.word("B", h.get("N", d["owner"])["binding"], "type") && typ == h.word("D", binding, "type"), d)
		v["child"] = child
		v["name"] = h.name(d)
	default:
		panic(k)
	}
	return v
}
func (t ir) candidateTree() []M {
	h := treeReader{t, functions(t.src), map[string]bool{}, map[string]bool{}, map[int]int{}}
	off := 0
	for _, id := range t.order["N"] {
		n := h.fetch("N", id)
		i := n["binding"]
		b := h.fetch("B", i)
		must(t.word("B", i, "kind") == "struct" && b["owner"] == 0 && b["scope"] == 0 && t.word("B", i, "type") == "main::"+t.name(b) && b["declaration"] == id-255 && n["field_start"] == off, n)
		for range n["field_count"] {
			off++
			must(h.fetch("D", off)["owner"] == id, n)
		}
	}
	must(off == len(t.data["D"]), "field total")
	result := []M{}
	for i := 1; i <= len(t.data["F"]); i++ {
		f := h.fetch("F", i)
		owner := f["binding"]
		b := h.fetch("B", owner)
		name := h.identity(owner)[1]
		h.scope(f["scope"], owner)
		params, locals := []M{}, []M{}
		must(f["parameter_count"] == b["signature_count"], "arity")
		for j, p := range h.edges(f, "parameter") {
			m := h.fetch("B", p)
			typ := h.word("B", p, "type")
			must(h.word("B", p, "kind") == "parameter" && m["owner"] == owner && m["scope"] == f["scope"] && typ == h.signature(b, j), m)
			params = append(params, M{"target": h.identity(p), "type": typ, "mutable": false})
		}
		for id, m := range t.data["B"] {
			k := t.word("B", id, "kind")
			if m["owner"] == owner && (k == "let" || k == "var") {
				locals = append(locals, M{"target": h.identity(id), "type": h.word("B", id, "type"), "mutable": k == "var"})
			}
		}
		result = append(result, M{"name": name, "span": span{f["start"], f["end"]}, "public": f["public"] == 1, "result": h.word("B", owner, "type"), "parameters": params, "locals": sortedLocals(locals), "body": h.node("K", f["body"], owner, 0, []int{f["scope"]}, false)})
	}
	for i, m := range t.data["B"] {
		k := h.word("B", i, "kind")
		if k != "function" && k != "struct" {
			must(h.owners[m["scope"]] == m["owner"] && m["owner"] != 0, m)
		}
	}
	for tag, arena := range t.data {
		for id := range arena {
			must(h.used[tag+fmt.Sprint(id)], "unused ", tag, id)
		}
	}
	return result
}

// Normalize the independent oracle's symbol IDs and expression wrappers to the
// same source identities as the candidate. Never resolve a name by spelling alone.
func oracleTree(f M, src string) []M {
	modules := rows(f["hir"].(M)["Modules"])
	must(len(modules) == 1, "module count")
	mod := modules[0]
	decls := functions(src)
	pos := func(x any) span {
		s := x.(M)
		a, b := number(s, "StartByte"), number(s, "EndByte")
		must(s["Source"] == mod["SourcePath"] && number(s, "Package") == 0 && 0 <= a && a < b && b <= len(src), s)
		return span{a, b}
	}
	fn := func(name string, x any) []any {
		p := pos(x)
		d := decls[p]
		must(d != nil && d.name == name, name)
		return []any{"function", name, p[0], p[1], 0, d.ordinal}
	}
	identity := func(id any) []any {
		s := f["symbols"].(M)[fmt.Sprint(id)].(M)
		must(number(s, "moduleIndex") == 0 && s["module"] == mod["Path"], s)
		if s["kind"] == "function" {
			return fn(str(s, "name"), s["declaration"])
		}
		path := strings.Split(str(s, "owner"), "::")
		owner := fn(path[len(path)-1], s["ownerDeclaration"])
		p := pos(s["declaration"])
		return []any{s["kind"], owner, s["name"], p[0], p[1]}
	}
	var expr, stmt, block func(any) M
	expr = func(x any) M {
		if x == nil {
			return nil
		}
		e := x.(M)
		k := str(e, "Kind")
		c := optionalRows(e["Children"])
		if k == "group" {
			must(len(c) == 1, k)
			return expr(c[0])
		}
		v := M{"kind": k, "type": e["Type"], "span": pos(e["Span"])}
		op := e["Operator"]
		if !truth(op) {
			op = e["Value"]
		}
		switch k {
		case "literal":
			v["kind"], v["value"] = "integer", e["Value"]
			if e["Type"] == "bool" {
				v["kind"], v["value"] = "boolean", e["Value"] == "true"
			}
		case "path":
			v["kind"], v["target"] = "reference", identity(e["Symbol"])
		case "prefix":
			v["kind"], v["operator"], v["child"] = "unary", op, expr(c[0])
		case "binary":
			v["operator"], v["left"], v["right"] = op, expr(c[0]), expr(c[1])
		case "call":
			args := []M{}
			for _, a := range c[1:] {
				args = append(args, expr(a))
			}
			v["target"], v["arguments"] = identity(e["Symbol"]), args
		case "block":
			v["block"] = block(e["Block"])
		case "if":
			v["condition"], v["then"], v["otherwise"] = expr(c[0]), block(c[1]["Block"]), nil
			if len(c) > 2 {
				v["otherwise"] = expr(c[2])
			}
		case "record":
			fs := []M{}
			var names []string
			if e["Fields"] != nil {
				names = stringsOf(e["Fields"])
			}
			must(len(names) == len(c), "field count")
			for i, n := range names {
				fs = append(fs, M{"name": n, "expression": expr(c[i])})
			}
			v["kind"], v["fields"] = "construct", fs
		case "field-expression":
			v["kind"], v["name"], v["child"] = "field", e["Value"], expr(c[0])
		default:
			panic(k)
		}
		return v
	}
	stmt = func(x any) M {
		if x == nil {
			return nil
		}
		s := x.(M)
		k := str(s, "Kind")
		v := M{"kind": k, "span": pos(s["Span"])}
		switch k {
		case "binding":
			v["target"], v["expression"] = identity(s["Binding"]), expr(s["Expression"])
		case "assignment":
			op := str(s, "Operator")
			if op != "=" {
				op = strings.TrimSuffix(op, "=")
			}
			v["operator"], v["target"], v["expression"] = op, expr(s["Target"]), expr(s["Expression"])
		case "for":
			loop := s["For"].(M)
			v["initial"], v["condition"], v["post"], v["body"] = stmt(loop["Initializer"]), expr(loop["Condition"]), stmt(loop["Post"]), block(loop["Body"])
		case "while":
			c := rows(s["Expression"].(M)["Children"])
			v["condition"], v["body"] = expr(c[0]), block(c[1]["Block"])
		case "break", "continue":
		default:
			if k == "expression-statement" {
				v["kind"] = "expression"
			}
			v["expression"] = expr(s["Expression"])
		}
		return v
	}
	block = func(x any) M {
		b := x.(M)
		ss := []M{}
		for _, s := range optionalRows(b["Statements"]) {
			ss = append(ss, stmt(s))
		}
		return M{"span": pos(b["Span"]), "statements": ss, "tail": expr(b["Tail"])}
	}
	vars := func(x any) []M {
		out := []M{}
		for _, p := range optionalRows(x) {
			out = append(out, M{"target": identity(p["Symbol"]), "type": p["Type"], "mutable": p["Mutable"]})
		}
		return out
	}
	out := []M{}
	for _, d := range rows(mod["Functions"]) {
		out = append(out, M{"name": d["Name"], "span": pos(d["Span"]), "public": d["Public"], "result": d["ResultType"], "parameters": vars(d["Parameters"]), "locals": sortedLocals(vars(d["Locals"])), "body": block(d["Body"])})
	}
	return out
}
func compareHIR(f, row M, nominal bool) {
	succeeds(row)
	src := string(unhex(str(f, "inputHex")))
	t := readIR("hir", str(row, "stdout"), src)
	actual, expected := t.candidateTree(), oracleTree(f, src)
	must(same(actual, expected), f["name"], actual, expected)
	if nominal {
		structs := optionalRows(rows(f["hir"].(M)["Modules"])[0]["Structs"])
		must(len(structs) == len(t.order["N"]), "struct count")
		for i, s := range structs {
			id := t.order["N"][i]
			n := t.get("N", id)
			b := n["binding"]
			must(t.word("B", b, "type") == s["Type"] && (n["public"] == 1) == s["Public"] && t.name(t.get("B", b)) == s["Name"], s)
			t.fieldsMatch(s, id, nil)
		}
	}
}
