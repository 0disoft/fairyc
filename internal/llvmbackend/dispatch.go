package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

// Clone the verified definition inside its own cache unit. All variants
// share the baseline ABI. Recursive calls still use the public dispatcher.
func (b *builder) dispatch(f *mir.Function) {
	type variant struct {
		name, features string
		minimum        int
	}
	var variants []variant
	switch b.Target {
	case target.X8664LinuxGNU:
		variants = []variant{{"avx512f", "+avx512f", 1024}, {"avx2", "+avx2", 32}}
	case target.AArch64LinuxGNU:
		variants = []variant{{"sve2", "+sve,+sve2", 128}, {"sve", "+sve", 64}}
	case target.RISCV64LinuxGNU:
		variants = []variant{{"rvv", "+v", 64}}
	default:
		return
	}
	result, params := b.boundary(f, nil)
	ret := strings.TrimPrefix(strings.TrimPrefix(result, "signext "), "zeroext ")
	name := b.unit.Symbol
	header := fmt.Sprintf("define %s @%s(%s)", result, name, params)
	body, ok := strings.CutPrefix(b.unit.Body, header+" {")
	if !ok {
		return
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s {\nentry:\n", header)
	size := ""
	for i, t := range f.ParameterTypes {
		if t == hir.TypeUSize {
			size = fmt.Sprintf("%%a%d", i)
			break
		}
	}
	call := func(suffix string) {
		if ret == "void" {
			fmt.Fprintf(&out, "  tail call void @%s.%s(%s)\n  ret void\n", name, suffix, params)
			return
		}
		fmt.Fprintf(&out, "  %%r%s = tail call %s @%s.%s(%s)\n  ret %s %%r%s\n", suffix, result, name, suffix, params, ret, suffix)
	}
	for i, v := range variants {
		probe := "fy_cpu_has_" + v.name
		b.unit.Declarations[probe] = "declare i32 @" + probe + "()"
		if size != "" {
			fmt.Fprintf(&out, "  %%big%d = icmp uge i64 %s, %d\n  br i1 %%big%d, label %%probe%d, label %%next%d\nprobe%d:\n", i, size, v.minimum, i, i, i, i)
		}
		fmt.Fprintf(&out, "  %%cpu%d = call i32 @%s()\n  %%has%d = icmp ne i32 %%cpu%d, 0\n  br i1 %%has%d, label %%use%d, label %%next%d\nuse%d:\n", i, probe, i, i, i, i, i, i)
		call(v.name)
		fmt.Fprintf(&out, "next%d:\n", i)
	}
	call("base")
	out.WriteString("}\n")
	for _, v := range append(variants, variant{name: "base"}) {
		attr := ""
		if v.features != "" {
			attr = fmt.Sprintf(" \"target-features\"=%q", v.features)
		}
		if v.name == "avx512f" {
			attr += " \"prefer-vector-width\"=\"512\""
		}
		fmt.Fprintf(&out, "define internal %s @%s.%s(%s) noinline%s {%s\n", result, name, v.name, params, attr, body)
	}
	b.unit.Body = out.String()
}
