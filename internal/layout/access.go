package layout

import "slices"

// AccessPlan models a contiguous array. It never mutates record order.
type AccessPlan struct {
	Padding   uint64   `json:"paddingBytes"`
	Line      uint64   `json:"assumedLineBytes"`
	Isolated  bool     `json:"lineIsolated"`
	Columns   []Column `json:"columns"`
	Candidate []string `json:"candidateOrder,omitempty"`
	Saved     uint64   `json:"candidateSavingsBytes,omitempty"`
}

type Column struct {
	Name         string `json:"field"`
	RecordStride uint64 `json:"recordStride"`
	ColumnStride uint64 `json:"columnStride"`
}

func Analyze(r Result) AccessPlan {
	const line = 64
	plan := AccessPlan{Line: line, Isolated: r.AlignmentBytes >= line && r.SizeBytes%line == 0}
	for _, p := range r.Padding {
		plan.Padding += p.SizeBytes
	}
	for _, f := range r.Fields {
		plan.Columns = append(plan.Columns, Column{f.Name, r.SizeBytes, f.SizeBytes})
	}
	if plan.Padding == 0 {
		return plan
	}
	fields := slices.Clone(r.Fields)
	slices.SortStableFunc(fields, func(a, b FieldResult) int {
		if a.AlignmentBytes > b.AlignmentBytes {
			return -1
		}
		if a.AlignmentBytes < b.AlignmentBytes {
			return 1
		}
		return 0
	})
	// Stop if rounding or adding a field would exceed the original record.
	var size uint64
	advance := func(a, n uint64) bool {
		if a == 0 {
			return false
		}
		gap := (-size) & (a - 1)
		if gap > r.SizeBytes-size || n > r.SizeBytes-size-gap {
			return false
		}
		size += gap + n
		return true
	}
	for _, f := range fields {
		if !advance(f.AlignmentBytes, f.SizeBytes) {
			return plan
		}
	}
	if advance(r.AlignmentBytes, 0) && size < r.SizeBytes {
		plan.Saved = r.SizeBytes - size
		for _, f := range fields {
			plan.Candidate = append(plan.Candidate, f.Name)
		}
	}
	return plan
}
