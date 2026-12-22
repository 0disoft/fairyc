package repair

import (
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

func TestRejectChangedExecutionWitness(t *testing.T) {
	file := hir.Span{Source: "main.fy"}
	d := semantic.Diagnostic{Code: "E7103", Primary: hir.Span{Source: "other.fy", StartByte: 1, EndByte: 8}, ExecutionViolation: "alloc via tick -> reserve"}
	before := []semantic.Diagnostic{{Code: "E1006"}, d}
	fix := Insertion{At: 1, Text: "view "}
	if !Preserves(before, 0, []semantic.Diagnostic{d}, file, fix) {
		t.Fatal("unchanged violation rejected")
	}
	d.ExecutionViolation = "wait via tick -> join"
	if Preserves(before, 0, []semantic.Diagnostic{d}, file, fix) {
		t.Fatal("different witness accepted")
	}
}
