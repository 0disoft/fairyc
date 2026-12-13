package semantic_test

import "testing"

func TestRawAccessBoundaries(t *testing.T) {
	const addr = "let ptr mut i32 p=unsafe {ref mut x as ptr mut i32};"
	for _, tc := range []struct{ name, body, code string }{
		{"read outside", addr + "discard *p;", "E5101"},
		{"write outside", addr + "*p=1;", "E5101"},
		{"readonly", "unsafe {let ptr i32 p=ref x as ptr i32; *p=3;}", "E1008"},
		{"wrong type", addr + "unsafe {*p=true;}", "E1006"},
		{"active shared", addr + "let ref i32 r=ref x;unsafe {*p=1;}discard *r;", "E2101"},
		{"active mutable", addr + "let q=p;let ref mut i32 r=ref mut x;unsafe {discard *q;}discard *r;", "E2101"},
		{"after last use", addr + "let ref i32 r=ref x;discard *r;unsafe {*p=7;}", ""},
		{"shared read", addr + "let ref i32 r=ref x;unsafe {discard *p;}discard *r;", ""},
		{"null", "unsafe {let ptr i32 p=null;let q=p;discard *q;}", "unsupported"},
		{"mutable null", "unsafe {var ptr mut i32 p=null;*p=7;}", "unsupported"},
		{"assigned null", "unsafe {var ptr mut i32 p=ref mut x as ptr mut i32;p=null;discard *p;}", "unsupported"},
		{"assigned address", "unsafe {var ptr mut i32 p=null;p=ref mut x as ptr mut i32;*p=4;}", ""},
		{"reassigned shared conflict", "unsafe {var ptr mut i32 p=null;p=ref mut x as ptr mut i32;let r=ref x;*p=4;discard *r;}", "E2101"},
		{"block null", "unsafe {var ptr mut i32 p=ref mut x as ptr mut i32;let q={p=null;p};discard *q;}", "unsupported"},
		{"block shared conflict", "unsafe {var ptr mut i32 p=null;let q={p=ref mut x as ptr mut i32;(p)};let r=ref x;*q=4;discard *r;}", "E2101"},
		{"block address", "unsafe {var usize a=1;let b={a=0;a};let q=ptr_from_addr<i32>(b);discard *q;}", "unsupported"},
		{"block live", "unsafe {var ptr mut i32 p=null;let q={p=ref mut x as ptr mut i32;p};*q=4;}", ""},
		{"opaque", "unsafe {let ptr void p=ref x as ptr void;discard *p;}", "unsupported"},
		{"temporary", "unsafe {discard *(ref x as ptr i32);}", "unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := analyzeText(t, map[string]string{"main.fy": "module main; fn void f(){var i32 x=0;" + tc.body + "}"})
			switch tc.code {
			case "":
				assertCleanTypeResult(t, result)
			case "unsupported":
				if len(result.Unsupported) == 0 {
					t.Fatalf("expected unsupported access: %+v", result.Diagnostics)
				}
			default:
				if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != tc.code || len(result.Unsupported) != 0 {
					t.Fatalf("diagnostics=%+v unsupported=%+v", result.Diagnostics, result.Unsupported)
				}
			}
		})
	}
}
