package semantic

import (
	"github.com/0disoft/fairyc/internal/hir"
	"testing"
)

func TestBranchOwnerGraph(t *testing.T) {
	var uses []OwnershipUse
	for i, b := range []string{"", "/then@1", "/else@1", "/then@10"} {
		uses = append(uses, OwnershipUse{Name: "item", Branch: b, Owners: &[]OwnerEdge{{Name: b, Declaration: hir.Span{StartByte: i + 1}}}})
	}
	roots := []*OwnershipUse{&uses[0]}
	if edges := BranchOwnerGraph(uses, roots, "/then@1/else@3"); len(edges) != 2 || edges[1].Owner != "/then@1" {
		t.Fatal(edges)
	}
	if len(BranchOwnerGraph(uses, roots, "")) != 4 {
		t.Fatal("lost union")
	}
}
