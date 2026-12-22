package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func (e *analysisBuilder) inspectMemory(index int, op mir.Operation) error {
	if op.Operator == "bits::u64_to_i64_bits" {
		e.i64Helpers.bitcast = true
	}
	types := make([]hir.Type, len(op.Operands))
	for i, v := range op.Operands {
		t, err := e.operandType(index, v)
		if err != nil {
			return err
		}
		types[i] = t
	}
	if !mir.ValidMemory(op, types) {
		return fmt.Errorf("invalid memory intrinsic")
	}
	if hir.HardwareOp(op.Operator) {
		if e.targetSpec.OperatingSystem != "linux" {
			return CapabilityError{Function: e.functions[index].Name, Feature: "Linux hardware intrinsics"}
		}
		e.features["cpu-hardware"] = struct{}{}
		if op.Operator == "simd::add_sat_bytes" || op.Operator == "simd::lanes_u8" || op.Operator == "simd::add_sat_even_u8" || op.Operator == "simd::add_sat_u8" || op.Operator == "simd::scale_f32" {
			e.features["cpu-scale"] = struct{}{}
		}
		if op.Operator == "simd::sum" || op.Operator == "thread::sum" {
			e.features["cpu-sum"] = struct{}{}
		}
		if op.Operator == "thread::sum" {
			e.features["cpu-thread"] = struct{}{}
		}
	}
	if hir.IsSIMD(op.OwnerType) {
		e.features["simd128"] = struct{}{}
	}
	switch op.Operator {
	case "compiler_barrier":
		e.features["compiler-barrier"] = struct{}{}
	case "volatile_read", "volatile_write":
		if !e.targetSpec.SupportsVolatileScalar(op.OwnerType.String()) {
			return CapabilityError{Function: e.functions[index].Name, Feature: "volatile " + op.OwnerType.String()}
		}
	}
	if read, ok := hir.Endian(op.Operator); ok {
		if read.Signed {
			e.i64Helpers.bitcast = true
		}
		_, _, feature, ok := e.resultCSpec(op.Type)
		if !ok {
			return fmt.Errorf("missing byte read result type")
		}
		e.features[feature] = struct{}{}
	}
	return nil
}

