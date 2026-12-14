package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func llvmOrder(s string) string {
	if s == "relaxed" {
		return "monotonic"
	}
	return s
}

func (b *builder) atomic(o mir.Operation) {
	name, orders, _ := strings.Cut(o.Operator, ".")
	order, failure, _ := strings.Cut(orders, ".")
	order = llvmOrder(order)
	if name == "atomic::fence" {
		b.line("  fence %s", order)
		return
	}
	elem := o.OwnerType
	if elem == (hir.Type{}) {
		elem = hir.TypeU32
	}
	t := b.typ(elem)
	align := 8
	if elem == hir.TypeU32 {
		align = 4
	}
	prefix, op, _ := strings.Cut(name, "::")
	ptr := fmt.Sprintf("%%s%d", o.Operands[0].Local)
	if prefix == "atomic" {
		ptr = b.value(o.Operands[0])
		b.guardPointer(ptr, align)
	}
	var v, y string
	if len(o.Operands) > 1 {
		y = b.value(o.Operands[1])
	}
	switch op {
	case "load":
		v = b.temp("load atomic %s, ptr %s %s, align %d", t, ptr, order, align)
	case "store":
		b.line("  store atomic %s %s, ptr %s %s, align %d", t, y, ptr, order, align)
		return
	case "compare_exchange":
		pair := b.temp("cmpxchg ptr %s, %s %s, %s %s %s %s, align %d", ptr, t, y, t, b.value(o.Operands[2]), order, llvmOrder(failure), align)
		v = b.temp("extractvalue { %s, i1 } %s, 1", t, pair)
	default:
		op = strings.TrimPrefix(op, "fetch_")
		if op == "exchange" {
			op = "xchg"
		}
		v = b.temp("atomicrmw %s ptr %s, %s %s %s, align %d", op, ptr, t, y, order, align)
	}
	b.store(o.DestinationLocal, v)
}
