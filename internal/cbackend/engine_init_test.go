package cbackend

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func TestEngineInitializer(t *testing.T) {
	record := hir.ParseType("Workspace")
	array := hir.FixedArray(hir.TypeI32, 2)
	item := mir.Operand{Kind: mir.OperandLocal, Local: 0}
	zero := mir.Operand{Kind: mir.OperandI32}
	body := []mir.Block{
		{ID: 0, Terminator: mir.Terminator{Kind: mir.TerminatorCall, Callee: 1, DestinationLocal: 0, Successors: []mir.BlockID{1}}},
		{ID: 1, Operations: []mir.Operation{
			{Kind: mir.OperationArrayConstruct, Type: array, DestinationLocal: 1, Operands: []mir.Operand{item, item}},
			{Kind: mir.OperationArrayConstruct, Type: array, DestinationLocal: 2, Operands: []mir.Operand{zero, zero}},
			{Kind: mir.OperationStructConstruct, Type: record, DestinationLocal: 3, Operands: []mir.Operand{{Kind: mir.OperandLocal, Local: 1}, {Kind: mir.OperandLocal, Local: 2}}},
		}, Terminator: mir.Terminator{Kind: mir.TerminatorReturn, ReturnValue: mir.Operand{Kind: mir.OperandLocal, Local: 3}}},
	}
	plan := emissionAnalysis{
		functions: []mir.Function{{ResultType: record, Blocks: body}, {Symbol: 1, ResultType: hir.TypeI32}},
		bySymbol:  map[hir.SymbolID]int{1: 1}, structByType: map[hir.Type]int{record: 0},
		structTypes: []structCType{{definition: mir.StructType{Type: record, Fields: []mir.StructField{{Type: array}, {Type: array}}}}},
	}
	code := plan.engineInitializer(0)
	if strings.Count(code, "fy_fn_1()") != 1 || !strings.Contains(code, "i<2; ++i) dst->f_0.data[i] = item_0;") || !strings.Contains(code, "memset(&dst->f_1, 0, sizeof dst->f_1);") {
		t.Fatal(code)
	}
	fallback := func() {
		t.Helper()
		if got := plan.engineInitializer(0); got != "" {
			t.Fatal(got)
		}
	}
	body[1].Operations[0].Operands[1] = zero
	fallback()
	body[1].Operations[0].Operands[1] = item
	body[0].Terminator.Successors[0] = 0
	fallback()
	body[0].Terminator.Successors[0] = 1
	body[0].Terminator.ForeignABI = "C"
	fallback()
}
