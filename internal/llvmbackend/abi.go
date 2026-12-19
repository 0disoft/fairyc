package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

// Records keep their natural field types in the body. Only function
// boundaries convert the aggregate to the target's register/memory form.
type record struct {
	def       mir.StructType
	layout    layout.Type
	ir        string
	resolving bool
}

func (g *generator) layoutOf(t hir.Type) (layout.Type, error) {
	if base := g.enums[t].CBase; base != "" {
		return layout.Type{Kind: layout.KindCEnum, Name: base}, nil
	}
	if r := g.records[t]; r != nil {
		if !r.def.ReprC {
			return layout.Type{}, fmt.Errorf("private record %s has no C ABI", t)
		}
		if r.resolving {
			return layout.Type{}, fmt.Errorf("recursive record %s", t)
		}
		if r.ir == "" {
			r.resolving = true
			defer func() { r.resolving = false }()
			v, err := cabi.RecordType(r.def, g.layoutOf)
			if err != nil {
				return layout.Type{}, err
			}
			r.layout = v
			var fields []string
			b := builder{generator: g}
			for _, field := range r.def.Fields {
				fields = append(fields, b.typ(field.Type))
			}
			if b.err != nil {
				return layout.Type{}, b.err
			}
			r.ir = "{ " + strings.Join(fields, ", ") + " }"
		}
		return r.layout, nil
	}
	if elem, n, ok := hir.FixedArrayParts(t); ok && n <= 4096 {
		item, err := g.layoutOf(elem)
		if err != nil {
			return layout.Type{}, err
		}
		return layout.Type{Kind: layout.KindArray, Length: n, Element: &item}, nil
	}
	if _, _, ok := hir.RawPointerElement(t); ok {
		return layout.Type{Kind: layout.KindPointer}, nil
	}
	if g.Target == target.AArch64LinuxGNU && hir.IsFloatScalar(t) || t == hir.TypeISize || t == hir.TypeUSize || hir.PackableScalar(t) && t != hir.TypeF32 && t != hir.TypeF64 {
		return layout.Type{Kind: layout.KindLanguageScalar, Name: t.String()}, nil
	}
	return layout.Type{}, fmt.Errorf("unsupported native ABI type %s", t)
}

type transport struct {
	typ      string
	parts    []string
	indirect bool
}
type signature struct {
	result transport
	args   []transport
}

func (g *generator) plan(f *mir.Function) (signature, error) {
	var sig cabi.Signature
	recordBoundary := g.records[f.ResultType] != nil
	for _, t := range f.ParameterTypes {
		recordBoundary = recordBoundary || g.records[t] != nil
	}
	s := signature{args: make([]transport, len(f.ParameterTypes))}
	// A baseline caller and a specialized callee can disagree on vector
	// registers. Pass wide private values by address on both sides.
	wide := false
	if hir.SIMDBytes(f.ResultType) > 16 {
		s.result = transport{typ: "void", parts: []string{"ptr"}, indirect: true}
		wide = true
	}
	for i, t := range f.ParameterTypes {
		if hir.SIMDBytes(t) > 16 {
			s.args[i] = transport{parts: []string{"ptr"}, indirect: true}
			wide = true
		}
	}
	if wide || g.internalType(f.ResultType) {
		return s, nil
	}
	for _, t := range f.ParameterTypes {
		if g.internalType(t) {
			return s, nil
		}
	}
	if recordBoundary && g.Target == target.AArch64LinuxGNU {
		return g.armRecordPlan(f, s)
	}
	if !recordBoundary {
		return s, nil
	}
	if g.records[f.ResultType] != nil {
		v := g.records[f.ResultType].layout
		sig.Result = &v
	}
	for _, t := range f.ParameterTypes {
		if t == hir.TypeBool {
			t = hir.TypeU8
		}
		v, err := g.layoutOf(t)
		if err != nil {
			return s, err
		}
		sig.Parameters = append(sig.Parameters, v)
	}
	p, err := g.classifier.Plan(sig)
	if err != nil {
		return s, err
	}
	convert := func(t hir.Type, c cabi.Classification, k cabi.LocationKind, ret bool) transport {
		r := g.records[t]
		if r == nil {
			return transport{}
		}
		size := c.SizeBytes
		if k == cabi.LocationIndirect || g.Target == target.X8664LinuxGNU && k == cabi.LocationStack && size > 8 {
			ptr := "ptr"
			if ret {
				ptr = fmt.Sprintf("ptr sret(%s) align %d", r.ir, c.AlignmentBytes)
			} else if g.Target == target.X8664LinuxGNU {
				ptr = fmt.Sprintf("ptr byval(%s) align 8", r.ir)
			}
			return transport{typ: "void", parts: []string{ptr}, indirect: true}
		}
		if g.Target != target.X8664LinuxGNU {
			ty := "i64"
			if size > 8 {
				ty = "[2 x i64]"
			}
			return transport{typ: ty, parts: []string{ty}}
		}
		if size <= 8 {
			ty := fmt.Sprintf("i%d", size*8)
			return transport{typ: ty, parts: []string{ty}}
		}
		hi := fmt.Sprintf("i%d", (size-8)*8)
		return transport{typ: "{ i64, " + hi + " }", parts: []string{"i64", hi}}
	}
	s.result = convert(f.ResultType, p.Return.Classification, p.Return.Kind, true)
	for i, a := range p.Arguments {
		s.args[i] = convert(f.ParameterTypes[i], a.Classification, a.Kind, false)
	}
	return s, nil
}

