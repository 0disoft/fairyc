package cabi

import (
	"slices"
	"testing"

	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/target"
)

func TestLP64D(t *testing.T) {
	spec, _ := target.Lookup(target.RISCV64LinuxGNU)
	e, err := New(spec)
	if err != nil {
		t.Fatal(err)
	}
	word := scalar("i64")
	pair := structure(field("a", word), field("b", word))
	big := structure(field("pair", pair), field("v", array(scalar("u8"), 8)))
	mixed := structure(field("i", word), field("x", scalar("f64")))
	p, err := e.Plan(Signature{Result: &big, Parameters: []layout.Type{word, word, word, word, word, word, pair, word, big}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Return.Kind != LocationIndirect || p.Return.HiddenPointerRegister != "a0" || p.Arguments[6].Kind != LocationSplit || !slices.Equal(p.Arguments[6].Registers, []Register{"a7"}) || p.Arguments[7].Kind != LocationStack || p.Arguments[8].Kind != LocationIndirect || len(p.Arguments[8].Registers) != 0 {
		t.Fatalf("bad split %+v", p)
	}
	p, err = e.Plan(Signature{Result: &mixed, Parameters: []layout.Type{mixed, pair, big}})
	if err != nil || !slices.Equal(p.Return.Registers, []Register{"a0", "fa0"}) || !slices.Equal(p.Arguments[0].Registers, p.Return.Registers) || !slices.Equal(p.Arguments[1].Registers, []Register{"a1", "a2"}) || !slices.Equal(p.Arguments[2].Registers, []Register{"a3"}) {
		t.Fatalf("mixed %v %+v", err, p)
	}
	fp := scalar("f64")
	p, err = e.Plan(Signature{Parameters: []layout.Type{fp, fp, fp, fp, fp, fp, fp, fp, mixed}})
	if err != nil || !slices.Equal(p.Arguments[8].Registers, []Register{"a0", "a1"}) {
		t.Fatalf("FP exhaustion %v %+v", err, p)
	}
	if _, err = e.Plan(Signature{Parameters: []layout.Type{array(word, 2)}}); err == nil {
		t.Fatal("accepted a standalone array")
	}
}
