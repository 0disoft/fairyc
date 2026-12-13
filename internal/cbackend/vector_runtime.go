package cbackend

import (
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

// This is a closed private FFI contract, not permission for the fy_private_
// namespace or stable SDK linkage. Descriptor validity remains the unsafe
// caller's responsibility; the SDK candidate owns that caller.
func validVectorRuntimeFunction(function mir.ForeignFunction, targetID target.ID) bool {
	result, parameters, ok := vectorRuntimeSignature(function.LinkName, targetID)
	return ok && function.ResultType == result && slices.Equal(function.ParameterTypes, parameters)
}

// AdmitsSDKVectorRuntimeSymbol reports whether the private vector contract
// contains the name on this target. Emission also verifies the exact signature.
func AdmitsSDKVectorRuntimeSymbol(symbol string, targetID target.ID) bool {
	_, _, ok := vectorRuntimeSignature(symbol, targetID)
	return ok
}

func vectorRuntimeSignature(symbol string, targetID target.ID) (hir.Type, []hir.Type, bool) {
	if targetID != target.X8664WindowsMSVC && targetID != target.X8664LinuxGNU && targetID != target.RISCV64LinuxGNU {
		return hir.TypeInvalid, nil, false
	}
	pointer := hir.RawPointer(hir.TypeVoid, true)
	result := hir.TypeU32
	var parameters []hir.Type
	switch symbol {
	case "fy_private_vector_allocator_new_v1":
		result, parameters = pointer, []hir.Type{hir.TypeU32, hir.TypeUSize, hir.TypeUSize, pointer}
	case "fy_private_vector_allocator_drop_v1", "fy_private_vector_allocator_reset_v1":
		parameters = []hir.Type{pointer}
	case "fy_private_vector_allocator_resize_v1":
		parameters = []hir.Type{pointer, hir.TypeUSize, hir.TypeU32}
	case "fy_private_vector_allocator_length_v1":
		parameters = []hir.Type{pointer, hir.TypeUSize}
	case "fy_private_vector_initialize_v0":
		parameters = []hir.Type{pointer, hir.TypeUSize, hir.TypeUSize}
	case "fy_private_vector_release_empty_v0":
		parameters = []hir.Type{pointer}
	case "fy_private_vector_reserve_v0":
		parameters = []hir.Type{pointer, hir.TypeUSize}
	case "fy_private_vector_prepare_push_v0":
		parameters = []hir.Type{pointer, hir.TypeUSize, pointer}
	case "fy_private_vector_commit_push_v0":
		parameters = []hir.Type{pointer, pointer, hir.TypeUSize}
	case "fy_private_vector_pop_slot_v0":
		result, parameters = pointer, []hir.Type{pointer, hir.TypeUSize}
	case "fy_private_vector_element_slot_v0":
		shared := hir.RawPointer(hir.TypeVoid, false)
		result, parameters = shared, []hir.Type{shared, hir.TypeUSize, hir.TypeUSize}
	case "fy_private_vector_element_slot_mut_v0":
		result, parameters = pointer, []hir.Type{pointer, hir.TypeUSize, hir.TypeUSize}
	default:
		return hir.TypeInvalid, nil, false
	}
	return result, parameters, true
}
