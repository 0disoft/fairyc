package llvmbackend

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

func (b *builder) width(t hir.Type) int {
	switch t {
	case hir.TypeU8:
		return 1
	case hir.TypeI32, hir.TypeU32, hir.TypeF32:
		return 4
	case hir.TypeI64, hir.TypeUSize, hir.TypeF64:
		return 8
	}
	b.fail("unsupported memory width %s", t)
	return 1
}

func (b *builder) pointer(o mir.Operation) {
	x := b.value(o.Operands[0])
	var y, v string
	if len(o.Operands) > 1 {
		y = b.value(o.Operands[1])
	}
	elem, _, _ := hir.RawPointerElement(o.OwnerType)
	switch o.Kind {
	case mir.OperationRawLoad:
		v = b.temp("load %s, ptr %s", b.typ(o.Type), x)
	case mir.OperationRawStore:
		b.line("  store %s %s, ptr %s", b.typ(o.Type), y, x)
		return
	case mir.OperationPointerOffset:
		v = b.temp("getelementptr %s, ptr %s, i64 %s", b.typ(elem), x, y)
	case mir.OperationPointerByteOffset:
		v = b.temp("getelementptr i8, ptr %s, i64 %s", x, y)
	case mir.OperationPointerCast:
		v = x
	case mir.OperationPointerToAddress:
		v = b.temp("ptrtoint ptr %s to i64", x)
	case mir.OperationAddressToPointer:
		v = b.temp("inttoptr i64 %s to ptr", x)
	case mir.OperationPointerDistance:
		delta := b.temp("sub i64 %s, %s", b.temp("ptrtoint ptr %s to i64", x), b.temp("ptrtoint ptr %s to i64", y))
		v = b.temp("sdiv i64 %s, %d", delta, b.width(elem))
	case mir.OperationPointerWithAddress:
		base := b.temp("ptrtoint ptr %s to i64", x)
		up := b.temp("icmp uge i64 %s, %s", y, base)
		pos := b.temp("sub i64 %s, %s", y, base)
		neg := b.temp("sub i64 %s, %s", base, y)
		bytes := b.temp("select i1 %s, i64 %s, i64 %s", up, pos, neg)
		count := b.temp("udiv i64 %s, %d", bytes, b.width(elem))
		index := b.temp("select i1 %s, i64 %s, i64 %s", up, count, b.temp("sub i64 0, %s", count))
		v = b.temp("getelementptr %s, ptr %s, i64 %s", b.typ(elem), x, index)
	}
	b.store(o.DestinationLocal, v)
}

func (b *builder) guardMemory(bad string) {
	b.next++
	id := b.next
	b.line("  br i1 %s, label %%bad%d, label %%ok%d", bad, id, id)
	b.line("bad%d:", id)
	if target.Freestanding(b.Target) {
		b.exit("0")
	} else {
		b.unit.Declarations["abort"] = "declare void @abort() noreturn"
		b.line("  call void @abort()")
		b.line("  unreachable")
	}
	b.line("ok%d:", id)
}

