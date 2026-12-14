package interpreter

import (
	"math"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// A vector payload is immutable after construction, including across value copies.
type simdLanes [32]uint64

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
	if op.Operator == "simd::extract" || op.Operator == "simd::reduce_add" {
		var x uint64
		if op.Operator == "simd::reduce_add" {
			x = a[0]
			for i := 1; i < n; i++ {
				if hir.IsFloatScalar(lane) {
					x = floatBits(lane, floatLane(lane, x)+floatLane(lane, a[i]))
				} else {
					x += a[i]
				}
			}
			if lane == hir.TypeU8 {
				x &= 255
			} else if lane != hir.TypeF64 {
				x &= math.MaxUint32
			}
		} else if j := args[1].u64(); j < uint64(n) {
			x = a[j]
		}
		v := unsignedRuntimeValue(lane, x)
		if hir.IsFloatScalar(lane) {
			v = runtimeValue{kind: valueStorageScalar, scalar: x, typ: lane}
		}
		if lane == hir.TypeI32 {
			v = i32Value(int32(x))
		}
		locals[op.DestinationLocal] = v
		return nil
	}
	var result simdLanes
	mask := uint64(math.MaxUint32)
	if lane == hir.TypeF64 {
		mask = math.MaxUint64
	}
	if lane == hir.TypeU8 {
		mask = 255
	}
	for i := 0; i < n; i++ {
		var x uint64
		if hir.IsFloatScalar(lane) && a != nil && b != nil {
			left, right := floatLane(lane, a[i]), floatLane(lane, b[i])
			switch op.Operator {
			case "simd::add":
				result[i] = floatBits(lane, left+right)
			case "simd::sub":
				result[i] = floatBits(lane, left-right)
			case "simd::mul":
				result[i] = floatBits(lane, left*right)
			case "simd::equal":
				if left == right {
					result[i] = mask
				}
			case "simd::greater":
				if left > right {
					result[i] = mask
				}
			case "simd::select":
				result[i] = a[i]&b[i] | ^a[i]&c[i]
			default:
				return capabilityError("unsupported float vector operation")
			}
			continue
		}
		switch op.Operator {
		case "simd::splat":
			x = uint64(args[0].scalar)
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
			if b[i] < uint64(n) {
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

func floatLane(t hir.Type, bits uint64) float64 {
	if t == hir.TypeF32 {
		return float64(math.Float32frombits(uint32(bits)))
	}
	return math.Float64frombits(bits)
}
func floatBits(t hir.Type, x float64) uint64 {
	if t == hir.TypeF32 {
		return uint64(math.Float32bits(float32(x)))
	}
	return math.Float64bits(x)
}
