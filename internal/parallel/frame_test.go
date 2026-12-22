package parallel

import "testing"

func TestFrameCuts(t *testing.T) {
	for _, w := range []int{1, 2, 4, 8} {
		cuts, err := FrameCuts(w)
		if err != nil || len(cuts) != w+1 {
			t.Fatal(w, cuts, err)
		}
		for n := 0; n <= 65536; n++ {
			end := 0
			for i := 0; i < w; i++ {
				start := n * cuts[i] / 8
				if start != end {
					t.Fatal(w, n, start, end)
				}
				end = n * cuts[i+1] / 8
				if end-start < n/w || end-start > (n+w-1)/w {
					t.Fatal(w, n, start, end)
				}
			}
			if end != n {
				t.Fatal(w, n, end)
			}
		}
	}
	for _, w := range []int{-1, 0, 3, 9} {
		if _, err := FrameCuts(w); err == nil {
			t.Fatal(w)
		}
	}
	job := func(lo, hi uint64) Job {
		return Job{Args: []Argument{{Mode: View, Range: true, Start: lo, End: hi}, {Mode: Edit, Range: true, Start: lo, End: hi}, {Mode: Atomic}}}
	}
	for _, jobs := range [][]Job{{job(0, 5), job(4, 8)}, {job(0, 3), job(4, 8)}, {job(0, 7)}} {
		if _, err := frameEndpoints(jobs); err == nil {
			t.Fatal(jobs)
		}
	}
}