// Hoist scratch storage to entry so conversions inside loops cannot grow
// the stack. Direct register values may be wider than the natural record.
func (b *builder) scratch(t hir.Type) string {
	b.unit.Slots++
	name := fmt.Sprintf("%%abi%d", b.unit.Slots)
	if b.checkOnly {
		return name
	}
	fmt.Fprintf(&b.scratchSlots, "  %s = alloca { %s, [16 x i8] }, align 8\n", name, b.typ(t))
	return name
}
func (b *builder) convert(t hir.Type, v, from, to string) string {
	p := b.scratch(t)
	b.line("  store i128 0, ptr %s, align 8", p)
	b.line("  store %s %s, ptr %s, align 8", from, v, p)
	v = b.temp("load %s, ptr %s, align 8", to, p)
	// Padding need not be initialized by an aggregate store. Freeze its
	// unspecified bits before passing the entire register across the ABI.
	return b.temp("freeze %s %s", to, v)
}
func (b *builder) boundary(f *mir.Function, call *mir.Terminator) (string, string) {
	sig := b.plans[f.Symbol]
	result := sig.result.typ
	if result == "" {
		result = b.abi(f.ResultType, true)
	}
	var params, values []string
	add := func(typ, value string) { params = append(params, typ); values = append(values, typ+" "+value) }
	if sig.result.indirect {
		name := "%ret"
		if call != nil {
			name = fmt.Sprintf("%%s%d", call.DestinationLocal)
		}
		add(sig.result.parts[0], name)
	}
	for i, t := range f.ParameterTypes {
		a := sig.args[i]
		v := fmt.Sprintf("%%a%d", i)
		if call != nil {
			v = b.value(call.Arguments[i])
		}
		switch {
		case a.indirect:
			if call != nil {
				p := b.scratch(t)
				b.line("  store %s %s, ptr %s, align 8", b.typ(t), v, p)
				v = p
			}
			add(a.parts[0], v)
		case a.typ != "":
			if call != nil {
				v = b.convert(t, v, b.typ(t), a.typ)
			}
			for j, part := range a.parts {
				value := v
				if len(a.parts) > 1 {
					if call != nil {
						value = b.temp("extractvalue %s %s, %d", a.typ, v, j)
					} else {
						value += fmt.Sprintf("_%d", j)
					}
				}
				add(part, value)
			}
		default:
			typ := b.abi(t, false)
			modes := b.access[f.Symbol]
			if call == nil && i < len(modes) && modes[i] != "" {
				add(typ+" "+modes[i], v)
			} else if call != nil && call.ForeignABI == "" && i < len(modes) && modes[i] != "" {
				// Keep declarations independent of call-site guarantees.
				attr := b.loanAttribute(t, call.Arguments[i])
				if attr != "" {
					attr += " " + modes[i]
				}
				params = append(params, typ)
				values = append(values, typ+attr+" "+v)
			} else {
				add(typ, v)
			}
		}
	}
	if call != nil {
		b.unit.Declarations[b.names[f.Symbol]] = fmt.Sprintf("declare %s @%s(%s)", result, b.names[f.Symbol], strings.Join(params, ", "))
	}
	return result, strings.Join(values, ", ")
}
func (b *builder) decodeParams(f *mir.Function) {
	for i, l := range f.Parameters {
		t := f.ParameterTypes[i]
		a := b.plans[f.Symbol].args[i]
		v := fmt.Sprintf("%%a%d", i)
		if a.indirect {
			if hir.IsSIMD(t) {
				v = b.temp("load %s, ptr %s, align 8", b.typ(t), v)
			} else {
				v = b.temp("load %s, ptr %s", b.typ(t), v)
			}
		} else if a.typ != "" {
			if len(a.parts) > 1 {
				value := "poison"
				for j, part := range a.parts {
					value = b.temp("insertvalue %s %s, %s %s_%d, %d", a.typ, value, part, v, j, j)
				}
				v = value
			}
			v = b.convert(t, v, a.typ, b.typ(t))
		}
		b.store(l, v)
	}
}
func (b *builder) call(f *mir.Function, t mir.Terminator) {
	result, args := b.boundary(f, &t)
	inst := fmt.Sprintf("call %s @%s(%s)", result, b.names[f.Symbol], args)
	if result == "void" {
		b.line("  %s", inst)
		return
	}
	v := b.temp("%s", inst)
	if b.records[f.ResultType] != nil && b.plans[f.Symbol].result.typ != "" {
		v = b.convert(f.ResultType, v, result, b.typ(f.ResultType))
	}
	b.store(t.DestinationLocal, v)
}
func (b *builder) ret(f *mir.Function, t mir.Terminator) {
	if f.DropGlueFor != (hir.Type{}) {
		typ := b.typ(f.DropGlueFor)
		v := b.temp("load %s, ptr %%s%d", typ, f.Parameters[0])
		b.line("  store %s %s, ptr %%owner", typ, v)
	}
	if f.ResultType == hir.TypeVoid {
		b.line("  ret void")
		return
	}
	a := b.plans[f.Symbol].result
	typ := b.typ(f.ResultType)
	v := b.value(t.ReturnValue)
	if a.indirect {
		b.line("  store %s %s, ptr %%ret", typ, v)
		b.line("  ret void")
		return
	}
	if a.typ != "" {
		v = b.convert(f.ResultType, v, typ, a.typ)
		typ = a.typ
	}
	b.line("  ret %s %s", typ, v)
}
