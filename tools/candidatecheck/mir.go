package main

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"maps"
	"math/big"
	"regexp"
	"slices"
	"strings"
)

type fields map[string]int
type ir struct {
	src   string
	data  map[string]map[int]fields
	texts map[string]map[int]map[string]string
	order map[string][]int
}

func (t ir) get(tag string, id int) fields {
	m := t.data[tag][id]
	must(m != nil, "missing ", tag, id)
	return m
}
func (t ir) name(m fields) string                       { return t.src[m["start"]:m["end"]] }
func (t ir) word(tag string, id int, key string) string { return t.texts[tag][id][key] }
func (t ir) literal(id int) string                      { return t.word("O", id, "literal") }

var integerLiteral = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

func readIR(kind, stdout, source string) ir {
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(stdout, "\r\n", "\n"), "\n"), "\n")
	nominal := lines[0] == "fairyc.nominal-"+kind+"/v1"
	hir := kind == "hir"
	must(len(lines) >= 2 && (nominal || lines[0] == "fairyc.scalar-"+kind+"/v1") && lines[1] == "P\t0", "IR header")
	t := ir{source, map[string]map[int]fields{}, map[string]map[int]map[string]string{}, map[string][]int{}}
	schema := decode(resource("ir.json"))[kind].(M)
	for k := range schema {
		t.data[k] = map[int]fields{}
		t.texts[k] = map[int]map[string]string{}
	}
	for _, line := range lines[2:] {
		a := strings.Split(line, "\t")
		tag := a[0]
		keys := stringsOf(schema[tag])
		if nominal && !hir && tag == "O" {
			keys = append(keys, "argument_start", "argument_count")
		}
		must(len(a) == len(keys)+1 && (hir || nominal || tag != "N" && tag != "D"), line)
		m := fields{}
		txt := map[string]string{}
		for i, k := range keys {
			s := a[i+1]
			if k == "literal" || hir && (k == "kind" || k == "type" || k == "operator" || k == "value" && tag == "E") {
				txt[k] = s
			} else {
				v := asInt(s)
				must(v >= 0, line)
				m[k] = v
			}
		}
		id := m["id"]
		must(t.data[tag][id] == nil, line)
		if start, ok := m["start"]; ok {
			must(start < m["end"] && m["end"] <= len(source), line)
		}
		if hir {
			must(m["public"] <= 1 && m["boolean"] <= 1, line)
		}
		t.data[tag][id] = m
		t.texts[tag][id] = txt
		t.order[tag] = append(t.order[tag], id)
	}
	for tag, arena := range t.data {
		base := 1
		if tag == "A" || hir && tag == "T" || !hir && tag == "S" {
			base = 0
		}
		for id := range arena {
			if tag == "N" {
				must(id >= 256 && id <= 767, id)
			} else {
				must(id >= base && id-base < len(arena), tag, id)
			}
		}
	}
	if hir {
		must((len(t.data["N"]) > 0) == nominal, "nominal header")
		types := scalarTypes()
		types[0] = "invalid"
		types[8] = "callable"
		for id, m := range t.data["N"] {
			types[id] = "main::" + t.name(t.get("B", m["binding"]))
		}
		for _, tag := range []string{"B", "E", "T", "D"} {
			for _, m := range t.texts[tag] {
				v := m["type"]
				if tag == "D" || strings.HasPrefix(v, "nominal:") {
					m["type"] = types[asInt(strings.TrimPrefix(v, "nominal:"))]
					must(m["type"] != "", "unknown type")
				}
			}
		}
	}
	return t
}
func scalarTypes() map[int]string {
	return map[int]string{1: "i32", 2: "i64", 3: "u8", 4: "u32", 5: "usize", 6: "bool", 7: "void"}
}
func mask(op, typ int, unary bool) int {
	if op == 0 {
		return 16
	}
	if unary {
		if op == 2 {
			return 1
		}
		return 0
	}
	switch op {
	case 1, 2, 5:
		return 1
	case 6, 7:
		if typ == 1 || typ == 2 {
			return 6
		}
		return 2
	case 11:
		return 9
	case 12:
		return 8
	}
	return 0
}
func (t ir) validate() map[int]string {
	ops, edges, blocks := map[int]bool{}, map[int]bool{}, map[int]bool{}
	names := map[int]string{}
	valid := func(typ int) bool { return typ >= 1 && typ <= 6 || t.data["N"][typ] != nil }
	offset := 0
	for _, id := range t.order["N"] {
		n := t.get("N", id)
		must(n["binding"] > 0 && n["public"] <= 1 && n["field_start"] == offset, n)
		for range n["field_count"] {
			offset++
			d := t.get("D", offset)
			must(d["owner"] == id && valid(d["type"]), d)
		}
	}
	must(offset == len(t.data["D"]), "field offset")
	for id, m := range t.data["T"] {
		n := t.name(m)
		must(identifier.MatchString(n) && m["external"] == 0 && m["module"] == 0 && m["declaration"] > 0 && (valid(m["result"]) || m["result"] == 7), m)
		names[id] = "main::" + n
	}
	edge := func(i int) int { edges[i] = true; return t.get("A", i)["value"] }
	for fid, f := range t.data["F"] {
		local := func(id int, typ ...int) fields {
			m := t.get("L", id)
			must(m["function"] == fid && valid(m["type"]) && (len(typ) == 0 || m["type"] == typ[0]), m)
			return m
		}
		signature := func(target fields, start, count int, param bool) {
			must(count == target["signature_count"], target)
			for i := range count {
				m := local(edge(start+i), t.get("S", target["signature_start"]+i)["type"])
				must(!param || m["parameter"] == 1, m)
			}
		}
		target := t.get("T", f["target"])
		signature(target, f["parameter_start"], f["parameter_count"], true)
		for i := range f["local_count"] {
			local(f["local_start"] + i + 1)
		}
		for id, l := range t.data["L"] {
			if l["function"] == fid {
				must(id > f["local_start"] && id-f["local_start"] <= f["local_count"], id)
			}
		}
		pending := []int{f["entry"]}
		seen := map[int]bool{}
		for len(pending) > 0 {
			bid := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if seen[bid] {
				continue
			}
			must(bid > f["block_start"] && bid-f["block_start"] <= f["block_count"], bid)
			seen[bid] = true
			blocks[bid] = true
			b := t.get("B", bid)
			must(b["function"] == fid, b)
			last := 0
			for op := b["first"]; op != 0; {
				must(op > last && !ops[op], "operation chain")
				ops[op] = true
				x := t.get("O", op)
				k, typ, owner, l, r, a := x["kind"], x["type"], x["owner_type"], x["left"], x["right"], x["operator"]
				must(x["block"] == bid && x["function"] == fid && k >= 1 && k <= 8 && valid(owner), x)
				if k == 5 {
					must(x["result"] == 0 && op == b["last"] && b["kind"] == 4 && b["check"] == op, x)
				} else {
					local(x["result"], typ)
				}
				if k != 6 {
					must(x["argument_start"] == 0 && x["argument_count"] == 0, x)
				}
				switch {
				case k >= 6:
					must(t.literal(op) == "-" && x["payload_start"] == 0 && x["payload_end"] == 0 && x["boolean"] == 0, x)
					if k == 6 {
						n := t.get("N", typ)
						must(owner == typ && l == 0 && r == 0 && a == 0 && x["argument_count"] == n["field_count"], x)
						for j := range x["argument_count"] {
							local(edge(x["argument_start"]+j), t.get("D", n["field_start"]+j+1)["type"])
						}
					} else {
						d := t.get("D", a)
						local(l, d["owner"])
						must(owner == d["owner"], x)
						if k == 7 {
							must(typ == d["type"] && r == 0, x)
						} else {
							must(typ == owner, x)
							local(r, d["type"])
						}
					}
				case k == 1:
					must(l == 0 && r == 0 && a == 0 && owner == typ, x)
					if typ == 6 {
						must(t.literal(op) == "-" && x["boolean"] <= 1, x)
					} else {
						must(integerLiteral.MatchString(t.literal(op)) && x["payload_end"]-x["payload_start"] == len(t.literal(op)), x)
					}
				default:
					local(l, owner)
					if k >= 4 && r != 0 {
						local(r, owner)
					}
					switch k {
					case 2:
						must(owner == typ && r == 0 && a == 0, x)
					case 3:
						must(a >= 1 && a <= 4 && r == 0, x)
					case 4:
						expected := owner
						if a >= 13 {
							expected = 6
						}
						must(a >= 1 && a <= 18 && r != 0 && typ == expected, x)
					}
				}
				last = op
				op = x["next"]
			}
			must(last == b["last"], b)
			dst, alt := b["target"], b["alternative"]
			switch b["kind"] {
			case 1:
				must(dst == 0 && alt == 0, b)
				if target["result"] == 7 {
					must(b["value"] == 0, b)
				} else {
					local(b["value"], target["result"])
				}
			case 2:
				must(alt == 0, b)
				pending = append(pending, dst)
			case 3:
				local(b["value"], 6)
				must(b["type"] == 6 && dst != alt, b)
				pending = append(pending, dst, alt)
			case 4:
				x := t.get("O", b["check"])
				must(b["left"] == x["left"] && b["right"] == x["right"] && b["type"] == x["owner_type"] && b["operator"] == x["operator"], b)
				expected := mask(b["operator"], b["type"], b["right"] == 0)
				trap := t.get("B", alt)
				must(expected > 0 && b["trap_mask"] == expected && trap["kind"] == 6 && trap["trap_mask"] == expected && trap["first"] == 0, b)
				pending = append(pending, dst, alt)
			case 5:
				callee := t.get("T", b["callee"])
				signature(callee, b["argument_start"], b["argument_count"], false)
				must(alt == 0, b)
				if callee["result"] == 7 {
					must(b["destination"] == 0, b)
				} else {
					local(b["destination"], callee["result"])
				}
				pending = append(pending, dst)
			case 6, 7:
				must(dst == 0 && alt == 0 && (b["kind"] == 7 || b["trap_mask"] > 0), b)
			default:
				panic("unknown block")
			}
		}
		must(len(seen) == f["block_count"], "unreachable blocks")
	}
	must(len(ops) == len(t.data["O"]) && len(edges) == len(t.data["A"]) && len(blocks) == len(t.data["B"]), "unused MIR rows")
	return names
}
func bounds(typ int) (*big.Int, *big.Int, int) {
	bits := map[int]int{1: 32, 2: 64, 3: 8, 4: 32, 5: 64}[typ]
	must(bits > 0, "integer type")
	width := bits
	if typ <= 2 {
		width--
	}
	top := new(big.Int).Lsh(big.NewInt(1), uint(width))
	lo := big.NewInt(0)
	if typ <= 2 {
		lo.Neg(top)
	}
	return lo, new(big.Int).Sub(top, big.NewInt(1)), bits
}
func mathOp(op, typ int, x, y any, unary bool) any {
	if unary && op == 3 {
		return !x.(bool)
	}
	if op == 13 || op == 14 {
		return same(x, y) == (op == 13)
	}
	a := x.(*big.Int)
	v := new(big.Int)
	if unary {
		switch op {
		case 1:
			return a
		case 2:
			return v.Neg(a)
		case 4:
			v.Not(a)
			if typ > 2 {
				_, hi, _ := bounds(typ)
				v.And(v, hi)
			}
			return v
		}
	}
	b := y.(*big.Int)
	switch op {
	case 1:
		return v.Add(a, b)
	case 2:
		return v.Sub(a, b)
	case 5:
		return v.Mul(a, b)
	case 6:
		return v.Quo(a, b)
	case 7:
		return v.Rem(a, b)
	case 8:
		return v.And(a, b)
	case 9:
		return v.Or(a, b)
	case 10:
		return v.Xor(a, b)
	case 11, 12:
		must(b.IsUint64() && b.Uint64() < 64, "shift")
		if op == 11 {
			return v.Lsh(a, uint(b.Uint64()))
		}
		return v.Rsh(a, uint(b.Uint64()))
	case 15:
		return a.Cmp(b) < 0
	case 16:
		return a.Cmp(b) <= 0
	case 17:
		return a.Cmp(b) > 0
	case 18:
		return a.Cmp(b) >= 0
	}
	panic("arithmetic operator")
}
func checkOp(op, typ int, x, y any) int {
	if op == 0 {
		if x.(bool) {
			return 0
		}
		return 16
	}
	lo, hi, bits := bounds(typ)
	if op == 6 || op == 7 {
		b := y.(*big.Int)
		if b.Sign() == 0 {
			return 2
		}
		if typ <= 2 && x.(*big.Int).Cmp(lo) == 0 && b.Cmp(big.NewInt(-1)) == 0 {
			return 4
		}
	}
	if op == 11 || op == 12 {
		b := y.(*big.Int)
		if !b.IsUint64() || b.Uint64() >= uint64(bits) {
			return 8
		}
	}
	v := mathOp(op, typ, x, y, y == nil).(*big.Int)
	if v.Cmp(lo) < 0 || v.Cmp(hi) > 0 {
		return 1
	}
	return 0
}
func (t ir) interpret(names map[int]string, traceCalls bool) M {
	funcs := map[int]int{}
	entry := 0
	for id, m := range t.data["F"] {
		funcs[m["target"]] = id
		if names[m["target"]] == "main::main" {
			entry = id
		}
	}
	steps := 0
	var trace []byte
	var invoke func(int, []any, int) (any, int)
	invoke = func(fid int, args []any, depth int) (any, int) {
		must(depth < 64, "MIR call depth")
		f := t.get("F", fid)
		values := map[int]any{}
		for i, a := range args {
			values[t.get("A", f["parameter_start"]+i)["value"]] = a
		}
		if traceCalls && names[f["target"]] == "main::defer_trace" {
			must(len(args) == 1 && len(trace) < 4096, "trace")
			n := args[0].(*big.Int)
			must(n.IsUint64() && n.Uint64() <= 255, "trace byte")
			trace = append(trace, byte(n.Uint64()))
		}
		argsOf := func(m fields) []any {
			var a []any
			for i := range m["argument_count"] {
				a = append(a, values[t.get("A", m["argument_start"]+i)["value"]])
			}
			return a
		}
		for bid := f["entry"]; ; {
			steps++
			must(steps < 10000, "MIR steps")
			b := t.get("B", bid)
			for i := b["first"]; i != 0; {
				x := t.get("O", i)
				k, op, typ := x["kind"], x["operator"], x["type"]
				a, r := values[x["left"]], values[x["right"]]
				var v any
				switch k {
				case 1:
					if typ == 6 {
						v = x["boolean"] != 0
					} else {
						n, ok := new(big.Int).SetString(t.literal(i), 10)
						must(ok, i)
						v = n
					}
				case 2:
					v = a
				case 3, 4:
					v = mathOp(op, x["owner_type"], a, r, k == 3)
				case 5:
				case 6:
					m := map[int]any{}
					for j, a := range argsOf(x) {
						m[t.get("N", typ)["field_start"]+j+1] = a
					}
					v = m
				case 7:
					v = a.(map[int]any)[op]
				case 8:
					m := maps.Clone(a.(map[int]any))
					m[op] = r
					v = m
				}
				if k != 5 {
					must(v != nil, "undefined local")
					values[x["result"]] = v
				}
				i = x["next"]
			}
			switch b["kind"] {
			case 1:
				return values[b["value"]], 0
			case 2:
			case 3:
				if !values[b["value"]].(bool) {
					bid = b["alternative"]
					continue
				}
			case 4:
				code := checkOp(b["operator"], b["type"], values[b["left"]], values[b["right"]])
				if code != 0 {
					must(b["trap_mask"]&code != 0, "wrong trap")
					return nil, code
				}
			case 5:
				v, code := invoke(funcs[b["callee"]], argsOf(b), depth+1)
				if code != 0 {
					return nil, code
				}
				if b["destination"] != 0 {
					values[b["destination"]] = v
				}
			default:
				panic("unexpected terminal")
			}
			bid = b["target"]
		}
	}
	v, code := invoke(entry, nil, 0)
	r := M{"Kind": "return", "Value": v, "TrapCategory": ""}
	if code != 0 {
		r["Kind"] = "trap"
		r["Value"] = 0
		r["TrapCategory"] = map[int]string{1: "integer-overflow", 2: "division-by-zero", 4: "signed-division-overflow", 8: "invalid-shift", 16: "assertion-failed"}[code]
	}
	if traceCalls {
		r["Stdout"] = nil
		if len(trace) > 0 {
			r["Stdout"] = base64.StdEncoding.EncodeToString(trace)
		}
	}
	return r
}
func unhex(s string) []byte { b, e := hex.DecodeString(s); check(e); return b }
func optionalRows(x any) []M {
	if x == nil {
		return nil
	}
	return rows(x)
}
func compareMIR(f, row M, nominal bool) {
	succeeds(row)
	src := string(unhex(str(f, "inputHex")))
	t := readIR("mir", str(row, "stdout"), src)
	names := t.validate()
	types := scalarTypes()
	program := f["program"].(M)
	if nominal {
		structs := rows(program["StructTypes"])
		slices.SortStableFunc(structs, func(a, b M) int { return number(a["Span"].(M), "StartByte") - number(b["Span"].(M), "StartByte") })
		must(len(structs) == len(t.order["N"]), "struct count")
		for i, s := range structs {
			types[t.order["N"][i]] = str(s, "Type")
		}
		for i, s := range structs {
			t.fieldsMatch(s, t.order["N"][i], types)
		}
	}
	expected := map[string]M{}
	for _, m := range rows(program["Functions"]) {
		expected[str(m, "Name")] = m
	}
	must(len(names) == len(expected), "functions")
	for _, m := range t.data["F"] {
		target := t.get("T", m["target"])
		x := expected[names[m["target"]]]
		span := x["Span"].(M)
		must(m["start"] == number(span, "StartByte") && m["end"] == number(span, "EndByte") && types[target["result"]] == x["ResultType"], "signature")
		var params []string
		if x["ParameterTypes"] != nil {
			params = stringsOf(x["ParameterTypes"])
		}
		must(len(params) == target["signature_count"], "arity")
		for i, p := range params {
			must(types[t.get("S", target["signature_start"]+i)["type"]] == p, "parameter type")
		}
	}
	actual := t.interpret(names, f["traceCalls"] == true)
	for k, v := range actual {
		must(same(v, f["outcome"].(M)[k]), fmt.Sprint(f["name"], actual, f["outcome"]))
	}
	must(f["outcomeOrigin"] == "go-mir-interpreter", "outcome provenance")
	if !nominal {
		must(!truth(f["referenceExecutionError"]) && !truth(f["referenceOutcome"]), "reference error")
	}
	row["mirObservation"] = actual
	row["outcomeOrigin"] = "go-mir-interpreter"
}
func truth(x any) bool {
	switch v := x.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case M:
		return len(v) > 0
	case float64:
		return v != 0
	}
	return true
}
