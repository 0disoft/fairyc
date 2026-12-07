// Package lexer converts immutable Fairy C source bytes into a trivia-preserving token stream.
package lexer

import (
	"slices"

	"github.com/0disoft/fairyc/internal/diagnostic"
)

// Kind classifies a raw source token without discarding its original byte span.
type Kind uint8

const (
	Invalid Kind = iota
	EOF
	Trivia
	Identifier
	Keyword
	Integer
	Float
	String
	ByteString
	CString
	Symbol
)

// TriviaKind preserves the raw trivia role without turning documentation comments into grammar
// tokens. None is required for every non-trivia token.
type TriviaKind uint8

const (
	TriviaNone TriviaKind = iota
	TriviaPreamble
	TriviaWhitespace
	TriviaLineComment
	TriviaBlockComment
	TriviaDocumentationLine
)

// Token refers into Result.Source. Cooked is populated only for literal tokens.
type Token struct {
	Kind   Kind
	Trivia TriviaKind
	Span   diagnostic.Span
	Cooked string
}

// Text returns the token's exact original source spelling.
func (t Token) Text(source []byte) string {
	if !t.Span.Valid(len(source)) {
		return ""
	}
	return string(source[t.Span.StartByte:t.Span.EndByte])
}

// Result owns one immutable byte snapshot and every token that accounts for it.
type Result struct {
	Source      []byte
	Tokens      []Token
	Diagnostics []diagnostic.Diagnostic
}

// Reconstruct copies the source bytes covered by the contiguous token stream.
func (r Result) Reconstruct() ([]byte, bool) {
	end, ok := r.coveredPrefix()
	if !ok {
		return nil, false
	}
	reconstructed := make([]byte, end, len(r.Source))
	copy(reconstructed, r.Source[:end])
	return reconstructed, end == len(r.Source)
}

// MatchesSource verifies full token coverage and exact source bytes without reconstructing a copy.
func (r Result) MatchesSource(expected []byte) bool {
	end, ok := r.coveredPrefix()
	return ok && end == len(r.Source) && slices.Equal(r.Source, expected)
}

func (r Result) coveredPrefix() (int, bool) {
	position := 0
	for _, token := range r.Tokens {
		if token.Kind == EOF {
			continue
		}
		if token.Span.StartByte != position || !token.Span.Valid(len(r.Source)) {
			return 0, false
		}
		position = token.Span.EndByte
	}
	return position, true
}

// LiteralKind is the manifest-facing literal class.
func LiteralKind(kind Kind) string {
	switch kind {
	case Integer:
		return "integer"
	case Float:
		return "float"
	case String:
		return "string"
	case ByteString:
		return "byte-string"
	case CString:
		return "c-string"
	case Keyword:
		return "keyword"
	default:
		return ""
	}
}
