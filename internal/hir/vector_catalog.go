package hir

import "strings"

// Source forms share their canonical opcode with MIR. Type and safety
// constraints are computed by simdSignature, including rejected shapes.
type VectorOp struct {
	Name                       string
	Legacy, Inferred, Suffixed bool
}

var vectorOps = func() map[string]VectorOp {
	m := map[string]VectorOp{}
	add := func(names string, legacy, inferred, suffixed bool) {
		for _, n := range strings.Fields(names) {
			name := "simd::" + n
			m[name] = VectorOp{name, legacy, inferred, suffixed}
		}
	}
	add("add sub and or xor equal greater select shuffle extract", true, true, false)
	add("splat", true, true, true)
	add("read write", false, false, true)
	add("load load_unaligned store store_unaligned", true, false, true)
	add("dot_u8 mask_select compress expand min max mask_bits add_sat sub_sat fma mul reduce_add", false, true, false)
	add("masked_load masked_store tail_mask gather", false, false, true)
	return m
}()

func VectorOperation(name string) (VectorOp, bool) { v, ok := vectorOps[name]; return v, ok }
func EachVectorOperation(visit func(VectorOp)) {
	for _, op := range vectorOps {
		visit(op)
	}
}
