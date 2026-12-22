package parallel

import "fmt"

// FrameCuts lowers the same capture plan for both hosts. Scaling every
// endpoint by floor(count * cut / 8) preserves adjacency even for tiny frames.
func FrameCuts(width int) ([]int, error) {
	if width < 1 || width > 8 || 8%width != 0 {
		return nil, fmt.Errorf("invalid frame width")
	}
	jobs := make([]Job, width)
	for i := range jobs {
		span := Argument{Mode: View, Range: true, Start: uint64(i * 8 / width), End: uint64((i + 1) * 8 / width)}
		dst := span
		dst.Mode = Edit
		jobs[i] = Job{Position: Position{Scope: 1, Begin: i == 0, Join: i == width-1}, Kind: Call, Args: []Argument{span, dst, {Mode: Atomic}}}
	}
	return frameEndpoints(jobs)
}

// Argument positions identify distinct owners: snapshot, back buffer and
// cancellation flag. The host moves each completed slot to the join once.
func frameEndpoints(jobs []Job) ([]int, error) {
	cuts := []int{0}
	for i, job := range jobs {
		for _, prev := range jobs[:i] {
			for k, arg := range job.Args {
				if arg.Conflicts(prev.Args[k]) {
					return nil, fmt.Errorf("overlapping frame captures")
				}
			}
		}
		src, dst := job.Args[0], job.Args[1]
		if src.Start != dst.Start || src.End != dst.End || dst.Start != uint64(cuts[i]) || dst.End <= dst.Start || dst.End > 8 {
			return nil, fmt.Errorf("invalid frame interval")
		}
		cuts = append(cuts, int(dst.End))
	}
	if cuts[len(cuts)-1] != 8 {
		return nil, fmt.Errorf("incomplete frame")
	}
	return cuts, nil
}
