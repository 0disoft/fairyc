package semantic

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
)

func TestOwnershipTracesSharedExit(t *testing.T) {
	text := []byte("a\r\nb\n\nc\n}")
	a := hir.Span{Source: "main.fy", StartByte: 0, EndByte: 1}
	b := hir.Span{Source: "main.fy", StartByte: 3, EndByte: 4}
	exit := hir.Span{Source: "main.fy", StartByte: 8, EndByte: 9}
	uses := []OwnershipUse{
		{At: a, Declaration: a, Action: "acquire"},
		{At: b, Declaration: b, Action: "acquire"},
		{At: exit, Declaration: a, Action: "cleanup edge"},
		{At: exit, Declaration: b, Action: "cleanup edge"},
	}
	check := func() {
		got := OwnershipTraces(text, uses, []hir.Span{b, a})
		if got[a] != "\nacquire main.fy:1\ncleanup edge main.fy:5" || got[b] != "\nacquire main.fy:2\ncleanup edge main.fy:5" {
			t.Fatal(got)
		}
	}
	check()
	uses[0], uses[1] = uses[1], uses[0]
	check()
}

func BenchmarkOwnershipTracesSharedExit(b *testing.B) {
	text := bytes.Repeat([]byte("123456789012345\n"), 65536)
	decls := make([]hir.Span, 512)
	uses := make([]OwnershipUse, 2*len(decls))
	exit := hir.Span{Source: "main.fy", StartByte: len(text) - 2, EndByte: len(text) - 1}
	for i := range decls {
		start := len(text) - 16384 + i*24
		decls[i] = hir.Span{Source: "main.fy", StartByte: start, EndByte: start + 3}
		uses[i] = OwnershipUse{Declaration: decls[i], At: decls[i], Action: "acquire"}
		uses[len(decls)+i] = OwnershipUse{Declaration: decls[i], At: exit, Action: "cleanup edge"}
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(OwnershipTraces(text, uses, decls)) != len(decls) {
			b.Fatal("missing trace")
		}
	}
}
