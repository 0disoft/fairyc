package interpreter

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// A vector payload is immutable after construction, including across value copies.
type simdLanes [32]uint32

func (*simdLanes) runtimeValuePayload() {}

func executeSIMD(locals map[mir.LocalID]runtimeValue, op mir.Operation) error {
	lane, n := hir.SIMDShape(op.OwnerType)
	var args [3]runtimeValue
	var vectors [3]*simdLanes
	var types [3]hir.Type
	for i, arg := range op.Operands {
		v, err := evaluate(locals, arg)
		if err != nil {
			return err
		}
		if v.kind == valueI32 && v.typ == (hir.Type{}) {
			v.typ = hir.TypeI32
		}
		args[i], types[i] = v, v.typ
		if hir.IsSIMD(v.typ) {
			vectors[i], _ = v.payload.(*simdLanes)
			if v.kind != valueSIMD || vectors[i] == nil {
				return capabilityError("invalid vector operand")
			}
		}
	}
	if !mir.ValidMemory(op, types[:len(op.Operands)]) {
		return capabilityError("invalid vector operation")
	}
	a, b, c := vectors[0], vectors[1], vectors[2]
	if op.Operator == "simd::extract" {
		var x uint32
		if j := args[1].u64(); j < uint64(n) {
			x = a[j]
		}
		v := unsignedRuntimeValue(lane, uint64(x))
		if lane == hir.TypeI32 {
			v = i32Value(int32(x))
		}
		locals[op.DestinationLocal] = v
		return nil
	}
	var result simdLanes
	mask := ^uint32(0)
	if lane == hir.TypeU8 {
		mask = 255
	}
	for i := 0; i < n; i++ {
		var x uint32
		switch op.Operator {
		case "simd::splat":
			x = uint32(args[0].scalar)
		case "simd::mul":
			x = a[i] * b[i]
		case "simd::add":
			x = a[i] + b[i]
		case "simd::sub":
			x = a[i] - b[i]
		case "simd::and":
			x = a[i] & b[i]
		case "simd::or":
			x = a[i] | b[i]
		case "simd::xor":
			x = a[i] ^ b[i]
		case "simd::equal":
			if a[i] == b[i] {
				x = mask
			}
		case "simd::greater":
			greater := a[i] > b[i]
			if lane == hir.TypeI32 {
				greater = int32(a[i]) > int32(b[i])
			}
			if greater {
				x = mask
			}
		case "simd::select":
			x = (a[i] & b[i]) | (^a[i] & c[i])
		case "simd::shuffle":
			if b[i] < uint32(n) {
				x = a[b[i]]
			}
		default:
			return capabilityError("unsupported SIMD operation")
		}
		result[i] = x & mask
	}
	locals[op.DestinationLocal] = runtimeValue{kind: valueSIMD, typ: op.OwnerType, payload: &result}
	return nil
}
