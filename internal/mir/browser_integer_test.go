package mir

import "testing"

func TestUSizeImmediateWidth(t *testing.T) {
	op := Operand{Kind: OperandUSize, U64: 1 << 32}
	for _, block := range []Block{
		{Operations: []Operation{{Operands: []Operand{op}}}},
		{Terminator: Terminator{ReturnValue: op}},
		{Terminator: Terminator{SwitchOperands: []Operand{op}}},
		{Terminator: Terminator{Arguments: []Operand{op}}},
	} {
		p := Program{USizeBits: 32, Functions: []Function{{Blocks: []Block{block}}}}
		if Clone(p).ValidUSizeOperands() {
			t.Fatal("out-of-range operand survived cloning")
		}
		if failures := Verify(p); len(failures) == 0 || failures[0].Code != CodeAdmission {
			t.Fatal(failures)
		}
		p.USizeBits = 64
		if !p.ValidUSizeOperands() {
			t.Fatal("wrong native width")
		}
	}
}
