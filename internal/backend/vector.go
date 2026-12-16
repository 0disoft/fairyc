package backend

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
)

// VectorPlan describes the lowering path, never a promise of emitted instructions.
type VectorPlan struct {
	Path        string `json:"path"`
	Requirement string `json:"requirement,omitempty"`
	Safe        bool   `json:"safe"`
}

func VectorPolicy(k Kind, id target.ID, name string, v hir.Type) VectorPlan {
	if _, ok := hir.VectorOperation(name); !ok || !hir.IsSIMD(v) {
		return VectorPlan{Path: "unsupported", Requirement: "fixed vector operation"}
	}
	params, _, safe := hir.TypedMemorySignature(name, v)
	plan := VectorPlan{Path: "unsupported", Safe: safe}
	switch {
	case params == nil:
		plan.Requirement = "shape"
	case !Supports(k, id):
		plan.Requirement = "backend-target"
	case name == "simd::fma":
		plan.Path = "guarded-only"
		plan.Requirement = "x86_64-linux-gnu @cpu(fma)"
		if id == target.X8664LinuxGNU && k != Interpreter {
			plan.Path = "intrinsic"
		}
	case k == Interpreter && !safe:
		plan.Requirement = "native memory"
	case k == Interpreter:
		plan.Path = "scalar"
	case k == Native:
		plan.Path = "vector-ir"
		plan.Requirement = "LLVM target legalization"
	default:
		plan.Path = "portable"
		plan.Requirement = "C compiler and target feature flags"
	}
	return plan
}
