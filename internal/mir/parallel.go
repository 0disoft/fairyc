package mir

import (
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/parallel"
)

func IsAtomicJob(op Operation) bool {
	return op.Kind == OperationMemory && op.Parallel != nil && op.Parallel.Kind == parallel.AtomicAdd && op.Parallel.Capture == parallel.Atomic && strings.HasPrefix(op.Operator, "atomic_local::fetch_add.") && len(op.Operands) == 2 && op.Operands[1].Kind != OperandLocal
}

func HasParallel(f *Function) bool {
	for _, b := range f.Blocks {
		for _, op := range b.Operations {
			if op.Parallel != nil {
				return true
			}
		}
		if b.Terminator.Parallel != nil || b.Terminator.Kind == TerminatorCall && b.Terminator.Operator != "" {
			return true
		}
	}
	return false
}

// A scope is a straight-line chain of at most 64 captures. No outside edge
// may enter a partially initialized queue, and every chain ends in a join.
func validParallel(f *Function, functions map[hir.SymbolID]*Function, resources []ResourceType) bool {
	incoming := map[BlockID]int{f.Entry: 1}
	for _, b := range f.Blocks {
		for _, s := range b.Terminator.Successors {
			incoming[s]++
		}
	}
	seen := map[LocalID]bool{}
	count := 0
	var next BlockID
	var scope parallel.ScopeID
	opened := map[parallel.ScopeID]bool{}
	register := func(j *parallel.Job, first bool) bool {
		if j.Position.Scope == 0 || j.Position.Begin != first {
			return false
		}
		if first {
			if opened[j.Position.Scope] {
				return false
			}
			opened[j.Position.Scope] = true
			scope = j.Position.Scope
		}
		return scope == j.Position.Scope
	}
	for _, b := range f.Blocks {
		// Atomic batches cannot cross a branch or interleave ordinary operations.
		atomicCount := 0
		for _, op := range b.Operations {
			if IsAtomicJob(op) {
				atomicCount++
				if count != 0 || atomicCount > parallel.MaxJobs || !register(op.Parallel, atomicCount == 1) {
					return false
				}
				if op.Parallel.Position.Join {
					atomicCount = 0
				}
			} else if atomicCount != 0 {
				return false
			}
		}
		if atomicCount != 0 {
			return false
		}
		t := b.Terminator
		if count > 0 && (b.ID != next || incoming[b.ID] != 1) {
			return false
		}
		if t.Kind == TerminatorCall && t.Operator != "" {
			return false
		}
		if t.Parallel == nil {
			if count > 0 {
				return false
			}
			continue
		}
		worker := functions[t.Callee]
		if t.Kind != TerminatorCall || t.Parallel.Kind != parallel.Call || !register(t.Parallel, count == 0) || worker == nil || worker.CPU != "" || worker.ClosureTarget || worker.ResultType != hir.TypeVoid || len(worker.ParameterTypes) != 1 || len(t.Arguments) != 1 || t.Arguments[0].Kind != OperandLocal || len(t.Successors) != 1 || count >= parallel.MaxJobs {
			return false
		}
		typ := worker.ParameterTypes[0]
		element, exclusive, borrow := hir.BorrowElement(typ)
		n := len(b.Operations)
		if n == 0 {
			return false
		}
		capture := b.Operations[n-1]
		if borrow {
			expected := parallel.View
			mode := "&"
			if exclusive {
				mode = "&mut"
				expected = parallel.Edit
			}
			if t.Parallel.Capture != expected || !hir.FixedArrayScalarElement(element) || capture.Kind != OperationUnary || capture.Operator != mode || capture.Type != typ || count > 0 && n != 1 {
				return false
			}
		} else {
			transferable := false
			for _, r := range resources {
				if r.Type != typ {
					continue
				}
				transferable = true
				for _, field := range r.Fields {
					if !hir.FixedArrayScalarElement(field.Type) {
						return false
					}
				}
			}
			if t.Parallel.Capture != parallel.Move || !transferable || n < 2 || count > 0 && n != 2 || capture.Kind != OperationMove {
				return false
			}
			move := capture
			capture = b.Operations[n-2]
			if capture.Kind != OperationAssign || len(capture.Operands) != 1 || LocalID(move.Symbol) != capture.Operands[0].Local {
				return false
			}
			exclusive = true
		}
		if len(capture.Operands) != 1 || capture.Operands[0].Kind != OperandLocal || capture.DestinationLocal != t.Arguments[0].Local {
			return false
		}
		owner := capture.Operands[0].Local
		if writing, ok := seen[owner]; ok && (writing || exclusive) {
			return false
		}
		seen[owner] = exclusive
		count++
		next = t.Successors[0]
		if t.Parallel.Position.Join {
			clear(seen)
			count = 0
		}
	}
	return count == 0
}