func (e *emitter) emitMemory(out *strings.Builder, op mir.Operation, cpu string) error {
	var args [3]string
	for i, v := range op.Operands {
		s, err := cOperand(v)
		if err != nil {
			return err
		}
		args[i] = s
	}
	if hir.IsSIMD(op.OwnerType) {
		return emitSIMD(out, op, args, cpu)
	}
	if hir.HardwareOp(op.Operator) {
		return emitHardware(out, op, args)
	}
	a, b, n := args[0], args[1], args[2]
	dst := fmt.Sprintf("fy_l_%d", op.DestinationLocal)
	if read, ok := hir.Endian(op.Operator); ok {
		tag, found := e.analysis.taggedByType[op.Type]
		if !found {
			return fmt.Errorf("missing byte read tag")
		}
		fmt.Fprintf(out, "    { uintptr_t offset = %s, length = (%s).length;\n", b, a)
		failure := "offset"
		if !read.OffsetError() {
			failure = fmt.Sprintf("(offset > length ? %d : %d)", hir.ReadOffset, hir.ReadShort)
		}
		fmt.Fprintf(out, "      if (offset > length || length - offset < %d) %s = (fy_tagged_%d){ .tag = FY_RESULT_ERR, .p_1 = %s };\n", read.Width, dst, tag, failure)
		fmt.Fprintf(out, "      else { const uint8_t *p = (%s).data + offset;\n", a)
		width := 32
		if read.Width == 8 || read.Signed {
			width = 64
		}
		fmt.Fprintf(out, "        uint%d_t word = ", width)
		for i := 0; i < read.Width; i++ {
			if i != 0 {
				out.WriteString(" | ")
			}
			j := i
			if read.Big {
				j = read.Width - 1 - i
			}
			fmt.Fprintf(out, "((uint%d_t)p[%d] << %d)", width, j, 8*i)
		}
		out.WriteString(";\n")
		value := "word"
		if read.Signed {
			if read.Width < 8 {
				fmt.Fprintf(out, "        if (word & (UINT64_C(1) << %d)) word |= UINT64_MAX << %d;\n", read.Width*8-1, read.Width*8)
			}
			value = "fy_bits_to_i64(word)"
		}
		fmt.Fprintf(out, "        %s = (fy_tagged_%d){ .tag = FY_RESULT_OK, .p_0 = %s }; } }\n", dst, tag, value)
		return nil
	}
	if _, _, ok := hir.FixedIntegerSignature(op.Operator); ok {
		return e.emitFixedInteger(out, op, dst, a, b)
	}
	switch op.Operator {
	case "compiler_barrier":
		if e.cxx23 {
			out.WriteString("    std::atomic_signal_fence(std::memory_order_seq_cst);\n")
		} else {
			out.WriteString("    atomic_signal_fence(memory_order_seq_cst);\n")
		}
		return nil
	case "volatile_read", "volatile_write":
		typ, err := e.analysis.cValueType(op.OwnerType)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "    if (!%s || (uintptr_t)%s %% sizeof(%s) != 0) abort();\n", a, a, typ)
		if op.Operator == "volatile_read" {
			fmt.Fprintf(out, "    %s = *(const volatile %s *)%s;\n", dst, typ, a)
		} else {
			fmt.Fprintf(out, "    *(volatile %s *)%s = %s;\n", typ, a, b)
		}
		return nil
	case "read_unaligned":
		fmt.Fprintf(out, "    if (!%s) abort();\n    memcpy(&%s, %s, sizeof(%s));\n", a, dst, a, dst)
		return nil
	case "write_unaligned", "byte_swap":
		typ, err := e.analysis.cValueType(op.OwnerType)
		if err != nil {
			return err
		}
		if op.Operator == "write_unaligned" {
			fmt.Fprintf(out, "    { %s value = %s; if (!%s) abort(); memcpy(%s, &value, sizeof(value)); }\n", typ, b, a, a)
		} else {
			fmt.Fprintf(out, "    { %s value = %s; unsigned char bytes[sizeof(value)];\n", typ, a)
			out.WriteString("      for (uintptr_t i = 0; i < sizeof(value); ++i) bytes[i] = ((const unsigned char *)&value)[sizeof(value)-1-i];\n")
			fmt.Fprintf(out, "      memcpy(&%s, bytes, sizeof(value)); }\n", dst)
		}
		return nil
	case "bits::trailing_zeros", "bits::leading_zeros", "bits::count_ones":
		fmt.Fprintf(out, "    { uint64_t x_bits = %s; %s = 0; ", a, dst)
		switch op.Operator {
		case "bits::count_ones":
			fmt.Fprintf(out, "while (x_bits) { x_bits &= x_bits - 1; ++%s; }", dst)
		case "bits::trailing_zeros":
			fmt.Fprintf(out, "if (!x_bits) %s = 64; else while (!(x_bits & 1)) { x_bits >>= 1; ++%s; }", dst, dst)
		default:
			fmt.Fprintf(out, "if (!x_bits) %s = 64; else while (!(x_bits >> 63)) { x_bits <<= 1; ++%s; }", dst, dst)
		}
		out.WriteString(" }\n")
		return nil
	case "mem::copy":
		fmt.Fprintf(out, "    %s = (%s).length < (%s).length ? (%s).length : (%s).length;\n", dst, a, b, a, b)
		fmt.Fprintf(out, "    if (%s) memmove((%s).data, (%s).data, %s);\n", dst, a, b, dst)
		return nil
	case "mem::fill":
		fmt.Fprintf(out, "    if ((%s).length) memset((%s).data, %s, (%s).length);\n", a, a, b, a)
		return nil
	case "mem_zero":
		n, b = b, "0"
	case "mem_compare":
		fmt.Fprintf(out, "    %s = 0;\n", dst)
	}
	fmt.Fprintf(out, "    if (%s) {\n        if (!%s) abort();\n", n, a)
	if op.Operator == "mem_compare" || op.Operator == "mem_copy" || op.Operator == "mem_move" {
		fmt.Fprintf(out, "        if (!%s) abort();\n", b)
	}
	switch op.Operator {
	case "mem_copy":
		fmt.Fprintf(out, "        uintptr_t d = (uintptr_t)%s, s = (uintptr_t)%s, count = %s;\n        if ((d >= s ? d - s : s - d) < count) abort();\n        memcpy(%s, %s, %s);\n", a, b, n, a, b, n)
	case "mem_move":
		fmt.Fprintf(out, "        memmove(%s, %s, %s);\n", a, b, n)
	case "mem_set", "mem_zero":
		fmt.Fprintf(out, "        memset(%s, %s, %s);\n", a, b, n)
	case "mem_compare":
		fmt.Fprintf(out, "        int order = memcmp(%s, %s, %s);\n        %s = (order > 0) - (order < 0);\n", a, b, n, dst)
	default:
		return fmt.Errorf("unknown memory intrinsic")
	}
	out.WriteString("    }\n")
	return nil
}
