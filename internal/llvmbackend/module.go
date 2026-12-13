// Package llvmbackend lowers verified integer MIR to standalone LLVM IR.
// Each function has a stable link name and a separate compilation unit.
package llvmbackend

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type Unit struct {
	Name, Source, Symbol, Body string
	Declarations               map[string]string
	Blocks, Slots, Checks      int
}
type Module struct {
	Target target.ID
	Units  []Unit
}

func (m Module) IR(units []Unit) string {
	var out strings.Builder
	fmt.Fprintf(&out, "target triple = %q\n", m.Target)
	decls := map[string]string{}
	for _, u := range units {
		maps.Copy(decls, u.Declarations)
	}
	for _, u := range units {
		delete(decls, u.Symbol)
	}
	for _, name := range slices.Sorted(maps.Keys(decls)) {
		out.WriteString(decls[name] + "\n")
	}
	for _, u := range units {
		out.WriteString(u.Body)
	}
	return out.String()
}

type generator struct {
	Module
	funcs map[hir.SymbolID]*mir.Function
	names map[hir.SymbolID]string
	pairs map[hir.Type][]mir.StructField
}

func Generate(p mir.Program, entry string, id target.ID) (Module, error) {
	if id != target.X8664LinuxGNU && id != target.RISCV64LinuxGNU && id != target.RISCV64NoneELF {
		return Module{}, fmt.Errorf("unsupported LLVM target %s", id)
	}
	if failures := mir.Verify(p); len(failures) > 0 {
		return Module{}, fmt.Errorf("MIR verification failed: %v", failures[0])
	}
	if len(p.ResourceTypes)+len(p.ForeignFunctions)+len(p.EnumTypes) != 0 {
		return Module{}, fmt.Errorf("native preview does not support resources, externs or enums")
	}
	g := generator{Module: Module{Target: id}, funcs: map[hir.SymbolID]*mir.Function{}, names: map[hir.SymbolID]string{}, pairs: map[hir.Type][]mir.StructField{}}
	for _, s := range p.StructTypes {
		if !s.ReprC || s.Alignment != 0 || s.Packed || len(s.Fields) != 2 || s.Fields[0].Type != hir.TypeI32 || s.Fields[1].Type != hir.TypeI32 {
			return Module{}, fmt.Errorf("%s: native records require @layout(C) and two i32 fields", s.Name)
		}
		g.pairs[s.Type] = s.Fields
	}
	found := false
	for i := range p.Functions {
		f := &p.Functions[i]
		if f.CPU != "" || f.ClosureTarget {
			return Module{}, fmt.Errorf("%s: unsupported CPU or closure function", f.Name)
		}
		g.funcs[f.Symbol] = f
		g.names[f.Symbol] = fmt.Sprintf("fy_%x", sha256.Sum256([]byte(f.Name)))[:27]
		if f.Name == entry {
			if found || len(f.Parameters) != 0 || f.ResultType != hir.TypeI32 {
				return Module{}, fmt.Errorf("invalid native entry")
			}
			found = true
			g.names[f.Symbol] = "main"
		}
	}
	if !found {
		return Module{}, fmt.Errorf("missing native entry %s", entry)
	}
	for i := range p.Functions {
		f := &p.Functions[i]
		locals, err := mir.LocalTypes(f, g.funcs, nil)
		if err != nil {
			return Module{}, err
		}
		b := builder{generator: &g, locals: locals, unit: Unit{Name: f.Name, Source: f.Span.Source, Symbol: g.names[f.Symbol], Declarations: map[string]string{}, Blocks: len(f.Blocks), Slots: len(locals)}}
		b.function(f)
		if b.err != nil {
			return Module{}, fmt.Errorf("%s: %w", f.Name, b.err)
		}
		b.unit.Body = b.out.String()
		g.Units = append(g.Units, b.unit)
	}
	return g.Module, nil
}

type builder struct {
	*generator
	unit   Unit
	locals map[mir.LocalID]hir.Type
	out    strings.Builder
	next   int
	err    error
}

func (b *builder) fail(format string, a ...any) {
	if b.err == nil {
		b.err = fmt.Errorf(format, a...)
	}
}
func (b *builder) line(format string, a ...any) { fmt.Fprintf(&b.out, format+"\n", a...) }
func (b *builder) temp(format string, a ...any) string {
	b.next++
	v := fmt.Sprintf("%%v%d", b.next)
	b.line("  %s = %s", v, fmt.Sprintf(format, a...))
	return v
}
func (b *builder) typ(t hir.Type) string {
	switch t {
	case hir.TypeVoid:
		return "void"
	case hir.TypeBool:
		return "i1"
	case hir.TypeU8:
		return "i8"
	case hir.TypeI32, hir.TypeU32:
		return "i32"
	case hir.TypeI64, hir.TypeUSize:
		return "i64"
	}
	if elem, n, ok := hir.FixedArrayParts(t); ok && n <= 4096 && hir.FixedArrayScalarElement(elem) {
		return fmt.Sprintf("[%d x %s]", n, b.typ(elem))
	}
	if b.pairs[t] != nil {
		return "i64"
	}
	if lane, n := hir.SIMDShape(t); n != 0 {
		return fmt.Sprintf("<%d x %s>", n, b.typ(lane))
	}
	b.fail("unsupported native type %q", t)
	return ""
}
func (b *builder) abi(t hir.Type, result bool) string {
	typ := b.typ(t)
	ext := ""
	switch t {
	case hir.TypeU8, hir.TypeBool:
		ext = "zeroext"
	case hir.TypeI32, hir.TypeU32:
		if b.Target == target.RISCV64LinuxGNU {
			ext = "signext"
		}
	}
	if ext == "" {
		return typ
	}
	if result {
		return ext + " " + typ
	}
	return typ + " " + ext
}
func (b *builder) value(o mir.Operand) string {
	switch o.Kind {
	case mir.OperandLocal:
		return b.temp("load %s, ptr %%s%d", b.typ(b.locals[o.Local]), o.Local)
	case mir.OperandI32:
		return fmt.Sprint(o.I32)
	case mir.OperandI64:
		return fmt.Sprint(o.I64)
	case mir.OperandU8, mir.OperandU32, mir.OperandUSize:
		return fmt.Sprint(o.U64)
	}
	b.fail("unsupported operand %s", o.Kind)
	return ""
}
func (b *builder) store(l mir.LocalID, v string) {
	b.line("  store %s %s, ptr %%s%d", b.typ(b.locals[l]), v, l)
}
func (b *builder) function(f *mir.Function) {
	params := []string{}
	for i, t := range f.ParameterTypes {
		params = append(params, fmt.Sprintf("%s %%a%d", b.abi(t, false), i))
	}
	b.line("define %s @%s(%s) {", b.abi(f.ResultType, true), b.unit.Symbol, strings.Join(params, ", "))
	b.line("entry:")
	for _, l := range slices.Sorted(maps.Keys(b.locals)) {
		b.line("  %%s%d = alloca %s", l, b.typ(b.locals[l]))
	}
	for i, l := range f.Parameters {
		b.store(l, fmt.Sprintf("%%a%d", i))
	}
	b.line("  br label %%b%d", f.Entry)
	for _, block := range f.Blocks {
		b.line("b%d:", block.ID)
		for _, o := range block.Operations {
			b.operation(o)
			if b.err != nil {
				return
			}
		}
		b.end(f, block.Terminator)
		if b.err != nil {
			return
		}
	}
	b.line("}")
}
