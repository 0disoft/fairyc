package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/cruntime"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// Private tagged values use a discriminant followed by disjoint payload
// slots in declaration order. They never cross the C ABI.
type alternative struct {
	name   string
	fields []mir.EnumField
}

func (g *generator) variants(t hir.Type) []alternative {
	if a, b, ok := hir.ResultElements(t); ok {
		return []alternative{{"ok", []mir.EnumField{{Type: a}}}, {"err", []mir.EnumField{{Type: b}}}}
	}
	if a, ok := hir.OptionElement(t); ok {
		return []alternative{{"some", []mir.EnumField{{Type: a}}}, {"none", nil}}
	}
	var list []alternative
	for _, v := range g.enums[t].Variants {
		list = append(list, alternative{v.Name, v.Fields})
	}
	return list
}

func (g *generator) internalType(t hir.Type) bool {
	_, r := g.resources[t]
	_, e := g.enums[t]
	_, _, borrow := hir.BorrowElement(t)
	_, _, result := hir.ResultElements(t)
	_, option := hir.OptionElement(t)
	return r || e && g.enums[t].CBase == "" || borrow || result || option || (g.records[t] != nil && !g.records[t].def.ReprC)
}

func (b *builder) privateType(t hir.Type) string {
	if v, ok := b.private[t]; ok {
		if v == "" {
			b.fail("recursive native layout %s", t)
		}
		return v
	}
	b.private[t] = ""
	defer func() {
		if b.private[t] == "" {
			delete(b.private, t)
		}
	}()
	var fields []string
	if r, ok := b.resources[t]; ok {
		for _, f := range r.Fields {
			fields = append(fields, b.typ(f.Type))
		}
	} else if r := b.records[t]; r != nil && !r.def.ReprC {
		for _, f := range r.def.Fields {
			fields = append(fields, b.typ(f.Type))
		}
	} else {
		fields = []string{"i32"}
		for _, v := range b.variants(t) {
			for _, f := range v.fields {
				fields = append(fields, b.typ(f.Type))
			}
		}
	}
	size := 0
	for _, item := range fields {
		size += len(item) + 2
		if size > 1<<16 || item == "void" {
			b.fail("unsupported native layout %s", t)
			return ""
		}
	}
	if b.err != nil {
		return ""
	}
	ir := "{ " + strings.Join(fields, ", ") + " }"
	if r := b.records[t]; r != nil {
		if r.def.Packed {
			ir = "<" + ir + ">"
		}
		if n := r.def.Alignment; n != 0 {
			// A trailing zero-length member raises ABI alignment without moving fields.
			fields = append(fields, fmt.Sprintf("[0 x <%d x i8>]", n))
			ir = "{ " + strings.Join(fields, ", ") + " }"
		}
	}
	b.private[t] = ir
	return ir
}

func (b *builder) slot(t hir.Type, variant, field string) (int, int, hir.Type) {
	pos := 1
	for i, v := range b.variants(t) {
		if v.name == variant {
			if field == "" && len(v.fields) == 0 {
				return i, 0, hir.TypeVoid
			}
			for j, f := range v.fields {
				if f.Name == field {
					return i, pos + j, f.Type
				}
			}
			if field == "" {
				return i, 0, hir.TypeVoid
			}
			break
		}
		pos += len(v.fields)
	}
	b.fail("unknown native variant %s.%s.%s", t, variant, field)
	return 0, 0, hir.TypeInvalid
}

func (b *builder) constructTag(o mir.Operation) {
	typ := b.typ(o.Type)
	tag, _, _ := b.slot(o.Type, o.Variant, "")
	if b.enums[o.Type].CBase != "" {
		b.store(o.DestinationLocal, fmt.Sprint(tag))
		return
	}
	v := b.temp("insertvalue %s zeroinitializer, i32 %d, 0", typ, tag)
	for i, arg := range o.Operands {
		field := ""
		if i < len(o.Fields) {
			field = o.Fields[i]
		}
		_, pos, t := b.slot(o.Type, o.Variant, field)
		if pos == 0 {
			b.fail("missing native payload field")
			return
		}
		v = b.temp("insertvalue %s %s, %s %s, %d", typ, v, b.typ(t), b.value(arg), pos)
	}
	b.store(o.DestinationLocal, v)
}

func (b *builder) payload(o mir.Operation) {
	arg := o.Operands[0]
	t := b.locals[arg.Local]
	variant := o.Variant
	if o.Kind == mir.OperationOptionPayload {
		variant = "some"
	}
	_, pos, field := b.slot(t, variant, o.Field)
	if pos == 0 || field != o.Type {
		b.fail("invalid native payload %s", t)
		return
	}
	b.store(o.DestinationLocal, b.temp("extractvalue %s %s, %d", b.typ(t), b.value(arg), pos))
}

func (b *builder) tagBranch(t mir.Terminator) {
	if len(t.SwitchOperands) != 1 {
		b.fail("missing tag")
		return
	}
	arg := t.SwitchOperands[0]
	typ := b.locals[arg.Local]
	tag := b.value(arg)
	lane := "i32"
	if b.enums[typ].CBase != "" {
		lane = b.typ(typ)
	} else {
		tag = b.temp("extractvalue %s %s, 0", b.typ(typ), tag)
	}
	label := b.next
	b.line("  switch %s %s, label %%invalid%d [", lane, tag, label)
	for i, id := range t.Successors {
		index := i
		if t.SwitchKind == "enum" {
			if i >= len(t.SwitchVariants) {
				b.fail("missing enum case")
				return
			}
			index, _, _ = b.slot(typ, t.SwitchVariants[i], "")
		}
		b.line("    %s %d, label %%b%d", lane, index, id)
	}
	b.line("  ]")
	b.line("invalid%d:", label)
	b.exit(fmt.Sprint(cruntime.NativeTrapExitBase + 7))
}

func (g *generator) fieldIndex(t hir.Type, name string) int {
	if r := g.records[t]; r != nil {
		for i, f := range r.def.Fields {
			if f.Name == name {
				return i
			}
		}
	}
	for i, f := range g.resources[t].Fields {
		if f.Name == name {
			return i
		}
	}
	return -1
}
func (b *builder) field(o mir.Operation) {
	arg := o.Operands[0]
	owner := o.OwnerType
	ptr := fmt.Sprintf("%%s%d", arg.Local)
	if elem, _, ok := hir.BorrowElement(owner); ok {
		owner = elem
		ptr = b.value(arg)
	}
	pos := b.fieldIndex(owner, o.Field)
	if pos < 0 || len(o.Fields) > 0 || arg.Kind != mir.OperandLocal {
		b.fail("unsupported field path %s.%s", owner, o.Field)
		return
	}
	addr := b.temp("getelementptr %s, ptr %s, i32 0, i32 %d", b.typ(owner), ptr, pos)
	align := ""
	if r := b.records[owner]; r != nil && r.def.Packed {
		align = ", align 1"
	}
	switch o.Kind {
	case mir.OperationFieldBorrow:
		b.store(o.DestinationLocal, addr)
	case mir.OperationFieldRead:
		b.store(o.DestinationLocal, b.temp("load %s, ptr %s%s", b.typ(o.Type), addr, align))
	case mir.OperationFieldStore:
		b.line("  store %s %s, ptr %s%s", b.typ(o.Type), b.value(o.Operands[1]), addr, align)
	}
}
