package semantic

import (
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
)

func TestClosureBearingCyclicFields(t *testing.T) {
	left, right := hir.ParseType("main::Left"), hir.ParseType("main::Right")
	for _, leaf := range []hir.Type{hir.TypeClosureI32, hir.TypeI32} {
		a := analyzer{
			structTypes: map[hir.Type]*structInfo{
				left:  {orderedFields: []resourceField{{typ: right}, {typ: leaf}}},
				right: {orderedFields: []resourceField{{typ: left}}},
			},
			closureResults: make(map[hir.Type]bool),
		}
		// The first traversal reaches the back edge before it sees the leaf.
		// Its partial answer for right must not be reused as a completed result.
		for _, root := range []hir.Type{left, right, left, right} {
			if got := a.closureBearing(root); got != (leaf == hir.TypeClosureI32) {
				t.Fatalf("root %s, leaf %s: closureBearing = %v", root, leaf, got)
			}
		}
	}
}
