package layout

import "fmt"

// WGSLField describes a 32-bit scalar/vector or a fixed array of them.
// Count zero means a single value. Uniform arrays use the portable subset.
type WGSLField struct {
	Lanes, Count uint32
}
type WGSLMember struct{ Offset, Size, Alignment, Stride uint32 }

func WGSL(space string, fields []WGSLField) ([]WGSLMember, uint32, error) {
	if (space != "uniform" && space != "storage") || len(fields) == 0 {
		return nil, 0, fmt.Errorf("invalid WGSL block")
	}
	round := func(n, a uint32) uint32 { return (n + a - 1) & ^(a - 1) }
	var offset, align uint32
	var members []WGSLMember
	for _, f := range fields {
		if f.Lanes < 1 || f.Lanes > 4 || f.Count > 65536 {
			return nil, 0, fmt.Errorf("unsupported WGSL field")
		}
		size := 4 * f.Lanes
		a := size
		if a == 12 {
			a = 16
		}
		stride := round(size, a)
		if f.Count != 0 {
			if space == "uniform" {
				a = 16
				stride = 16
			}
			size = stride * f.Count
		}
		offset = round(offset, a)
		if size > (1<<24)-offset {
			return nil, 0, fmt.Errorf("WGSL block exceeds 16 MiB")
		}
		members = append(members, WGSLMember{offset, size, a, stride})
		offset += size
		align = max(align, a)
	}
	return members, round(offset, align), nil
}
