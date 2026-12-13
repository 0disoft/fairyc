package llvmbackend

import (
	"fmt"
	"strings"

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
		if callee == nil || len(t.Arguments) != len(callee.Parameters) {
			b.fail("unsupported call")
			return
		}
		name, result := b.names[t.Callee], b.abi(callee.ResultType, true)
		var args, params []string
		for i, arg := range t.Arguments {
			typ := b.abi(callee.ParameterTypes[i], false)
			params = append(params, typ)
			args = append(args, typ+" "+b.value(arg))
		}
		b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(%s)", result, name, strings.Join(params, ", "))
		call := fmt.Sprintf("call %s @%s(%s)", result, name, strings.Join(args, ", "))
		if callee.ResultType == hir.TypeVoid {
			b.line("  %s", call)
		} else {
			b.store(t.DestinationLocal, b.temp("%s", call))
		}
		b.line("  br label %%b%d", t.Successors[0])
	case mir.TerminatorGoto:
		b.line("  br label %%b%d", t.Successors[0])
	case mir.TerminatorReturn:
		if f.ResultType == hir.TypeVoid {
			b.line("  ret void")
		} else {
			b.line("  ret %s %s", b.typ(f.ResultType), b.value(t.ReturnValue))
		}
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
	if len(t.Successors) != 2 || len(t.SwitchOperands) == 0 {
		b.fail("unsupported switch %s", t.SwitchKind)
		return
	}
	ok, bad := t.Successors[0], t.Successors[1]
	if t.SwitchKind == "checked-array-index" && len(t.SwitchOperands) == 2 {
		recv := t.SwitchOperands[0]
		_, n, valid := hir.FixedArrayParts(b.locals[recv.Local])
		if !valid || recv.Kind != mir.OperandLocal {
			b.fail("invalid array check")
			return
		}
		b.unit.Checks++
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
	case "checked-unary":
		fail = b.temp("icmp eq %s %s, %s", typ, x, minimum)
	case "checked-arithmetic":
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
