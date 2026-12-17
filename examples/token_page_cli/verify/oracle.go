package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

type result struct {
	code     int
	out, err string
}
type token struct {
	kind, text string
	offset     int
	value      int64
}

var lex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*|^[0-9]+|^[+=;*()]|^[ \t\r\n]+`)
var breaks = regexp.MustCompile(`\r\n|\r|\n`)

const usage = "usage: token-page-cli [ASCII-source]\n"

func oracle(args []string, label, source string) (answer result) {
	eval := label != "" || len(args) == 2 && args[0] == "--eval"
	if label == "" {
		if len(args) > 1 && !eval || len(args) == 1 && (args[0] == "--eval" || args[0] == "--eval-file") {
			return result{2, "", usage}
		}
		source = "price = 4000000000 + fee; other = 7;"
		if len(args) > 0 {
			source = args[len(args)-1]
		}
		label = "<argument>"
	}
	if len(source) > 4095 {
		return result{2, "", "error: input limit (4095 UTF-8 bytes)\n"}
	}
	if len(args) == 1 && args[0] == "--help" {
		return result{0, usage + "       token-page-cli --eval <ASCII-source>\n       token-page-cli --eval-file <path>\n", ""}
	}
	defer func() {
		if v := recover(); v != nil {
			if r, ok := v.(result); ok {
				answer = r
			} else {
				panic(v)
			}
		}
	}()
	fail := func(pos int, msg string) {
		if !eval {
			panic(result{2, "", "error: " + msg + "\n"})
		}
		lines := breaks.Split(source[:pos], -1)
		panic(result{2, "", fmt.Sprintf("%s:%d:%d: error: %s\n", label, len(lines), len(lines[len(lines)-1])+1, msg)})
	}
	var tokens []token
	for pos := 0; pos < len(source); {
		s := lex.FindString(source[pos:])
		if s != "" && strings.ContainsRune(" \t\r\n", rune(s[0])) {
			pos += len(s)
			continue
		}
		if len(tokens) == 128 {
			fail(pos, "token limit (128)")
		}
		if s == "" || !eval && strings.Contains("*()", s) {
			fail(pos, "invalid ASCII input")
		}
		t := token{kind: s, text: s, offset: pos}
		if s[0] >= '0' && s[0] <= '9' {
			t.kind = "number"
			for i, ch := range s {
				n := int64(ch - '0')
				if t.value > (math.MaxInt64-n)/10 {
					fail(pos+i, "integer overflow")
				}
				t.value = t.value*10 + n
			}
		} else if !strings.Contains("+=;*()", s) {
			t.kind = "identifier"
		}
		tokens = append(tokens, t)
		pos += len(s)
	}
	var out strings.Builder
	if !eval {
		end := len(tokens)
		for i, t := range tokens {
			if t.kind == ";" {
				end = i + 1
				break
			}
		}
		for _, prefix := range []string{"", "first_"} {
			ids, nums, sum := 0, 0, int64(0)
			for _, t := range tokens {
				if t.kind == "identifier" {
					ids++
				}
				if t.kind == "number" {
					nums++
				}
				if sum > math.MaxInt64-t.value {
					fail(t.offset, "sum overflow")
				}
				sum += t.value
			}
			fmt.Fprintf(&out, "%stokens\t%d\n%sidentifiers\t%d\n%snumbers\t%d\n%ssum\t%d\n", prefix, len(tokens), prefix, ids, prefix, nums, prefix, sum)
			tokens = tokens[:end]
		}
		return result{0, out.String(), ""}
	}
	env := map[string]int64{}
	var order []string
	peek := func() token {
		if len(tokens) == 0 {
			return token{offset: len(source)}
		}
		return tokens[0]
	}
	take := func(k string) token {
		t := peek()
		if t.kind != k {
			fail(t.offset, "invalid evaluation syntax")
		}
		tokens = tokens[1:]
		return t
	}
	var expression func(int) int64
	primary := func(depth int) int64 {
		t := peek()
		switch t.kind {
		case "number":
			return take("number").value
		case "identifier":
			v, ok := env[take("identifier").text]
			if !ok {
				fail(t.offset, "undefined variable")
			}
			return v
		case "(":
			if depth == 16 {
				fail(t.offset, "parenthesis limit (16)")
			}
			take("(")
			v := expression(depth + 1)
			take(")")
			return v
		}
		fail(t.offset, "invalid evaluation syntax")
		return 0
	}
	product := func(depth int) int64 {
		v := primary(depth)
		for peek().kind == "*" {
			op := take("*")
			b := primary(depth)
			if b > 0 && v > math.MaxInt64/b {
				fail(op.offset, "evaluation overflow")
			}
			v *= b
		}
		return v
	}
	expression = func(depth int) int64 {
		v := product(depth)
		for peek().kind == "+" {
			op := take("+")
			b := product(depth)
			if v > math.MaxInt64-b {
				fail(op.offset, "evaluation overflow")
			}
			v += b
		}
		return v
	}
	for len(tokens) > 0 {
		name := take("identifier")
		take("=")
		v := expression(0)
		take(";")
		if _, ok := env[name.text]; !ok {
			if len(env) == 16 {
				fail(name.offset, "variable limit (16)")
			}
			order = append(order, name.text)
		}
		env[name.text] = v
	}
	for _, name := range order {
		fmt.Fprintf(&out, "%s\t%d\n", name, env[name])
	}
	return result{0, out.String(), ""}
}
