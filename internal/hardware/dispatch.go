package hardware

import "github.com/0disoft/fairyc/internal/target"

// DispatchVariant describes an automatic clone, independent of whether
// the feature can be requested explicitly in source.
type DispatchVariant struct {
	Feature      string
	MinimumBytes int
}

// DispatchVariants returns a fresh list in runtime probe order.
func DispatchVariants(id target.ID) []DispatchVariant {
	switch id {
	case target.X8664LinuxGNU:
		return []DispatchVariant{{"avx512f", 1024}, {"avx2", 32}}
	case target.AArch64LinuxGNU:
		return []DispatchVariant{{"sve2", 128}, {"sve", 64}}
	case target.RISCV64LinuxGNU:
		return []DispatchVariant{{"rvv", 64}}
	}
	return nil
}

func X86Variants() []string {
	var names []string
	for _, v := range DispatchVariants(target.X8664LinuxGNU) {
		names = append(names, v.Feature)
	}
	return names
}
