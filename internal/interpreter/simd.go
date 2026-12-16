package interpreter

import (
	"math"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// A vector payload is immutable after construction, including across value copies.
type simdLanes []uint64

func (*simdLanes) runtimeValuePayload() {}

func (r *executionState) executeSIMD(locals map[mir.LocalID]runtimeValue, op mir.Operation) error {
	lane, n := hir.SIMDShape(op.OwnerType)
	var args [3]runtimeValue
	var vectors [3]simdLanes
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
			lanes, _ := v.payload.(*simdLanes)
			if lanes != nil {
				vectors[i] = *lanes
			}
			if v.kind != valueSIMD || len(vectors[i]) != n {
				return capabilityError("invalid vector operand")
			}
		}
	}
	if !mir.ValidMemory(op, types[:len(op.Operands)]) {
		return capabilityError("invalid vector operation")
	}
	if op.Operator == "simd::read" || op.Operator == "simd::write" {
		v, start := args[0], args[1].u64()
		lanes := make(simdLanes, n)
		for i := 0; i < n && start < v.view().length && uint64(i) < v.view().length-start; i++ {
			j := start + uint64(i)
			if op.Operator == "simd::write" {
				value := unsignedRuntimeValue(lane, vectors[2][i])
				if hir.IsFloatScalar(lane) {
					value = runtimeValue{kind: valueStorageScalar, typ: lane, scalar: vectors[2][i]}
				}
				if lane == hir.TypeI32 {
					value = i32Value(int32(vectors[2][i]))
				}
				if err := r.storeIndexed(v, j, value); err != nil {
					return err
				}
			} else {
				val, err := r.indexedAt(v, j)
				if err != nil {
					return err
				}
				lanes[i] = val.scalar
			}
		}
		if op.Operator == "simd::read" {
			locals[op.DestinationLocal] = runtimeValue{kind: valueSIMD, typ: op.OwnerType, payload: &lanes}
		}
		return nil
	}
	a, b, c := vectors[0], vectors[1], vectors[2]
	if op.Operator == "simd::dot_u8" {
		var total uint64
		for i, x := range a {
			total += x * b[i]
		}
		locals[op.DestinationLocal] = unsignedRuntimeValue(hir.TypeU32, total)
		return nil
	}
	if op.Operator == "simd::tail_mask" {
		count := min(args[0].u64(), uint64(n))
		locals[op.DestinationLocal] = unsignedRuntimeValue(hir.TypeUSize, (uint64(1)<<count)-1)
		return nil
	}
	if op.Operator == "simd::mask_bits" {
		var bits uint64
		for i, x := range a {
			bits |= (x >> (hir.SIMDMaskBits(op.OwnerType) - 1) & 1) << i
		}
		locals[op.DestinationLocal] = unsignedRuntimeValue(hir.TypeUSize, bits)
		return nil
	}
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
	result := make(simdLanes, n)
	packed := 0
	mask := ^uint64(0) >> (64 - hir.SIMDMaskBits(op.OwnerType))
	for i := 0; i < n; i++ {
		var x uint64
		if op.Operator == "simd::mask_select" {
			result[i] = b[i]
			if args[2].u64()>>i&1 != 0 {
				result[i] = a[i]
			}
			continue
		}
		if op.Operator == "simd::compress" || op.Operator == "simd::expand" {
			if args[1].u64()>>i&1 != 0 {
				if op.Operator == "simd::compress" {
					result[packed] = a[i]
				} else {
					result[i] = a[packed]
				}
				packed++
			}
			continue
		}
		if op.Operator == "simd::shuffle" {
			if b[i] < uint64(n) {
				result[i] = a[b[i]]
			}
			continue
		}
		if hir.IsFloatScalar(lane) && a != nil && b != nil {
			left, right := floatLane(lane, a[i]), floatLane(lane, b[i])
			switch op.Operator {
			case "simd::min", "simd::max":
				result[i] = b[i]
				if op.Operator == "simd::min" && left < right || op.Operator == "simd::max" && left > right {
					result[i] = a[i]
				}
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
		case "simd::min", "simd::max":
			less := a[i] < b[i]
			if lane == hir.TypeI32 {
				less = int32(a[i]) < int32(b[i])
			}
			x = b[i]
			if less == (op.Operator == "simd::min") {
				x = a[i]
			}
		case "simd::add_sat", "simd::sub_sat":
			left, right := int64(a[i]), int64(b[i])
			lo, hi := int64(0), int64(mask)
			if lane == hir.TypeI32 {
				left, right = int64(int32(a[i])), int64(int32(b[i]))
				lo, hi = math.MinInt32, math.MaxInt32
			}
			if op.Operator == "simd::sub_sat" {
				right = -right
			}
			x = uint64(max(lo, min(hi, left+right)))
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
