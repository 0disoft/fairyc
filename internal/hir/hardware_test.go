package hir

import "testing"

func TestAtomicOrderMatrix(t *testing.T) {
	orders := []string{"relaxed", "acquire", "release", "acq_rel", "seq_cst", "unknown"}
	for i, order := range orders {
		for op, want := range map[string]bool{"load": i == 0 || i == 1 || i == 4, "store": i == 0 || i == 2 || i == 4, "exchange": i < 5, "fence": i > 0 && i < 5, "fetch_add": i < 5} {
			name := "atomic::" + op + "." + order
			args, _, safe := MemorySignature(name)
			if (args != nil) != want || safe {
				t.Errorf("bad admission for %s", name)
			}
		}
		for j, failure := range orders {
			name := "atomic::compare_exchange." + order + "." + failure
			args, result, safe := MemorySignature(name)
			want := i < 5 && (j == 0 || j == 1 && (i == 1 || i == 3 || i == 4) || j == 4 && i == 4)
			if (args != nil) != want || safe || want && (len(args) != 3 || result != TypeBool) {
				t.Errorf("bad admission for %s", name)
			}
		}
	}
}
