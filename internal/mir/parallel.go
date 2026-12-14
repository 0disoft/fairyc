package mir

import (
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/parallel"
)

func IsAtomicJob(op Operation) bool {
	if op.Kind != OperationMemory || op.Parallel == nil || op.Parallel.Capture != parallel.Atomic || len(op.Parallel.Args) != 0 || len(op.Operands) < 2 || op.Operands[0].Kind != OperandLocal {
		return false
	}
	name, _, _ := strings.Cut(op.Operator, ".")
	kind := parallel.AtomicKind(name)
	if kind == 0 || kind != op.Parallel.Kind {
		return false
	}
	for _, v := range op.Operands[1:] {
		if v.Kind == OperandLocal {
			return false
		}
	}
	return true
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
	// Loop exits may have been allocated before job continuations. Follow
	// actual CFG edges instead of assuming consecutive block numbers.
	continuation := map[BlockID]bool{}
	blocks := map[BlockID]*Block{}
	for i := range f.Blocks {
		b := &f.Blocks[i]
		blocks[b.ID] = b
		if j := b.Terminator.Parallel; j != nil && !j.Position.Join && len(b.Terminator.Successors) == 1 {
			continuation[b.Terminator.Successors[0]] = true
		}
		for _, s := range b.Terminator.Successors {
			incoming[s]++
		}
	}
	seen := map[LocalID][]parallel.Argument{}
	pending := map[LocalID]bool{}
	count := 0
	var next BlockID
	var scope parallel.ScopeID
	opened := map[parallel.ScopeID]bool{}
	register := func(j *parallel.Job) bool {
		if j.Position.Scope == 0 || j.Position.Begin != (count == 0) || count >= parallel.MaxJobs {
			return false
		}
		if count == 0 {
			scope = j.Position.Scope
			if opened[scope] {
				return false
			}
			opened[scope] = true
		}
		count++
		return scope == j.Position.Scope
	}
	finish := func(j *parallel.Job) {
		if j.Position.Join {
			clear(seen)
			clear(pending)
			count = 0
		}
	}
	capture := func(id LocalID, a parallel.Argument) bool {
		if pending[id] {
			return false
		}
		for _, old := range seen[id] {
			if a.Conflicts(old) {
				return false
			}
		}
		seen[id] = append(seen[id], a)
		return true
	}
	var ordered []*Block
	for i := range f.Blocks {
		b := &f.Blocks[i]
		if continuation[b.ID] {
			continue
		}
		for {
			ordered = append(ordered, b)
			t := b.Terminator
			if t.Parallel == nil || t.Parallel.Position.Join {
				break
			}
			if len(t.Successors) != 1 || incoming[t.Successors[0]] != 1 || len(ordered) >= len(f.Blocks) {
				return false
			}
			b = blocks[t.Successors[0]]
			if b == nil {
				return false
			}
		}
	}
	if len(ordered) != len(f.Blocks) {
		return false
	}
	for _, b := range ordered {
		if count != 0 && (b.ID != next || incoming[b.ID] != 1) {
			return false
		}
		start := 0
		for i, op := range b.Operations {
			if op.Parallel == nil {
				continue
			}
			if count > 0 && i != start || !IsAtomicJob(op) || !register(op.Parallel) || !capture(op.Operands[0].Local, parallel.Argument{Mode: parallel.Atomic}) {
				return false
			}
			if pending[op.DestinationLocal] || len(seen[op.DestinationLocal]) != 0 {
				return false
			}
			pending[op.DestinationLocal] = true
			finish(op.Parallel)
			start = i + 1
		}
		t := b.Terminator
		if t.Kind == TerminatorCall && t.Operator != "" {
			return false
		}
		j := t.Parallel
		if j == nil {
			if count != 0 {
				return false
			}
			continue
		}
		w := functions[t.Callee]
		first := count == 0
		if t.Kind != TerminatorCall || j.Kind != parallel.Call || !register(j) || w == nil || w.CPU != "" || w.ClosureTarget || len(t.Arguments) == 0 || len(t.Arguments) != len(w.ParameterTypes) || len(j.Args) != len(t.Arguments) || j.Capture != j.Args[0].Mode || len(t.Successors) != 1 {
			return false
		}
		n := len(b.Operations)
		for i := len(j.Args) - 1; i >= 0; i-- {
			a, v, typ := j.Args[i], t.Arguments[i], w.ParameterTypes[i]
			if len(a.Fields) > 0 && (!a.Range || a.Slice) || !a.Range && (a.Start != 0 || a.End != 0 || a.Split != 0 || a.Right || a.Slice) || v.Kind == OperandLocal && pending[v.Local] {
				return false
			}
			if a.Mode == parallel.Copy {
				if a.Range || !hir.FixedArrayScalarElement(typ) || v.Kind == OperandLocal && !capture(v.Local, a) {
					return false
				}
				continue
			}
			if a.Range {
				if a.Split != 0 {
					if a.Split < 1 || a.Split > len(f.Parameters) || a.Split > len(f.ParameterTypes) || f.ParameterTypes[a.Split-1] != hir.TypeUSize || a.Start != 0 || a.End != 0 || !capture(f.Parameters[a.Split-1], parallel.Argument{Mode: parallel.Copy}) {
						return false
					}
				} else if a.Start >= a.End || a.Right {
					return false
				}
				if a.Slice {
					elem, ok := hir.IndexedViewElement(typ)
					expected := parallel.View
					if hir.MutableIndexedView(typ) {
						expected = parallel.Edit
					}
					if !ok || !hir.FixedArrayScalarElement(elem) || a.Mode != expected || v.Kind != OperandLocal || !capture(v.Local, a) {
						return false
					}
					param := false
					for k, id := range f.Parameters {
						if id == v.Local && k < len(f.ParameterTypes) && f.ParameterTypes[k] == typ {
							param = true
						}
					}
					if !param {
						return false
					}
					continue
				}
			}
			if n <= start || v.Kind != OperandLocal {
				return false
			}
			n--
			op := b.Operations[n]
			elem, exclusive, borrow := hir.BorrowElement(typ)
			if borrow {
				expected, mode := parallel.View, "&"
				if exclusive {
					expected, mode = parallel.Edit, "&mut"
				}
				if a.Mode != expected || op.Operator != mode || op.Type != typ {
					return false
				}
				if a.Range {
					array := op.OwnerType
					if len(a.Fields) > 0 {
						array, _, _ = hir.BorrowElement(array)
					}
					scalar, length, ok := hir.FixedArrayParts(array)
					if !ok || !hir.FixedArrayScalarElement(scalar) || op.Kind != OperationArrayBorrowView || !hir.ArrayViewBorrow(op.OwnerType, typ, mode) || a.End > length {
						return false
					}
				} else if !hir.FixedArrayScalarElement(elem) || op.Kind != OperationUnary {
					return false
				}
			} else {
				if a.Mode != parallel.Move || a.Range || n <= start || op.Kind != OperationMove {
					return false
				}
				transferable := false
				for _, r := range resources {
					if r.Type == typ {
						transferable = true
						for _, field := range r.Fields {
							if !hir.FixedArrayScalarElement(field.Type) {
								return false
							}
						}
					}
				}
				n--
				move := op
				op = b.Operations[n]
				if !transferable || op.Kind != OperationAssign || len(op.Operands) != 1 || LocalID(move.Symbol) != op.Operands[0].Local {
					return false
				}
			}
			if op.DestinationLocal != v.Local {
				return false
			}
			if len(a.Fields) > 0 {
				mode := op.Operator
				for _, field := range a.Fields {
					if n <= start || len(op.Operands) != 1 || op.Operands[0].Kind != OperandLocal {
						return false
					}
					n--
					parent := b.Operations[n]
					if parent.Kind != OperationFieldBorrow || parent.Field != field || parent.DestinationLocal != op.Operands[0].Local || parent.Type != op.OwnerType {
						return false
					}
					op = parent
				}
				if n <= start || len(op.Operands) != 1 || op.Operands[0].Kind != OperandLocal {
					return false
				}
				n--
				root := b.Operations[n]
				if root.Kind != OperationUnary || root.Operator != mode || root.DestinationLocal != op.Operands[0].Local || root.Type != op.OwnerType {
					return false
				}
				op = root
			}
			if len(op.Operands) != 1 || op.Operands[0].Kind != OperandLocal || !capture(op.Operands[0].Local, a) {
				return false
			}
		}
		if !first && n != start {
			return false
		}
		if w.ResultType != hir.TypeVoid {
			if !hir.FixedArrayScalarElement(w.ResultType) || t.DestinationLocal < 0 || pending[t.DestinationLocal] || len(seen[t.DestinationLocal]) != 0 {
				return false
			}
			pending[t.DestinationLocal] = true
		} else if t.DestinationLocal != NoLocal {
			return false
		}
		next = t.Successors[0]
		finish(j)
	}
	return count == 0
}
