package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

func sign(t hir.Type) string {
	if t == hir.TypeI32 || t == hir.TypeI64 {
		return "s"
	}
	return "u"
}
func (b *builder) operation(o mir.Operation) {
	b.proof.invalidate(o)
	if o.Kind == mir.OperationUnary && o.Operator == "*" {
		if value, ok := b.proof.reads[o.Operands[0].Local]; ok {
			b.unit.ReusedLoads++
			b.store(o.DestinationLocal, value)
			return
		}
	}
	if o.Kind == mir.OperationUnary && (o.Operator == "&" || o.Operator == "&mut") {
		src := o.Operands[0].Local
		b.proof.loans[o.DestinationLocal] = src
		b.store(o.DestinationLocal, fmt.Sprintf("%%s%d", src))
		return
	}
	switch o.Kind {
	case mir.OperationRawBorrowPointer:
		b.store(o.DestinationLocal, b.value(o.Operands[0]))
		return
	case mir.OperationByteSliceDataAddress, mir.OperationStrDataAddress:
		b.store(o.DestinationLocal, b.temp("extractvalue %s %s, 0", viewIR, b.value(o.Operands[0])))
		return
	case mir.OperationStrFromRawParts, mir.OperationByteSliceFromRawParts, mir.OperationMutByteSliceFromRawParts:
		data := b.value(o.Operands[1])
		if o.Kind == mir.OperationStrFromRawParts {
			b.unit.Declarations["fy_empty"] = "@fy_empty = private constant i8 0"
			data = b.temp("select i1 %s, ptr @fy_empty, ptr %s", b.temp("icmp eq ptr %s, null", data), data)
		}
		b.store(o.DestinationLocal, b.descriptor(data, b.value(o.Operands[2])))
		return
	case mir.OperationScalarCast:
		src := o.Operands[0]
		if hir.F32Cast(o.OwnerType, o.Type) {
			b.floatCast(o)
			return
		}
		if !hir.ValuePreservingIntegerCast(o.OwnerType, o.Type) {
			b.fail("unsupported scalar cast")
			return
		}
		v := b.value(src)
		if b.typ(o.OwnerType) != b.typ(o.Type) {
			op := "zext"
			if o.OwnerType == hir.TypeI32 {
				op = "sext"
			}
			v = b.temp("%s %s %s to %s", op, b.typ(o.OwnerType), v, b.typ(o.Type))
		}
		b.store(o.DestinationLocal, v)
		return
	case mir.OperationResourceConstruct, mir.OperationMove, mir.OperationDrop, mir.OperationBurn, mir.OperationDropFlagInit, mir.OperationDropFlagClear, mir.OperationInitialize:
		b.owned(o)
		return
	case mir.OperationFieldRead, mir.OperationFieldStore, mir.OperationFieldBorrow:
		b.field(o)
		return
	case mir.OperationStorageBorrow, mir.OperationStorageBorrowMut:
		if elem, ok := hir.IndexedViewElement(o.Type); ok && hir.NativeStorageLane(elem) && len(o.Operands) == 3 {
			b.store(o.DestinationLocal, b.descriptor(b.value(o.Operands[1]), b.value(o.Operands[2])))
		} else {
			b.fail("unsupported storage element")
		}
		return
	case mir.OperationSharedReborrow:
		b.store(o.DestinationLocal, b.value(o.Operands[0]))
		return
	case mir.OperationDerefStore:
		b.line("  store %s %s, ptr %s", b.typ(o.Type), b.value(o.Operands[1]), b.value(o.Operands[0]))
		return
	case mir.OperationResultSwitch:
		return
	case mir.OperationEnumConstruct, mir.OperationResultConstruct, mir.OperationOptionConstruct:
		b.constructTag(o)
		return
	case mir.OperationEnumPayload, mir.OperationResultPayload, mir.OperationOptionPayload:
		b.payload(o)
		return
	case mir.OperationRawAddress:
		b.store(o.DestinationLocal, fmt.Sprintf("%%s%d", o.Operands[0].Local))
		return
	case mir.OperationRawLoad, mir.OperationRawStore, mir.OperationPointerOffset, mir.OperationPointerByteOffset, mir.OperationPointerDistance, mir.OperationPointerToAddress, mir.OperationAddressToPointer, mir.OperationPointerCast, mir.OperationPointerWithAddress:
		b.pointer(o)
		return
	case mir.OperationStructConstruct:
		r := b.records[o.Type]
		if r == nil {
			b.fail("unknown record")
			return
		}
		v := "zeroinitializer"
		for i, name := range o.Fields {
			for j, f := range r.def.Fields {
				if f.Name == name {
					v = b.temp("insertvalue %s %s, %s %s, %d", r.ir, v, b.typ(f.Type), b.value(o.Operands[i]), j)
					break
				}
			}
		}
		b.store(o.DestinationLocal, v)
		return
	case mir.OperationArrayBorrowView, mir.OperationViewLength, mir.OperationViewEmpty, mir.OperationViewIndex, mir.OperationViewSlice, mir.OperationViewIndexStore, mir.OperationViewElementBorrow:
		b.view(o)
		return
	case mir.OperationViewIndexCheck, mir.OperationViewSliceCheck:
		return
	case mir.OperationArrayConstruct:
		elem, n, ok := hir.FixedArrayParts(o.Type)
		if !ok || uint64(len(o.Operands)) != n {
			b.fail("unsupported array initializer")
			return
		}
		if elem == hir.TypeU8 {
			zero := true
			for _, arg := range o.Operands {
				if arg.Kind != mir.OperandU8 || arg.U64 != 0 {
					zero = false
					break
				}
			}
			if zero {
				// An aggregate zero store can turn into an unresolved memset
				// even with -ffreestanding. Use the existing private byte loop.
				if n > 0 && target.Freestanding(b.Target) && !b.proof.promotes(o.DestinationLocal) {
					b.fillBareBytes(fmt.Sprintf("%%s%d", o.DestinationLocal), "0", fmt.Sprint(n))
					return
				}
				b.store(o.DestinationLocal, "zeroinitializer")
				return
			}
		}
		if b.proof.promotes(o.DestinationLocal) {
			value := "zeroinitializer"
			for i, arg := range o.Operands {
				value = b.temp("insertvalue %s %s, %s %s, %d", b.typ(o.Type), value, b.typ(elem), b.value(arg), i)
			}
			b.store(o.DestinationLocal, value)
			return
		}
		for i, arg := range o.Operands {
			addr := b.temp("getelementptr %s, ptr %%s%d, i64 0, i64 %d", b.typ(o.Type), o.DestinationLocal, i)
			b.line("  store %s %s, ptr %s", b.typ(elem), b.value(arg), addr)
		}
		return
	case mir.OperationArrayIndex, mir.OperationArrayIndexStore, mir.OperationArrayLength:
		recv := o.Operands[0]
		elem, n, ok := hir.FixedArrayParts(b.locals[recv.Local])
		if !ok || recv.Kind != mir.OperandLocal {
			b.fail("unsupported array receiver")
			return
		}
		if o.Kind == mir.OperationArrayLength {
			b.store(o.DestinationLocal, fmt.Sprint(n))
			return
		}
		index := b.arrayIndex(o.Operands[1])
		addr := b.temp("getelementptr %s, ptr %%s%d, i64 0, i64 %s", b.typ(b.locals[recv.Local]), recv.Local, index)
		if o.Kind == mir.OperationArrayIndex {
			b.store(o.DestinationLocal, b.temp("load %s, ptr %s", b.typ(elem), addr))
		} else {
			b.line("  store %s %s, ptr %s", b.typ(elem), b.value(o.Operands[2]), addr)
		}
		return
	case mir.OperationArrayIndexCheck, mir.OperationUse, mir.OperationArithmeticCheck, mir.OperationCheckedDivision:
		return // Guarded by the verified block terminator.
	case mir.OperationAssign, mir.OperationUnary, mir.OperationBinary, mir.OperationMemory, mir.OperationAssembly:
	default:
		b.fail("unsupported native operation %s", o.Kind)
		return
	}
	if o.Kind == mir.OperationMemory && (strings.HasPrefix(o.Operator, "atomic::") || strings.HasPrefix(o.Operator, "atomic_local::")) {
		b.atomic(o)
		return
	}
	var a [3]string
	for i, arg := range o.Operands {
		if i >= len(a) {
			b.fail("too many operands")
			return
		}
		a[i] = b.value(arg)
	}
	x, y := a[0], a[1]
	var v string
	switch o.Kind {
	case mir.OperationAssign:
		v = x
	case mir.OperationUnary:
		t := b.typ(o.Type)
		switch o.Operator {
		case "*":
			l := o.Operands[0].Local
			v = b.temp("load %s, ptr %s", t, x)
			if elem, mut, ok := hir.BorrowElement(b.locals[l]); ok && !mut && elem == o.Type && scalarSize(elem) > 0 && b.proof.addresses[l] == 0 {
				b.proof.reads[l] = v
			}
		case "-":
			if o.Type == hir.TypeF32 {
				v = b.temp("fneg float %s", x)
				break
			}
			v = b.temp("sub %s 0, %s", t, x)
		case "+":
			v = x
		case "!", "~":
			v = b.temp("xor %s %s, -1", t, x)
		default:
			b.fail("unsupported unary %s", o.Operator)
		}
	case mir.OperationBinary:
		t, s := b.typ(o.OwnerType), sign(o.OwnerType)
		op := map[string]string{"+": "add", "-": "sub", "*": "mul", "/": s + "div", "%": s + "rem", "&": "and", "|": "or", "^": "xor", "==": "icmp eq", "!=": "icmp ne", "<": "icmp " + s + "lt", "<=": "icmp " + s + "le", ">": "icmp " + s + "gt", ">=": "icmp " + s + "ge"}[o.Operator]
		if hir.IsFloatScalar(o.OwnerType) {
			op = map[string]string{"+": "fadd", "-": "fsub", "*": "fmul", "/": "fdiv", "==": "fcmp oeq", "!=": "fcmp une", "<": "fcmp olt", ">": "fcmp ogt", "<=": "fcmp ole", ">=": "fcmp oge"}[o.Operator]
		}
		if o.Operator == "<<" {
			op = "shl"
		} else if o.Operator == ">>" {
			op = "lshr"
			if s == "s" {
				op = "ashr"
			}
		}
		if op == "" {
			b.fail("unsupported binary %s", o.Operator)
			return
		}
		v = b.temp("%s %s %s, %s", op, t, x, y)
	case mir.OperationMemory:
		if !hir.IsSIMD(o.OwnerType) {
			b.memory(o, a)
			return
		}
		lane, n := hir.SIMDShape(o.OwnerType)
		if n == 0 {
			b.fail("unsupported intrinsic %s", o.Operator)
			return
		}
		vec, elem := b.typ(o.OwnerType), b.typ(lane)
		switch o.Operator {
		case "simd::load", "simd::store", "simd::load_unaligned", "simd::store_unaligned":
			align := hir.SIMDAlignment(o.OwnerType)
			if strings.HasSuffix(o.Operator, "_unaligned") {
				align = 1
			}
			b.guardPointer(x, align)
			if o.Type == hir.TypeVoid {
				b.line("  store %s %s, ptr %s, align %d", vec, y, x, align)
				return
			}
			v = b.temp("load %s, ptr %s, align %d", vec, x, align)
		case "simd::dot_u8":
			v = b.byteDot(x, y)
		case "simd::read", "simd::write", "simd::mask_select", "simd::compress", "simd::expand", "simd::masked_load", "simd::masked_store", "simd::tail_mask":
			v = b.maskedVector(o, a)
			if o.Type == hir.TypeVoid {
				return
			}
		case "simd::reduce_add", "simd::min", "simd::max", "simd::add_sat", "simd::sub_sat", "simd::fma", "simd::shuffle", "simd::mask_bits", "simd::gather":
			v = b.vectorOp(o, a)
		case "simd::equal", "simd::greater", "simd::select":
			bits := fmt.Sprintf("<%d x i%d>", n, hir.SIMDMaskBits(o.OwnerType))
			if o.Operator == "simd::select" {
				z := a[2]
				if bits != vec {
					x = b.temp("bitcast %s %s to %s", vec, x, bits)
					y = b.temp("bitcast %s %s to %s", vec, y, bits)
					z = b.temp("bitcast %s %s to %s", vec, z, bits)
				}
				v = b.temp("xor %s %s, %s", bits, z, b.temp("and %s %s, %s", bits, x, b.temp("xor %s %s, %s", bits, y, z)))
			} else {
				op := "icmp eq"
				if o.Operator == "simd::greater" {
					op = "icmp " + sign(lane) + "gt"
				}
				if hir.IsFloatScalar(lane) {
					op = "fcmp oeq"
					if o.Operator == "simd::greater" {
						op = "fcmp ogt"
					}
				}
				cmp := b.temp("%s %s %s, %s", op, vec, x, y)
				v = b.temp("sext <%d x i1> %s to %s", n, cmp, bits)
			}
			if bits != vec {
				v = b.temp("bitcast %s %s to %s", bits, v, vec)
			}
		case "simd::splat":
			first := b.temp("insertelement %s poison, %s %s, i32 0", vec, elem, x)
			v = b.temp("shufflevector %s %s, %s poison, <%d x i32> zeroinitializer", vec, first, vec, n)
		case "simd::extract":
			valid := b.temp("icmp ult i64 %s, %d", y, n)
			lane := b.temp("extractelement %s %s, i64 %s", vec, x, y)
			v = b.temp("select i1 %s, %s %s, %s zeroinitializer", valid, elem, lane, elem)
		case "simd::add", "simd::sub", "simd::mul", "simd::and", "simd::or", "simd::xor":
			op := o.Operator[6:]
			if hir.IsFloatScalar(lane) {
				op = "f" + op
			}
			v = b.temp("%s %s %s, %s", op, vec, x, y)
		default:
			b.fail("unsupported vector operation %s", o.Operator)
		}
	case mir.OperationAssembly:
		v = b.assembly(o, x, y)
		if o.Type == hir.TypeVoid {
			return
		}
	}
	if v == "" {
		b.fail("invalid operation %s", o.Kind)
		return
	}
	b.store(o.DestinationLocal, v)
}

