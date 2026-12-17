package main

import (
	"fmt"
	"slices"
	"strings"
)

var fileSpec = decode(resource("filecli.json"))

func sourceSpan(x any) span { s := x.(M); return span{number(s, "StartByte"), number(s, "EndByte")} }
func messages(table, msg string) []string {
	a := fileSpec[table].(M)[msg]
	if a == nil {
		return nil
	}
	return stringsOf(a)
}
func checkSemantic(f, m M, kind, p, src, logical string) {
	msg, pos := fileDiagnostic(m, p, src)
	table := map[string]string{"types": "codes", "modules": "categories", "hir": "DIAGNOSTIC_MESSAGES"}[kind]
	codes := messages(table, msg)
	if kind == "types" {
		must(msg == f["message"], m)
	}
	if kind == "hir" {
		must(f["hir"] == nil, f["name"])
	}
	matched := false
	for _, d := range optionalRows(f["diagnostics"]) {
		if !slices.Contains(codes, str(d, "Code")) {
			continue
		}
		matched = true
		spans := []M{d["Primary"].(M)}
		if kind == "modules" && d["Code"] == "E0102" {
			for _, r := range optionalRows(d["Related"]) {
				spans = append(spans, r["Span"].(M))
			}
		}
		for _, s := range spans {
			b := sourceSpan(s)
			if kind == "modules" {
				if s["Source"] == logical && pos[0] < b[1] && b[0] < pos[1] {
					return
				}
			} else if b == pos {
				return
			}
		}
	}
	for _, u := range optionalRows(f["unsupported"]) {
		b := sourceSpan(u["Span"])
		if kind == "types" && !matched && b == pos {
			return
		}
		if kind != "hir" {
			continue
		}
		feature := str(u, "Feature")
		for _, prefix := range messages("UNSUPPORTED_MESSAGES", msg) {
			if strings.HasPrefix(feature, prefix) && b == pos {
				return
			}
		}
		if msg == "unsupported name-check syntax" && strings.HasPrefix(feature, "type ") {
			for _, d := range functions(src) {
				if d.start <= b[0] && b[0] < b[1] && b[1] <= d.end && pos == (span{d.start, d.end}) {
					return
				}
			}
		}
	}
	panic(fmt.Sprint("unexpected diagnostic ", f["name"], m))
}
func checkBindings(out, src string, f M) int {
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(out, "\r\n", "\n"), "\n"), "\n")
	must(lines[0] == "record\tid\tkind\tstart\tend\tscope\towner\ttarget", lines[0])
	type symbol struct {
		k                  string
		a, b, scope, owner int
	}
	symbols := map[int]symbol{}
	refs := map[int][3]int{}
	have, want := []string{}, []string{}
	for _, line := range lines[1:] {
		z := strings.Split(line, "\t")
		must(len(z) == 8, line)
		id, a, b, scope, owner, target := asInt(z[1]), asInt(z[3]), asInt(z[4]), asInt(z[5]), asInt(z[6]), asInt(z[7])
		must(0 <= a && a < b && b <= len(src), line)
		if z[0] == "symbol" {
			must(id == len(symbols)+1 && target == 0, line)
			symbols[id] = symbol{z[2], a, b, scope, owner}
			have = append(have, fmt.Sprintln(z[2], a, b))
		} else {
			_, dup := refs[id]
			must(!dup && z[0] == "reference" && z[2] == "name" && scope == 0 && owner == 0, line)
			refs[id] = [3]int{a, b, target}
		}
	}
	for _, x := range symbols {
		if x.k == "function" || x.k == "struct" {
			must(x.scope == 0 && x.owner == 0, x)
		} else {
			must(x.scope > 0 && symbols[x.owner].k == "function", x)
		}
	}
	for _, x := range optionalRows(f["symbols"]) {
		want = append(want, fmt.Sprintln(x["kind"], x["start"], x["end"]))
	}
	for _, v := range refs {
		x := symbols[v[2]]
		must(src[v[0]:v[1]] == src[x.a:x.b], v)
		k := x.k
		if strings.HasPrefix(k, "local-") {
			k = "local"
		}
		have = append(have, fmt.Sprintln(v[0], v[1], x.a, x.b, k))
	}
	for _, x := range optionalRows(f["resolutions"]) {
		want = append(want, fmt.Sprintln(x["start"], x["end"], x["targetStart"], x["targetEnd"], x["targetKind"]))
	}
	slices.Sort(have)
	slices.Sort(want)
	must(slices.Equal(have, want), have, want)
	return len(refs)
}
func expectedLine(path, src, msg string, pos span) string {
	l, c := where(src, pos[0])
	return fmt.Sprintf("%s:%d:%d: error: %s (bytes %d..%d)", path, l, c, msg, pos[0], pos[1])
}
func compareErrors(m M, errors []M, p, src string, syntax bool) {
	rejected(m)
	want := []string{}
	for _, e := range errors {
		if syntax {
			want = append(want, expectedLine(p, src, str(e, "message"), span{number(e, "start"), number(e, "end")}))
		} else {
			want = append(want, expectedLine(p, src, str(e, "Code"), sourceSpan(e["Span"])))
		}
	}
	got := strings.Split(strings.TrimSuffix(strings.ReplaceAll(str(m, "stderr"), "\r\n", "\n"), "\n"), "\n")
	if !syntax {
		slices.Sort(got)
		slices.Sort(want)
	}
	must(slices.Equal(got, want), got, want)
}
func compareTokens(f, m M, p, src string) string {
	if truth(f["diagnostics"]) && f["name"] != "output-limit" {
		compareErrors(m, rows(f["diagnostics"]), p, src, false)
		return "diagnosticCases"
	}
	kinds, trivia := stringsOf(fileSpec["KINDS"]), stringsOf(fileSpec["TRIVIA"])
	var out strings.Builder
	out.WriteString(str(fileSpec, "HEADER"))
	pos := 0
	tokens := rows(f["tokens"])
	eof := false
	for _, t := range tokens {
		k := kinds[number(t, "kind")]
		a, b := number(t, "start"), number(t, "end")
		must(!eof && a == pos && a <= b && b <= len(src) && string(unhex(str(t, "rawHex"))) == src[a:b], t)
		eof = k == "eof"
		must(eof && a == b && b == len(src) || !eof && a < b, t)
		pos = b
		fmt.Fprintf(&out, "%s\t%s\t%d\t%d\t%s\t%s\n", k, trivia[number(t, "trivia")], a, b, t["rawHex"], t["cookedHex"])
	}
	must(eof, "missing EOF")
	if f["name"] == "output-limit" {
		must(out.Len() > 1048576, "short fixture")
		exactCLI(m, 2, "", "error: output limit (1048576 bytes)\n")
		return "limitCases"
	}
	exactCLI(m, 0, out.String(), "")
	return "accepted"
}
func compareDecls(f, m M, p, src string) string {
	switch f["outcome"] {
	case "pass":
		var out strings.Builder
		out.WriteString(str(fileSpec, "DECLARATION_HEADER"))
		for _, d := range rows(f["records"]) {
			a, b := number(d, "start"), number(d, "end")
			i, j := number(d, "nameStart"), number(d, "nameEnd")
			must(a >= 0 && a < b && b <= len(src) && src[i:j] == d["name"], d)
			fmt.Fprintf(&out, "%s\t%s\t%d\t%d\t%d\t%d\n", d["kind"], d["name"], a, b, i, j)
		}
		exactCLI(m, 0, out.String(), "")
		return "accepted"
	case "syntax":
		compareErrors(m, rows(f["goldens"]), p, src, true)
		return "syntaxErrors"
	case "lexical":
		compareErrors(m, rows(f["lexical"]), p, src, false)
		return "lexicalErrors"
	case "limit":
		exactCLI(m, 2, "", "error: parser limit\n")
		return "limits"
	}
	panic(f["name"])
}