func (b *builder) memory(o mir.Operation, a [3]string) {
	x, y, n := a[0], a[1], a[2]
	if read, ok := hir.Endian(o.Operator); ok {
		b.decodeWord(o, x, y, read)
		return
	}
	if f, ok := hardware.Query(o.Operator); ok {
		spec, _ := target.Lookup(b.Target)
		v := "false"
		if spec.Architecture == f.Arch {
			if f.Name == "sse2" || f.Name == "neon" {
				v = "true"
			} else {
				symbol := "fy_cpu_has_" + f.Name
				b.unit.Declarations[symbol] = "declare i32 @" + symbol + "()"
				v = b.temp("icmp ne i32 %s, 0", b.temp("call i32 @%s()", symbol))
			}
		}
		b.store(o.DestinationLocal, v)
		return
	}
	switch o.Operator {
	case "simd::lanes_u8":
		b.unit.Declarations["fy_lanes_u8"] = "declare i64 @fy_lanes_u8()"
		b.store(o.DestinationLocal, b.temp("call i64 @fy_lanes_u8()"))
	case "simd::add_sat_even_u8":
		b.unit.Declarations["fy_add_sat_even_u8"] = "declare void @fy_add_sat_even_u8(ptr, i64, i8)"
		b.line("  call void @fy_add_sat_even_u8(ptr %s, i64 %s, i8 %s)", x, y, n)
	case "simd::add_sat_bytes", "simd::add_sat_u8":
		if o.Operator == "simd::add_sat_bytes" {
			x, y, n = b.temp("extractvalue %s %s, 0", viewIR, x), b.temp("extractvalue %s %s, 1", viewIR, x), y
		}
		b.unit.Declarations["fy_add_sat_u8"] = "declare void @fy_add_sat_u8(ptr, i64, i8)"
		b.line("  call void @fy_add_sat_u8(ptr %s, i64 %s, i8 %s)", x, y, n)
	case "simd::scale_f32":
		b.unit.Declarations["fy_scale_f32"] = "declare void @fy_scale_f32(ptr, i64, float)"
		b.line("  call void @fy_scale_f32(ptr %s, i64 %s, float %s)", x, y, n)
	case "compiler_barrier":
		b.line("  fence syncscope(\"singlethread\") seq_cst")
	case "byte_swap":
		t := b.typ(o.OwnerType)
		if t != "i8" {
			name := "llvm.bswap." + t
			b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(%s)", t, name, t)
			x = b.temp("call %s @%s(%s %s)", t, name, t, x)
		}
		b.store(o.DestinationLocal, x)
	case "volatile_read", "volatile_write", "read_unaligned", "write_unaligned":
		align, qual := 1, ""
		bad := b.temp("icmp eq ptr %s, null", x)
		if o.Operator == "volatile_read" || o.Operator == "volatile_write" {
			align, qual = b.width(o.OwnerType), "volatile "
			low := b.temp("and i64 %s, %d", b.temp("ptrtoint ptr %s to i64", x), align-1)
			bad = b.temp("or i1 %s, %s", bad, b.temp("icmp ne i64 %s, 0", low))
		}
		b.guardMemory(bad)
		typ := b.typ(o.OwnerType)
		if o.Operator == "volatile_read" || o.Operator == "read_unaligned" {
			b.store(o.DestinationLocal, b.temp("load %s%s, ptr %s, align %d", qual, typ, x, align))
		} else {
			b.line("  store %s%s %s, ptr %s, align %d", qual, typ, y, x, align)
		}
	case "bits::trailing_zeros", "bits::leading_zeros", "bits::count_ones":
		name, flag, arg := "llvm.ctpop.i64", "", ""
		if o.Operator != "bits::count_ones" {
			name = "llvm.cttz.i64"
			if o.Operator == "bits::leading_zeros" {
				name = "llvm.ctlz.i64"
			}
			flag, arg = ", i1 immarg", ", i1 false"
		}
		b.unit.Declarations[name] = fmt.Sprintf("declare i64 @%s(i64%s)", name, flag)
		b.store(o.DestinationLocal, b.temp("call i64 @%s(i64 %s%s)", name, x, arg))
	case "mem::fill", "mem::copy":
		n = b.temp("extractvalue %s %s, 1", viewIR, x)
		x = b.temp("extractvalue %s %s, 0", viewIR, x)
		if o.Operator == "mem::copy" {
			length := b.temp("extractvalue %s %s, 1", viewIR, y)
			y = b.temp("extractvalue %s %s, 0", viewIR, y)
			n = b.temp("select i1 %s, i64 %s, i64 %s", b.temp("icmp ult i64 %s, %s", n, length), n, length)
			b.store(o.DestinationLocal, n)
			o.Operator = "mem_move"
		} else {
			o.Operator = "mem_set"
		}
		fallthrough
	case "mem_zero", "mem_set", "mem_move", "mem_copy", "mem_compare":
		if o.Operator == "mem_zero" {
			n, y = y, "0"
		}
		if o.Operator == "mem_compare" {
			b.store(o.DestinationLocal, "0")
		}
		zero := b.temp("icmp eq i64 %s, 0", n)
		id := b.next
		b.line("  br i1 %s, label %%done%d, label %%bytes%d", zero, id, id)
		b.line("bytes%d:", id)
		bad := b.temp("icmp eq ptr %s, null", x)
		fill := o.Operator == "mem_set" || o.Operator == "mem_zero"
		if !fill {
			bad = b.temp("or i1 %s, %s", bad, b.temp("icmp eq ptr %s, null", y))
		}
		if o.Operator == "mem_copy" {
			d, s := b.temp("ptrtoint ptr %s to i64", x), b.temp("ptrtoint ptr %s to i64", y)
			delta := b.temp("select i1 %s, i64 %s, i64 %s", b.temp("icmp uge i64 %s, %s", d, s), b.temp("sub i64 %s, %s", d, s), b.temp("sub i64 %s, %s", s, d))
			bad = b.temp("or i1 %s, %s", bad, b.temp("icmp ult i64 %s, %s", delta, n))
		}
		b.guardMemory(bad)
		if target.Freestanding(b.Target) {
			b.bareMemory(o, x, y, n)
		} else if fill {
			b.unit.Declarations["llvm.memset.p0.i64"] = "declare void @llvm.memset.p0.i64(ptr, i8, i64, i1 immarg)"
			b.line("  call void @llvm.memset.p0.i64(ptr %s, i8 %s, i64 %s, i1 false)", x, y, n)
		} else if o.Operator == "mem_compare" {
			b.unit.Declarations["memcmp"] = "declare i32 @memcmp(ptr, ptr, i64)"
			cmp := b.temp("call i32 @memcmp(ptr %s, ptr %s, i64 %s)", x, y, n)
			nonneg := b.temp("select i1 %s, i32 1, i32 0", b.temp("icmp sgt i32 %s, 0", cmp))
			b.store(o.DestinationLocal, b.temp("select i1 %s, i32 -1, i32 %s", b.temp("icmp slt i32 %s, 0", cmp), nonneg))
		} else {
			name := "llvm.memcpy.p0.p0.i64"
			if o.Operator == "mem_move" {
				name = "llvm.memmove.p0.p0.i64"
			}
			b.unit.Declarations[name] = "declare void @" + name + "(ptr, ptr, i64, i1 immarg)"
			b.line("  call void @%s(ptr %s, ptr %s, i64 %s, i1 false)", name, x, y, n)
		}
		b.line("  br label %%done%d", id)
		b.line("done%d:", id)
	default:
		b.fail("unsupported memory operation %s", o.Operator)
	}
}

