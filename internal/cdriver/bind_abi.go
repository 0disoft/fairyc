package cdriver

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/target"
)

// A binding uses the same scalar widths and natural record alignment as the
// target layout engine. Pointers have layout but never imply ownership.
type bindingABI struct {
	id                  target.ID
	engine              *layout.Engine
	types, factory      map[string]string
	long, size, pointer uint64
}

func headerABI(triple string, unit cDecl) (bindingABI, error) {
	id := target.ID(triple)
	if id == "" {
		host, err := HostNativeTarget()
		if err != nil {
			return bindingABI{}, err
		}
		id = host
	}
	switch id {
	case target.X8664LinuxGNU, target.X8664WindowsMSVC, target.AArch64LinuxGNU, target.RISCV64LinuxGNU:
	default:
		return bindingABI{}, fmt.Errorf("unsupported C review target %q", id)
	}
	spec, _ := target.Lookup(id)
	engine, err := layout.New(spec)
	if err != nil {
		return bindingABI{}, err
	}
	l, err := engine.Of(layout.Type{Kind: layout.KindCScalar, Name: "c.long"})
	if err != nil {
		return bindingABI{}, err
	}
	size, err := engine.Of(layout.Type{Kind: layout.KindCScalar, Name: "c.size_t"})
	if err != nil {
		return bindingABI{}, err
	}
	a := bindingABI{id: id, engine: engine, long: l.SizeBytes, size: size.SizeBytes, pointer: uint64(spec.Pointer.SizeBytes)}
	a.types = map[string]string{"signed char": "i8", "unsigned char": "u8", "short": "i16", "unsigned short": "u16", "int": "i32", "unsigned int": "u32", "long": fmt.Sprintf("i%d", 8*a.long), "unsigned long": fmt.Sprintf("u%d", 8*a.long), "long long": "i64", "unsigned long long": "u64", "float": "f32", "double": "f64", "size_t": "usize", "ptrdiff_t": "isize"}
	a.factory = map[string]string{"i32": "int", "u32": "unsigned int", "f32": "float", "f64": "double"}
	wide := "long"
	if a.long != 8 {
		wide = "long long"
	}
	for _, t := range []string{"i64", "isize"} {
		a.factory[t] = wide
	}
	for _, t := range []string{"u64", "usize"} {
		a.factory[t] = "unsigned " + wide
	}
	for _, d := range unit.Inner {
		if d.Kind == "TypedefDecl" && !d.IsImplicit && d.Name != "size_t" && d.Name != "ptrdiff_t" {
			if t := a.resolve(d); t != "" {
				a.types[d.Name] = t
			}
		}
	}
	return a, nil
}
func (a bindingABI) resolve(d cDecl) string {
	if t := a.types[d.Type.QualType]; t != "" {
		return t
	}
	return a.types[d.Type.DesugaredQualType]
}

func (a bindingABI) record(d cDecl) (recordABI, bool) {
	if d.TagUsed != "struct" || len(d.Inner) == 0 || d.macro() {
		return recordABI{}, false
	}
	t := layout.Type{Kind: layout.KindStruct}
	for _, f := range d.Inner {
		if f.Kind != "FieldDecl" || f.IsBitfield || f.macro() || len(f.Inner) != 0 || !bindingName(f.Name) {
			return recordABI{}, false
		}
		v := layout.Type{Kind: layout.KindLanguageScalar, Name: a.resolve(f)}
		if strings.HasSuffix(f.Type.QualType, "*") {
			v = layout.Type{Kind: layout.KindPointer}
		}
		t.Fields = append(t.Fields, layout.Field{Name: f.Name, Type: v})
	}
	r, err := a.engine.Of(t)
	if err != nil {
		return recordABI{}, false
	}
	result := recordABI{Size: int(8 * r.SizeBytes), Alignment: int(8 * r.AlignmentBytes)}
	for _, f := range r.Fields {
		result.Fields = append(result.Fields, int(8*f.OffsetBytes))
	}
	return result, true
}

// Compile assertions without linking or executing any code from the header.
func (a bindingABI) verify(ctx context.Context, path string, unit cDecl, functions map[string]bool, records map[string]bool) error {
	var b strings.Builder
	b.WriteString("#include \"adapter.h\"\n#include <stddef.h>\n")
	fmt.Fprintf(&b, "_Static_assert(sizeof(long)==%d && sizeof(size_t)==%d && sizeof(void*)==%d, \"target ABI\");\n", a.long, a.size, a.pointer)
	signatures := cSignatures(unit)
	for _, name := range slices.Sorted(maps.Keys(functions)) {
		sig, ok := signatures[name]
		if !ok {
			return fmt.Errorf("unverified C signature %s", name)
		}
		ret, params, _ := strings.Cut(sig, "(")
		fmt.Fprintf(&b, "#ifdef %s\n#error macro binding\n#endif\n_Static_assert(_Generic(&%s, %s (*)(%s: 1, default: 0), \"signature %s\");\n", name, name, ret, params, name)
	}
	for _, d := range unit.Inner {
		if d.Kind != "RecordDecl" || !records[d.Name] {
			continue
		}
		r, ok := a.record(d)
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "_Static_assert(sizeof(struct %s)==%d && _Alignof(struct %s)==%d, \"layout %s\");\n", d.Name, r.Size/8, d.Name, r.Alignment/8, d.Name)
		for i, f := range d.Inner {
			fmt.Fprintf(&b, "_Static_assert(offsetof(struct %s,%s)==%d, \"offset %s.%s\");\n", d.Name, f.Name, r.Fields[i]/8, d.Name, f.Name)
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(data) > limit {
		return fmt.Errorf("binding header exceeds 4 MiB")
	}
	if err != nil {
		return err
	}
	return checkBindingProbe(ctx, a.id, path, data, b.String())
}
