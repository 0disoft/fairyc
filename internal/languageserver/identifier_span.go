package languageserver

import (
	"bytes"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/lexer"
	"github.com/0disoft/fairyc/internal/source"
)

type tokenSpan struct{ start, end int }

func identifierSpan(text []byte, span tokenSpan) bool {
	if span.start < 0 || span.end > len(text) || span.start >= span.end {
		return false
	}
	if (span.start > 0 && identifierByte(text[span.start-1])) || (span.end < len(text) && identifierByte(text[span.end])) {
		return false
	}
	for _, b := range text[span.start:span.end] {
		if !identifierByte(b) {
			return false
		}
	}
	return true
}

// A resolution can include a module qualifier. Both rename and semantic
// tokens need the final name in the source, excluding the qualifier.
func resolvedNameSpan(text []byte, use hir.Span, name string, v2 bool) (tokenSpan, bool) {
	end := use.EndByte
	if len(name) == 0 || end < len(name) || end > len(text) {
		return tokenSpan{}, false
	}
	start := end - len(name)
	if start < use.StartByte || string(text[start:end]) != name {
		return tokenSpan{}, false
	}
	if start != use.StartByte && !qualifiedUse(text, use.StartByte, start, v2) {
		return tokenSpan{}, false
	}
	return tokenSpan{start, end}, true
}

func qualifiedUse(text []byte, from, start int, v2 bool) bool {
	if from < 0 || from >= start || start > len(text) {
		return false
	}
	prefix := bytes.TrimSpace(text[from:start])
	if bytes.HasSuffix(prefix, []byte("::")) || v2 && bytes.HasSuffix(prefix, []byte(".")) {
		return true
	}
	// Comments may separate the path operator from the name.
	if !bytes.Contains(prefix, []byte("/")) {
		return false
	}
	tokens := lexer.Lex(source.NewFile("", prefix), source.NewBudget(source.DefaultLimits(), len(prefix)))
	if len(tokens.Diagnostics) != 0 {
		return false
	}
	for i := len(tokens.Tokens) - 1; i >= 0; i-- {
		t := tokens.Tokens[i]
		if t.Kind != lexer.EOF && t.Kind != lexer.Trivia {
			op := t.Text(prefix)
			return op == "::" || v2 && op == "."
		}
	}
	return false
}