func (b *builder) assembly(o mir.Operation, x, y string) string {
	rv := b.Target == target.RISCV64LinuxGNU || b.Target == target.RISCV64NoneELF
	arm := b.Target == target.AArch64LinuxGNU
	if arm != (o.Field == "aarch64") || rv != (o.Field == "riscv64") {
		b.fail("asm target %s does not match %s", o.Field, b.Target)
		return ""
	}
	var constraints, args []string
	op, t := o.Operator, b.typ(o.Type)
	switch hir.AssemblyFormOf(op) {
	case hir.AssemblyNoOperands, hir.AssemblyFence:
	case hir.AssemblyUnary:
		op += " $0"
		constraints = []string{"=r", "0"}
		args = []string{t + " " + x}
	case hir.AssemblyMove:
		op += " $1, $0"
		constraints = []string{"=r", "r"}
		args = []string{t + " " + x}
	case hir.AssemblyBinary:
		constraints = []string{"=r", "r", "0"}
		args = []string{t + " " + x, t + " " + y}
		if arm {
			if t == "i32" {
				op += " ${0:w}, ${0:w}, ${1:w}"
			} else {
				op += " $0, $0, $1"
			}
		} else if rv {
			if t == "i32" && (op == "add" || op == "sub" || op == "mul") {
				op += "w"
			}
			op += " $0, $0, $1"
		} else {
			op += " $1, $0"
		}
	default:
		b.fail("unsupported native assembly %s", op)
		return ""
	}
	for _, reg := range o.Fields {
		if reg == "cc" {
			reg = "flags"
		}
		constraints = append(constraints, "~{"+reg+"}")
	}
	if o.Variant == "barrier" {
		constraints = append(constraints, "~{memory}")
	}
	call := "call " + t + " asm sideeffect \"" + op + "\", \"" + strings.Join(constraints, ",") + "\"(" + strings.Join(args, ", ") + ")"
	if t == "void" {
		b.line("  %s", call)
		return ""
	}
	return b.temp("%s", call)
}

