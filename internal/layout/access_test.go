package layout

import "testing"

func TestAnalyzeStride(t *testing.T) {
	r := Result{SizeBytes: 24, AlignmentBytes: 8, Fields: []FieldResult{{"a", 0, 1, 1}, {"b", 8, 8, 8}, {"c", 16, 1, 1}}, Padding: []Padding{{1, 7}, {17, 7}}}
	p := Analyze(r)
	if p.Padding != 14 || p.Saved != 8 || p.Candidate[0] != "b" || r.Fields[0].Name != "a" || p.Columns[2].ColumnStride != 1 || p.Isolated {
		t.Fatal(p)
	}
	r.AlignmentBytes = 64
	r.SizeBytes = 64
	if p = Analyze(r); !p.Isolated || p.Saved != 0 {
		t.Fatal(p)
	}
}
