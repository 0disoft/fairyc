package mir

import (
	"reflect"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
)

func TestExecutionIndirectTrace(t *testing.T) {
	call := hir.Span{Source: "main.fy", StartByte: 13, EndByte: 25}
	indirect := hir.Span{Source: "helper.fy", StartByte: 3, EndByte: 8}
	p := Program{Functions: []Function{
		{Symbol: 1, Name: "entry", Execution: "frame.update", Blocks: []Block{{Terminator: Terminator{Kind: TerminatorCall, Callee: 2, Span: call}}}},
		{Symbol: 2, Name: "helper", Execution: "private", Blocks: []Block{{Terminator: Terminator{Kind: TerminatorClosureCall, Span: indirect}}}},
	}}
	r := ExecutionReports(p)[0]
	if r.Forbidden != "unknown" || !reflect.DeepEqual(r.Path, []string{"entry", "helper"}) || !reflect.DeepEqual(r.Trace, []ExecutionSite{{"execution-call", call}, {"execution-indirect", indirect}}) {
		t.Fatal(r)
	}
}

func TestExecutionCycleSkipsTerminatingCallees(t *testing.T) {
	call := func(to hir.SymbolID) Block {
		return Block{Terminator: Terminator{Kind: TerminatorCall, Callee: to, Span: hir.Span{Source: "x.fy", StartByte: int(to), EndByte: int(to) + 1}}}
	}
	p := Program{Functions: []Function{
		{Symbol: 1, Name: "tick", Execution: "kernel.irq", Blocks: []Block{call(2), call(3)}},
		{Symbol: 2, Name: "leaf", Execution: "private"},
		{Symbol: 3, Name: "next", Execution: "private", Blocks: []Block{call(4)}},
		{Symbol: 4, Name: "last", Execution: "private", Blocks: []Block{call(3)}},
	}}
	r := ExecutionReports(p)[0]
	if r.Forbidden != "recursion" || !reflect.DeepEqual(r.Path, []string{"tick", "next", "last", "next"}) || len(r.Trace) != 3 || r.Trace[0].Span.StartByte != 3 {
		t.Fatal(r)
	}
}
