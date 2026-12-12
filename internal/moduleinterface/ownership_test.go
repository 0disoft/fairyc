package moduleinterface

import (
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/packagegraph"
)

func TestOwnershipChangesPublicHash(t *testing.T) {
	coords := map[hir.PackageID]packagegraph.CoordinateID{hir.DefaultPackage: testCoordinateID(t, "ownership")}
	hash := func(source string) Hash {
		pkg := analyzeSource(t, "module api;"+source)
		desc, err := Extract(pkg, hir.DefaultPackage, coords)
		if err != nil {
			t.Fatal(err)
		}
		h, err := Compute(desc)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	first := hash("@returns_borrow(a) pub fn ref i32 pick(ref i32 a,ref i32 b){return a;}")
	if first != hash("@returns_borrow(x) pub fn ref i32 pick(ref i32 x,ref i32 y){return x;}") {
		t.Fatal("spelling entered hash")
	}
	if first == hash("@returns_borrow(b) pub fn ref i32 pick(ref i32 a,ref i32 b){return b;}") {
		t.Fatal("origin omitted")
	}
	const foreign = " pub unsafe extern C fn void use_handle(ptr mut void h);"
	if hash("@ffi_consume(h)"+foreign) == hash("@ffi_borrow(h)"+foreign) {
		t.Fatal("ownership omitted")
	}
}
