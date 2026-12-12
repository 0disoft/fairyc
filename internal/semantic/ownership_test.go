package semantic_test

import (
	"strings"
	"testing"
)

func TestMajorBorrowContract(t *testing.T) {
	const body = "pub fn ref i32 pick(ref i32 a,ref i32 b){return a;}"
	for _, attr := range []string{"", "@returns_borrow(b)", "@returns_borrow(a)"} {
		r := analyzeText(t, map[string]string{"main.fy": "module main;" + attr + body})
		if attr == "@returns_borrow(a)" {
			assertCleanTypeResult(t, r)
			if !strings.HasPrefix(r.HIR.Modules[0].Functions[0].BorrowOrigin, "Param(0)/") {
				t.Fatal("missing ordinal")
			}
		} else if len(r.Unsupported) == 0 {
			t.Fatal("admitted", attr)
		}
	}
}

func TestMajorForeignContract(t *testing.T) {
	const decl = "unsafe extern C fn void release(ptr mut void handle);"
	for _, attr := range []string{"", "@ffi_unchecked(handle)", "@ffi_borrow(missing)", "@ffi_unchecked @ffi_consume(handle)", "@ffi_out_owned(handle)", "@ffi_borrow(handle) @ffi_consume(handle)", "@ffi_unchecked", "@ffi_consume(handle)"} {
		r := analyzeText(t, map[string]string{"main.fy": "module main;" + attr + " " + decl})
		if attr == "@ffi_unchecked" || attr == "@ffi_consume(handle)" {
			assertCleanTypeResult(t, r)
		} else if len(r.Unsupported) == 0 {
			t.Fatal("admitted", attr)
		}
	}
	r := analyzeText(t, map[string]string{"main.fy": "module main; @ffi_consume(handle) " + decl + "fn void twice(ptr mut void h){unsafe{release(h);release(h);};}"})
	if !hasDiagnosticCode(r, "E1101") {
		t.Fatalf("missing move: %+v %+v", r.Diagnostics, r.Unsupported)
	}
}

func TestMajorDistinctReturnSites(t *testing.T) {
	const body = "pub fn ref i32 pick(ref i32 a,ref i32 b,bool choice){if(choice){return a;}return b;}"
	r := analyzeText(t, map[string]string{"main.fy": "module main;@returns_borrow(a,b) " + body})
	assertCleanTypeResult(t, r)
	if !strings.HasPrefix(r.HIR.Modules[0].Functions[0].BorrowOrigin, "Param(0)|Param(1)/") {
		t.Fatal("incomplete set")
	}
	r = analyzeText(t, map[string]string{"main.fy": "module main;@returns_borrow(a) " + body})
	if len(r.Unsupported) == 0 {
		t.Fatal("missing second source accepted")
	}
}
