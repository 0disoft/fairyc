package llvmbackend

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

const ReadReuseVersion = "verified-scalar-read-v1"

type readProof struct {
	contract  string
	parameter mir.LocalID
}

// Only permit scalar computations and shared scalar loads. No memory
// intrinsics, pointer creation, escaping results, cleanup or indirect calls.
// Checked arithmetic may branch to traps. Those edges remain unchanged.
func scalarReadBody(f *mir.Function, leaf bool) (*mir.Terminator, bool) {
	if len(f.UnsafeOperations) != 0 || len(f.Effects) != 0 || len(f.Resources) != 0 || len(f.ReturnOrigins) != 0 || f.ClosureTarget || f.CPU != "" || f.InlineBody != "" || f.DropGlueFor != (hir.Type{}) || scalarSize(f.ResultType) == 0 || len(f.Parameters) != 1 {
		return nil, false
	}
	elem, mut, ok := hir.BorrowElement(f.ParameterTypes[0])
	if !ok || mut || scalarSize(elem) == 0 {
		return nil, false
	}
	var call *mir.Terminator
	for i := range f.Blocks {
		b := &f.Blocks[i]
		for _, o := range b.Operations {
			if o.DestinationLocal == f.Parameters[0] || o.UnsafeScope.EndByte != 0 {
				return nil, false
			}
			switch o.Kind {
			case mir.OperationUnary:
				if o.Operator != "*" || len(o.Operands) != 1 || o.Operands[0].Kind != mir.OperandLocal || o.Operands[0].Local != f.Parameters[0] || o.Type != elem {
					return nil, false
				}
			case mir.OperationAssign, mir.OperationBinary, mir.OperationArithmeticCheck, mir.OperationUse:
				for _, arg := range o.Operands {
					if arg.Kind == mir.OperandLocal && arg.Local == f.Parameters[0] {
						return nil, false
					}
				}
			default:
				return nil, false
			}
		}
		t := &b.Terminator
		switch t.Kind {
		case mir.TerminatorGoto, mir.TerminatorSwitch, mir.TerminatorReturn, mir.TerminatorTrap, mir.TerminatorUnreachable:
		case mir.TerminatorCall:
			if leaf || call != nil || t.ForeignABI != "" || t.UnsafeScope.EndByte != 0 || len(t.Successors) != 1 || t.DestinationLocal == f.Parameters[0] || len(t.Arguments) != 1 || t.Arguments[0].Kind != mir.OperandLocal || t.Arguments[0].Local != f.Parameters[0] {
				return nil, false
			}
			call = t
		default:
			return nil, false
		}
	}
	return call, leaf || call != nil
}

// Summarize verified definitions before lowering independent units. Neither
// the prior snapshot nor a borrow annotation is a memory-effect proof.
func (g *generator) proveReads(contracts map[hir.SymbolID]string) {
	if len(contracts) == 0 || g.Target != target.X8664LinuxGNU {
		return
	}
	g.readProofs = map[hir.SymbolID]readProof{}
	leaves := map[hir.SymbolID]bool{}
	for id, contract := range contracts {
		f := g.funcs[id]
		if f == nil || contract == "" || len(g.access[id]) != 1 || g.access[id][0] != "readonly" {
			continue
		}
		call, ok := scalarReadBody(f, false)
		if !ok {
			continue
		}
		callee := g.funcs[call.Callee]
		if callee == nil || len(g.access[call.Callee]) != 1 || g.access[call.Callee][0] != "readonly" {
			continue
		}
		if _, seen := leaves[call.Callee]; !seen {
			_, leaves[call.Callee] = scalarReadBody(callee, true)
		}
		if leaves[call.Callee] {
			g.readProofs[id] = readProof{contract, f.Parameters[0]}
		}
	}
}
