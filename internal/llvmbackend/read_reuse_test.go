package llvmbackend

import (
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func TestReadProofRejectsOpaqueOperations(t *testing.T) {
	load := mir.Operation{Kind: mir.OperationUnary, Operator: "*", Type: hir.TypeI32, DestinationLocal: 2, Operands: []mir.Operand{{Kind: mir.OperandLocal, Local: 1}}}
	f := mir.Function{Parameters: []mir.LocalID{1}, ParameterTypes: []hir.Type{hir.SharedBorrow(hir.TypeI32)}, ResultType: hir.TypeI32, Blocks: []mir.Block{{Operations: []mir.Operation{load}, Terminator: mir.Terminator{Kind: mir.TerminatorReturn}}}}
	if _, ok := scalarReadBody(&f, true); !ok {
		t.Fatal("rejected plain shared read")
	}
	for _, op := range []mir.Operation{
		{Kind: mir.OperationDerefStore},
		{Kind: mir.OperationMemory, Operator: "atomic_local::load"},
		{Kind: mir.OperationRawLoad, Operator: "volatile"},
		{Kind: mir.OperationCCallback},
		{Kind: mir.OperationAssembly},
		{Kind: mir.OperationRawAddress},
		{Kind: mir.OperationAssign, DestinationLocal: 1},
	} {
		f.Blocks[0].Operations = []mir.Operation{load, op}
		if _, ok := scalarReadBody(&f, true); ok {
			t.Fatal(op.Kind)
		}
	}
	f.Blocks[0].Operations = []mir.Operation{load}
	f.Blocks[0].Terminator.Kind = mir.TerminatorClosureCall
	if _, ok := scalarReadBody(&f, true); ok {
		t.Fatal("accepted closure")
	}
}

func TestReadProofStopsAtJoin(t *testing.T) {
	f := mir.Function{Entry: 0, Blocks: []mir.Block{
		{ID: 0, Terminator: mir.Terminator{Kind: mir.TerminatorCall, Successors: []mir.BlockID{1}}},
		{ID: 1, Terminator: mir.Terminator{Kind: mir.TerminatorGoto, Successors: []mir.BlockID{2}}},
		{ID: 2, Terminator: mir.Terminator{Kind: mir.TerminatorReturn}},
		{ID: 3, Terminator: mir.Terminator{Kind: mir.TerminatorGoto, Successors: []mir.BlockID{2}}},
	}}
	p := proofPlan{across: readProof{"test", 1}}
	p.prepare(&f)
	p.begin(&f.Blocks[0])
	p.reads[1] = "%v1"
	p.begin(&f.Blocks[1])
	if p.reads[1] != "%v1" {
		t.Fatal("lost unique continuation")
	}
	p.begin(&f.Blocks[2])
	if len(p.reads) != 0 {
		t.Fatal("read escaped into join")
	}
}
