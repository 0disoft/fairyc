package llvmbackend

import (
	"fmt"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// Internal only. External functions still reject language borrows.
const viewIR = "{ ptr, i64 }"

func (b *builder) descriptor(ptr, length string) string {
	base := b.temp("insertvalue %s poison, ptr %s, 0", viewIR, ptr)
	return b.temp("insertvalue %s %s, i64 %s, 1", viewIR, base, length)
}

func (b *builder) view(o mir.Operation) {
	src := o.Operands[0]
	if o.Kind == mir.OperationArrayBorrowView {
		owner := o.OwnerType
		ptr := fmt.Sprintf("%%s%d", src.Local)
		if t, _, borrow := hir.BorrowElement(owner); borrow {
			owner = t
			ptr = b.value(src)
		}
		_, size, ok := hir.FixedArrayParts(owner)
		if !ok || src.Kind != mir.OperandLocal {
			b.fail("unsupported array view owner")
			return
		}
		b.store(o.DestinationLocal, b.descriptor(ptr, fmt.Sprint(size)))
		return
	}
	v := b.value(src)
	if o.Kind == mir.OperationViewLength || o.Kind == mir.OperationViewEmpty {
		n := b.temp("extractvalue %s %s, 1", viewIR, v)
		if o.Kind == mir.OperationViewEmpty {
			n = b.temp("icmp eq i64 %s, 0", n)
		}
		b.store(o.DestinationLocal, n)
		return
	}
	elem, ok := hir.IndexedViewElement(o.OwnerType)
	if !ok {
		b.fail("invalid view type %s", o.OwnerType)
		return
	}
	t := b.typ(elem)
	ptr := b.temp("extractvalue %s %s, 0", viewIR, v)
	start := b.value(o.Operands[1])
	addr := b.temp("getelementptr %s, ptr %s, i64 %s", t, ptr, start)
	switch o.Kind {
	case mir.OperationViewElementBorrow:
		b.store(o.DestinationLocal, addr)
	case mir.OperationViewIndex:
		b.store(o.DestinationLocal, b.temp("load %s, ptr %s, align 1", t, addr))
	case mir.OperationViewIndexStore:
		b.line("  store %s %s, ptr %s, align 1", t, b.value(o.Operands[2]), addr)
	case mir.OperationViewSlice:
		length := b.temp("sub i64 %s, %s", b.value(o.Operands[2]), start)
		b.store(o.DestinationLocal, b.descriptor(addr, length))
	}
}

func (b *builder) viewCheck(t mir.Terminator) {
	a := t.SwitchOperands
	if t.SwitchKind == "checked-view-index" && len(a) == 2 && b.repeatedViewIndex(a) {
		b.unit.Bounds++
		b.unit.ProvenBounds++
		b.unit.Checks++
		b.line("  br label %%b%d", t.Successors[0])
		return
	}
	n := b.temp("extractvalue %s %s, 1", viewIR, b.value(a[0]))
	start := b.value(a[1])
	b.unit.Checks++
	b.unit.Bounds++
	var cond string
	if t.SwitchKind == "checked-view-index" {
		cond = b.temp("icmp ult i64 %s, %s", start, n)
	} else {
		end := b.value(a[2])
		order := b.temp("icmp ule i64 %s, %s", start, end)
		cond = b.temp("and i1 %s, %s", order, b.temp("icmp ule i64 %s, %s", end, n))
	}
	b.line("  br i1 %s, label %%b%d, label %%b%d", cond, t.Successors[0], t.Successors[1])
}

// Skip a repeated check only on the direct success edge of the same check.
// Resolve local captures back to their sources at block entry, rejecting
// address-taken values and non-copy definitions.
func (b *builder) repeatedViewIndex(args []mir.Operand) bool {
	block := b.proof.block
	prev := b.proof.predecessor[block.ID]
	if prev == nil || len(block.Operations)+len(prev.Operations) > 64 {
		return false
	}
	t := prev.Terminator
	if t.Kind != mir.TerminatorSwitch || t.SwitchKind != "checked-view-index" || len(t.Successors) != 2 || t.Successors[0] != block.ID || t.Successors[1] == block.ID || len(t.SwitchOperands) != 2 {
		return false
	}
	capture := func(a mir.Operand, ops []mir.Operation) (mir.Operand, bool) {
		for i := len(ops) - 1; i >= 0 && a.Kind == mir.OperandLocal; i-- {
			if b.proof.addresses[a.Local] != 0 {
				return a, false
			}
			o := ops[i]
			if o.DestinationLocal != a.Local {
				continue
			}
			if o.Kind != mir.OperationAssign || len(o.Operands) != 1 {
				return a, false
			}
			a = o.Operands[0]
		}
		return a, a.Kind != mir.OperandLocal || b.proof.addresses[a.Local] == 0
	}
	for i, a := range args {
		at, ok := capture(a, block.Operations)
		if !ok {
			return false
		}
		before, ok := capture(at, prev.Operations)
		other, valid := capture(t.SwitchOperands[i], prev.Operations)
		if !ok || !valid || before != other {
			return false
		}
	}
	return true
}
