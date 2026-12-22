package backend

import "github.com/0disoft/fairyc/internal/target"

type Feature string

const (
	Resources Feature = "resources"
	Enums     Feature = "enums"
	Foreign   Feature = "externC"
	Atomic    Feature = "atomic"
	Parallel  Feature = "parallel"
	SIMD      Feature = "simd"
)

type Support struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func (s Support) Available() bool { return s.Status == "supported" || s.Status == "partial" }

// Policy is the feature-family gate. Operand, ABI and effect checks still
// belong to the individual emitters.
func Policy(k Kind, id target.ID, feature Feature) Support {
	if !Supports(k, id) {
		return Support{"unsupported", "backend-unavailable"}
	}
	spec, _ := target.Lookup(id)
	switch feature {
	case Resources, Enums:
		if k == Native && id == target.RISCV64NoneELF && feature == Resources {
			return Support{"partial", "single-usize-board-handle"}
		}
		if k == Native {
			if target.Freestanding(id) {
				return Support{"unsupported", "requires-hosted-codegen"}
			}
			return Support{"partial", "private-scalar-layouts"}
		}
		return Support{"supported", "verified-mir"}
	case Foreign:
		if target.Freestanding(id) {
			return Support{"partial", "freestanding-board-c-abi"}
		}
		if k == Interpreter {
			return Support{"unsupported", "requires-hosted-codegen"}
		}
		return Support{"partial", "requires-compatible-c-abi"}
	case Parallel:
		if k != C || spec.OperatingSystem != "linux" {
			return Support{"unsupported", "requires-linux-c11"}
		}
		return Support{"partial", "scoped-captures-only"}
	case Atomic:
		if k == Interpreter || k == C && spec.OperatingSystem != "linux" {
			return Support{"unsupported", "requires-linux-c11-or-native"}
		}
		return Support{"partial", "typed-operations-only"}
	case SIMD:
		return Support{"partial", "operation-and-target-dependent"}
	}
	return Support{"unsupported", "unknown-feature"}
}

func Features(k Kind, id target.ID) map[Feature]Support {
	result := map[Feature]Support{}
	for _, f := range []Feature{Resources, Enums, Foreign, Parallel, Atomic, SIMD} {
		result[f] = Policy(k, id, f)
	}
	return result
}

func Targets() []target.ID {
	var ids []target.ID
	for _, s := range target.AllNativeSupport() {
		ids = append(ids, s.ID)
	}
	ids = append(ids, target.RISCV64LinuxGNU, target.RISCV64NoneELF, target.X8664NoneELF)
	return ids
}