func (b *builder) arrayIndex(o mir.Operand) string {
	if o.Kind != mir.OperandUSize && (o.Kind != mir.OperandLocal || b.locals[o.Local] != hir.TypeUSize) {
		b.fail("expected usize index")
		return ""
	}
	return b.value(o)
}

// Branch before fptosi/fptoui so an invalid operand cannot produce poison.
func (b *builder) floatCast(o mir.Operation) {
	x := b.value(o.Operands[0])
	if o.Type == hir.TypeF32 {
		b.store(o.DestinationLocal, b.temp("%sitofp i32 %s to float", sign(o.OwnerType), x))
		return
	}
	low, high := "oge float %s, -2.147483648e+09", "2.147483648e+09"
	if o.Type == hir.TypeU32 {
		low, high = "ogt float %s, -1.0", "4.294967296e+09"
	}
	valid := b.temp("and i1 %s, %s", b.temp("fcmp "+low, x), b.temp("fcmp olt float %s, %s", x, high))
	id := b.next
	b.line("  br i1 %s, label %%cast_ok%d, label %%cast_fail%d", valid, id, id)
	b.line("cast_fail%d:", id)
	b.end(nil, mir.Terminator{Kind: mir.TerminatorTrap, TrapCategories: []string{"integer-overflow"}})
	b.line("cast_ok%d:", id)
	b.store(o.DestinationLocal, b.temp("fpto%si float %s to i32", sign(o.Type), x))
}
