package interpreter

import (
	"math/bits"

	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func (r *executionState) executeMemory(locals map[mir.LocalID]runtimeValue, op mir.Operation) error {
	if _, _, safe := hir.TypedMemorySignature(op.Operator, op.OwnerType); !safe {
		return capabilityErrorKind("raw-address", "%s requires a native backend", op.Operator)
	}
	if _, _, ok := hir.FixedIntegerSignature(op.Operator); ok {
		return r.executeFixedInteger(locals, op)
	}
	if hir.HardwareOp(op.Operator) {
		if _, ok := hardware.Query(op.Operator); ok {
			locals[op.DestinationLocal] = boolRuntimeValue(false)
			return nil
		}
		switch op.Operator {
		case "simd::add_sat_bytes":
			v, k, err := evaluateTwo(locals, op.Operands)
			if err != nil {
				return err
			}
			if v.kind != valueView || v.view() == nil || !mir.ValidMemory(op, []hir.Type{v.typ, k.typ}) {
				return capabilityError("invalid byte edit")
			}
			for i := uint64(0); i < v.view().length; i++ {
				if err := r.consumeStep(); err != nil {
					return err
				}
				x, err := v.byteAt(i)
				if err != nil {
					return err
				}
				if err := r.storeIndexed(v, i, unsignedRuntimeValue(hir.TypeU8, min(255, uint64(x)+k.u64()))); err != nil {
					return err
				}
			}
		case "simd::lanes_u8":
			locals[op.DestinationLocal] = unsignedRuntimeValue(hir.TypeUSize, 1)
		case "cpu::cache_line":
			locals[op.DestinationLocal] = unsignedRuntimeValue(hir.TypeUSize, 0)
		case "cpu::aligned":
			if _, _, err := evaluateTwo(locals, op.Operands); err != nil {
				return err
			}
			locals[op.DestinationLocal] = boolRuntimeValue(false)
		case "cpu::prefetch":
			if _, _, err := evaluateTwo(locals, op.Operands); err != nil {
				return err
			}
		case "simd::sum", "thread::sum":
			v, err := evaluateOne(locals, op.Operands)
			if err != nil {
				return err
			}
			if v.kind != valueView || v.view() == nil || !mir.ValidMemory(op, []hir.Type{v.typ}) {
				return capabilityError("invalid byte sum")
			}
			var sum uint64
			for i := uint64(0); i < v.view().length; i++ {
				if err := r.consumeStep(); err != nil {
					return err
				}
				b, err := v.byteAt(i)
				if err != nil {
					return err
				}
				sum += uint64(b)
			}
			locals[op.DestinationLocal] = unsignedRuntimeValue(hir.TypeUSize, sum)
		default:
			return capabilityError("unknown hardware operation")
		}
		return nil
	}
	switch op.Operator {
	case "bits::trailing_zeros", "bits::leading_zeros", "bits::count_ones":
		v, err := evaluateOne(locals, op.Operands)
		if err != nil {
			return err
		}
		fn := bits.OnesCount64
		if op.Operator == "bits::trailing_zeros" {
			fn = bits.TrailingZeros64
		}
		if op.Operator == "bits::leading_zeros" {
			fn = bits.LeadingZeros64
		}
		locals[op.DestinationLocal] = unsignedRuntimeValue(hir.TypeUSize, uint64(fn(v.scalar)))
		return nil
	}
	if hir.IsSIMD(op.OwnerType) {
		return r.executeSIMD(locals, op)
	}
	if op.Operator == "byte_swap" {
		value, err := evaluateOne(locals, op.Operands)
		if err != nil {
			return err
		}
		if value.kind == valueI32 && value.typ == hir.ParseType("") {
			value.typ = hir.TypeI32
		}
		if !mir.ValidMemory(op, []hir.Type{value.typ}) {
			return capabilityError("invalid byte swap")
		}
		switch value.typ {
		case hir.TypeI32, hir.TypeU32:
			value.scalar = uint64(bits.ReverseBytes32(uint32(value.scalar)))
		case hir.TypeI64, hir.TypeUSize:
			value.scalar = bits.ReverseBytes64(value.scalar)
		}
		locals[op.DestinationLocal] = value
		return nil
	}
	dst, src, err := evaluateTwo(locals, op.Operands)
	if err != nil {
		return err
	}
	if !mir.ValidMemory(op, []hir.Type{dst.typ, src.typ}) || dst.kind != valueView || dst.view() == nil {
		return capabilityError("invalid byte slice operation")
	}
	n := dst.view().length
	if read, ok := hir.Endian(op.Operator); ok {
		offset := src.u64()
		width := uint64(read.Width)
		variant, payload := "err", src
		if offset > n || width > n-offset {
			if !read.OffsetError() {
				code := uint64(hir.ReadShort)
				if offset > n {
					code = hir.ReadOffset
				}
				payload = unsignedRuntimeValue(hir.TypeU32, code)
			}
		} else {
			var word uint64
			for i := uint64(0); i < width; i++ {
				v, err := dst.byteAt(offset + i)
				if err != nil {
					return err
				}
				shift := i
				if read.Big {
					shift = width - 1 - i
				}
				word |= uint64(v) << (shift * 8)
			}
			variant = "ok"
			switch read.Value {
			case hir.TypeI64:
				shift := 64 - 8*width
				payload = i64Value(int64(word<<shift) >> shift)
			case hir.TypeU64:
				payload = runtimeValue{kind: valueStorageScalar, typ: read.Value, scalar: word}
			default:
				payload = unsignedRuntimeValue(read.Value, word)
			}
		}
		result, err := r.resultValue(variant, payload)
		if err != nil {
			return err
		}
		locals[op.DestinationLocal] = result
		return nil
	}
	copying := op.Operator == "mem::copy"
	if copying {
		if src.kind != valueView || src.view() == nil {
			return capabilityError("invalid copy source")
		}
		n = min(n, src.view().length)
	}
	for i := uint64(0); i < n; i++ {
		if err := r.consumeStep(); err != nil {
			return err
		}
		value := src
		if copying {
			value, err = r.indexedAt(src, i)
			if err != nil {
				return err
			}
		}
		if err := r.storeIndexed(dst, i, value); err != nil {
			return err
		}
	}
	if copying {
		locals[op.DestinationLocal] = runtimeValue{kind: valueUSize, scalar: n, typ: hir.TypeUSize}
	}
	return nil
}
