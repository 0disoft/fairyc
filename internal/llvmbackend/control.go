package llvmbackend

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/cruntime"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

func (b *builder) exit(value string) {
	if b.Target == target.RISCV64NoneELF {
		b.unit.Declarations["llvm.trap"] = "declare void @llvm.trap()"
		b.line("  call void @llvm.trap()")
		b.line("  unreachable")
		return
	}
	b.unit.Declarations["_Exit"] = "declare void @_Exit(i32) noreturn"
	b.line("  call void @_Exit(i32 %s)", value)
	b.line("  unreachable")
}
func (b *builder) end(f *mir.Function, t mir.Terminator) {
	switch t.Kind {
	case mir.TerminatorCall:
		callee := b.funcs[t.Callee]
		if callee == nil || len(t.Arguments) != len(callee.ParameterTypes) {
			b.fail("unsupported call")
			return
		}
		b.call(callee, t)
		b.line("  br label %%b%d", t.Successors[0])
	case mir.TerminatorGoto:
		b.line("  br label %%b%d", t.Successors[0])
	case mir.TerminatorReturn:
		b.ret(f, t)
	case mir.TerminatorTrap:
		if len(t.TrapCategories) == 0 {
			b.fail("missing trap category")
			return
		}
		code := map[string]int{"bounds": 1, "integer-overflow": 2, "division-by-zero": 3, "signed-division-overflow": 4, "invalid-shift": 5, "assertion-failed": 6, "unreachable": 7}[t.TrapCategories[0]]
		if code == 0 {
			b.fail("unknown trap category")
			return
		}
		b.exit(fmt.Sprint(cruntime.NativeTrapExitBase + code))
	case mir.TerminatorUnreachable:
		b.exit(fmt.Sprint(cruntime.NativeTrapExitBase + 7))
	case mir.TerminatorSwitch:
		b.branch(t)
	default:
		b.fail("unsupported terminator %s", t.Kind)
	}
}
func (b *builder) branch(t mir.Terminator) {
	if t.SwitchKind == "result" || t.SwitchKind == "option" || t.SwitchKind == "enum" {
		b.tagBranch(t)
		return
	}
	if len(t.Successors) != 2 || len(t.SwitchOperands) == 0 {
		b.fail("unsupported switch %s", t.SwitchKind)
		return
	}
	ok, bad := t.Successors[0], t.Successors[1]
	if t.SwitchKind == "checked-view-index" || t.SwitchKind == "checked-view-slice" {
		b.viewCheck(t)
		return
	}
	if t.SwitchKind == "checked-array-index" && len(t.SwitchOperands) == 2 {
		recv := t.SwitchOperands[0]
		_, n, valid := hir.FixedArrayParts(b.locals[recv.Local])
		if !valid || recv.Kind != mir.OperandLocal {
			b.fail("invalid array check")
			return
		}
		b.unit.Bounds++
		b.unit.Checks++
		if b.provenIndex(t.SwitchOperands[1], n) {
			b.unit.ProvenBounds++
			b.line("  br label %%b%d", ok)
			return
		}
		cond := b.temp("icmp ult i64 %s, %d", b.arrayIndex(t.SwitchOperands[1]), n)
		b.line("  br i1 %s, label %%b%d, label %%b%d", cond, ok, bad)
		return
	}
	x := b.value(t.SwitchOperands[0])
	if t.SwitchKind == "bool" || t.SwitchKind == "assert" {
		b.line("  br i1 %s, label %%b%d, label %%b%d", x, ok, bad)
		return
	}
	b.unit.Checks++
	typ, s := b.typ(t.SwitchType), sign(t.SwitchType)
	minimum := "-2147483648"
	if typ == "i64" {
		minimum = "-9223372036854775808"
	}
	var y, fail string
	if len(t.SwitchOperands) == 2 {
		y = b.value(t.SwitchOperands[1])
	}
	switch t.SwitchKind {
	case "checked-shift":
		width := map[string]int{"i8": 8, "i32": 32, "i64": 64}[typ]
		fail = b.temp("icmp uge %s %s, %d", typ, y, width)
		if t.Operator == "<<" {
			b.line("  br i1 %s, label %%b%d, label %%shift%d", fail, bad, b.next)
			b.line("shift%d:", b.next)
			shifted := b.temp("shl %s %s, %s", typ, x, y)
			reverse := "lshr"
			if s == "s" {
				reverse = "ashr"
			}
			restored := b.temp("%s %s %s, %s", reverse, typ, shifted, y)
			overflow := b.temp("icmp ne %s %s, %s", typ, restored, x)
			b.line("  br i1 %s, label %%overflow%d, label %%b%d", overflow, b.next, ok)
			b.line("overflow%d:", b.next)
			b.exit(fmt.Sprint(cruntime.NativeTrapExitBase + 2))
			return
		}
	case "checked-unary":
		fail = b.temp("icmp eq %s %s, %s", typ, x, minimum)
	case "checked-arithmetic":
		if b.provenIncrement(t) {
			b.line("  br label %%b%d", ok)
			return
		}
		op := map[string]string{"+": "add", "-": "sub", "*": "mul"}[t.Operator]
		if op == "" {
			b.fail("unsupported checked arithmetic")
			return
		}
		name := "llvm." + s + op + ".with.overflow." + typ
		pair := "{ " + typ + ", i1 }"
		b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(%s, %s)", pair, name, typ, typ)
		result := b.temp("call %s @%s(%s %s, %s %s)", pair, name, typ, x, typ, y)
		fail = b.temp("extractvalue %s %s, 1", pair, result)
	case "checked-division":
		fail = b.temp("icmp eq %s %s, 0", typ, y)
		if s == "s" {
			a := b.temp("icmp eq %s %s, %s", typ, x, minimum)
			d := b.temp("icmp eq %s %s, -1", typ, y)
			overflow := b.temp("and i1 %s, %s", a, d)
			b.line("  br i1 %s, label %%divtrap%d, label %%divok%d", overflow, b.next, b.next)
			b.line("divtrap%d:", b.next)
			b.exit(fmt.Sprint(cruntime.NativeTrapExitBase + 4))
			b.line("divok%d:", b.next)
		}
	default:
		b.fail("unsupported switch %s", t.SwitchKind)
		return
	}
	b.line("  br i1 %s, label %%b%d, label %%b%d", fail, bad, ok)
}
