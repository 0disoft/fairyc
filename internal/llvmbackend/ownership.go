package llvmbackend

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// Only verified MIR drop operations start a cleanup. A move transfers
// the obligation, never the storage of the source local.
func (b *builder) initFlags(f *mir.Function) {
	b.flags = map[hir.SymbolID]string{}
	b.explicit = map[string]string{}
	for _, r := range f.Resources {
		if b.proof.direct[r.Symbol] {
			continue
		}
		flag := b.temp("alloca i1")
		b.flags[r.Symbol] = flag
		b.line("  store i1 %t, ptr %s", r.Parameter, flag)
	}
	for _, flag := range f.DropFlags {
		slot := b.temp("alloca i1")
		b.explicit[flag.Entity] = slot
		b.line("  store i1 false, ptr %s", slot)
	}
}
func (b *builder) guarded(cond string, body func()) {
	b.next++
	n := b.next
	b.line("  br i1 %s, label %%clean%d, label %%done%d", cond, n, n)
	b.line("clean%d:", n)
	body()
	b.line("  br label %%done%d", n)
	b.line("done%d:", n)
}

func (b *builder) owned(o mir.Operation) {
	flag := b.flags[o.Symbol]
	switch o.Kind {
	case mir.OperationResourceConstruct:
		typ := b.typ(o.Type)
		v := "zeroinitializer"
		for i, arg := range o.Operands {
			pos := b.fieldIndex(o.Type, o.Fields[i])
			if pos < 0 {
				b.fail("unknown resource field")
				return
			}
			field := b.resources[o.Type].Fields[pos]
			v = b.temp("insertvalue %s %s, %s %s, %d", typ, v, b.typ(field.Type), b.value(arg), pos)
		}
		b.store(o.DestinationLocal, v)
	case mir.OperationInitialize:
		if len(o.Operands) != 1 {
			b.fail("expected resource initializer")
			return
		}
		b.store(o.DestinationLocal, b.value(o.Operands[0]))
		if flag != "" {
			b.line("  store i1 true, ptr %s", flag)
		}
	case mir.OperationMove, mir.OperationBurn:
		if flag != "" {
			b.line("  store i1 false, ptr %s", flag)
		}
	case mir.OperationDropFlagInit, mir.OperationDropFlagClear:
		slot := b.explicit[o.DropFlagEntity]
		if slot == "" {
			b.fail("unknown cleanup flag")
			return
		}
		b.line("  store i1 %t, ptr %s", o.Kind == mir.OperationDropFlagInit, slot)
	case mir.OperationDrop:
		if b.proof.direct[o.Symbol] {
			b.unit.DirectDrops++
			b.cleanup(b.locals[mir.LocalID(o.Symbol)], fmt.Sprintf("%%s%d", o.Symbol))
			return
		}
		if flag == "" {
			b.fail("unknown cleanup owner")
			return
		}
		live := b.temp("load i1, ptr %s", flag)
		b.line("  store i1 false, ptr %s", flag)
		b.guarded(live, func() { b.cleanup(b.locals[mir.LocalID(o.Symbol)], fmt.Sprintf("%%s%d", o.Symbol)) })
	}
}

func (b *builder) cleanup(t hir.Type, ptr string) {
	if b.err != nil {
		return
	}
	if r, ok := b.resources[t]; ok {
		if r.DropKind != hir.ResourceDropEmpty {
			name := b.names[r.DropSymbol]
			if name == "" {
				b.fail("missing native cleanup for %s", t)
				return
			}
			b.unit.Declarations[name] = "declare void @" + name + "(ptr)"
			b.line("  call void @%s(ptr %s)", name, ptr)
		}
		// The parent body writes its receiver back before child destruction.
		for i := len(r.Fields) - 1; i >= 0; i-- {
			child := r.Fields[i].Type
			if _, nested := b.resources[child]; nested {
				b.cleanup(child, b.temp("getelementptr %s, ptr %s, i32 0, i32 %d", b.typ(t), ptr, i))
			}
		}
		return
	}
	pos := 0
	for i, v := range b.variants(t) {
		for _, field := range v.fields {
			pos++
			if !b.internalType(field.Type) {
				continue
			}
			tag := b.temp("load i32, ptr %s", ptr)
			b.guarded(b.temp("icmp eq i32 %s, %d", tag, i), func() {
				b.cleanup(field.Type, b.temp("getelementptr %s, ptr %s, i32 0, i32 %d", b.typ(t), ptr, pos))
			})
		}
	}
}