func (b *builder) guardPointer(x string, align int) {
	bad := b.temp("icmp eq ptr %s, null", x)
	if align > 1 {
		low := b.temp("and i64 %s, %d", b.temp("ptrtoint ptr %s to i64", x), align-1)
		bad = b.temp("or i1 %s, %s", bad, b.temp("icmp ne i64 %s, 0", low))
	}
	b.guardMemory(bad)
}

// All currently supported native targets are little endian. Test the
// offset separately so subtraction cannot turn an invalid offset into a hit.
func (b *builder) decodeWord(o mir.Operation, view, off string, read hir.EndianRead) {
	n := b.temp("extractvalue %s %s, 1", viewIR, view)
	valid := b.temp("icmp ule i64 %s, %s", off, n)
	safeOffset := b.temp("select i1 %s, i64 %s, i64 0", valid, off)
	enough := b.temp("icmp uge i64 %s, %d", b.temp("sub i64 %s, %s", n, safeOffset), read.Width)
	ok := b.temp("and i1 %s, %s", valid, enough)
	id := b.next
	t := b.typ(o.Type)
	b.line("  br i1 %s, label %%word%d, label %%short%d", ok, id, id)
	b.line("word%d:", id)
	ptr := b.temp("extractvalue %s %s, 0", viewIR, view)
	width := fmt.Sprintf("i%d", read.Width*8)
	word := b.temp("load %s, ptr %s, align 1", width, b.temp("getelementptr i8, ptr %s, i64 %s", ptr, off))
	if read.Big {
		name := "llvm.bswap." + width
		b.unit.Declarations[name] = fmt.Sprintf("declare %s @%s(%s)", width, name, width)
		word = b.temp("call %s @%s(%s %s)", width, name, width, word)
	}
	result := b.typ(read.Value)
	if width != result {
		ext := "zext"
		if read.Signed {
			ext = "sext"
		}
		word = b.temp("%s %s %s to %s", ext, width, word, result)
	}
	good := b.temp("insertvalue %s zeroinitializer, %s %s, 1", t, result, word)
	b.line("  br label %%decoded%d", id)
	b.line("short%d:", id)
	tag := b.temp("insertvalue %s zeroinitializer, i32 1, 0", t)
	failure := "i64 " + off
	if !read.OffsetError() {
		failure = "i32 " + b.temp("select i1 %s, i32 %d, i32 %d", valid, hir.ReadShort, hir.ReadOffset)
	}
	bad := b.temp("insertvalue %s %s, %s, 2", t, tag, failure)
	b.line("  br label %%decoded%d", id)
	b.line("decoded%d:", id)
	b.store(o.DestinationLocal, b.temp("phi %s [ %s, %%word%d ], [ %s, %%short%d ]", t, good, id, bad, id))
}
