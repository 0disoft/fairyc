package semantic_test

import "testing"

func TestMemoryIntrinsicBoundaries(t *testing.T) {
	const pointer = "let p=unsafe{ref mut x as ptr mut i32};"
	for _, tc := range []struct{ name, body, code string }{
		{"unsafe required", "mem_zero(p,1);", "E5101"},
		{"arity", "unsafe{mem_move(p,p);}", "E1010"},
		{"width", "unsafe{let i32 n=1;mem_zero(p,n);}", "E1006"},
		{"readonly", "unsafe{let r=ref x as ptr i32;mem_set(r,0,1);}", "reject"},
		{"reference", "unsafe{mem_zero(ref mut x,1);}", "reject"},
		{"opaque", "unsafe{let r=ref mut x as ptr mut void;mem_zero(r,1);}", "reject"},
		{"loan", "unsafe{let s=ref x;mem_zero(ptr_byte_offset(p,1),2);discard *s;}", "E2101"},
		{"read loan", "unsafe{let s=ref mut x;discard mem_compare(p,p,1);discard *s;}", "both"},
		{"null", "unsafe{let ptr mut u8 n=null;mem_zero(n,1);}", "reject"},
		{"empty", "unsafe{let ptr mut u8 n=null;mem_copy(n,n,0);}", ""},
		{"short destination", "unsafe{mem_zero(ptr_byte_offset(p,1),4);}", "reject"},
		{"short source", `unsafe{let s=b"ab" as ptr u8;mem_copy(p,s,3);}`, "reject"},
		{"overlap", "unsafe{mem_copy(ptr_byte_offset(p,1),p,2);}", "reject"},
		{"touching", "unsafe{mem_copy(ptr_byte_offset(p,2),p,2);}", ""},
		{"move", "unsafe{mem_move(ptr_byte_offset(p,1),p,3);}", ""},
		{"slice alias", "var u8[2] a=[1,2];let ref mut u8[] d=ref mut a;discard mem::copy(d,d);", "E2101"},
		{"slice loan", "var u8[2] a=[1,2];let ref mut u8[] d=ref mut a;let s=ref d[0];mem::fill(d,0);discard *s;", "E2101"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := analyzeText(t, map[string]string{"main.fy": "module main;fn void f(){var i32 x=1;" + pointer + tc.body + "}"})
			switch tc.code {
			case "":
				assertCleanTypeResult(t, r)
			case "both":
				if len(r.Unsupported) != 0 || len(r.Diagnostics) != 2 || r.Diagnostics[0].Code != "E2101" || r.Diagnostics[1].Code != "E2101" || r.Diagnostics[0].Primary.StartByte == r.Diagnostics[1].Primary.StartByte {
					t.Fatalf("expected two distinct conflicts: %+v", r.Diagnostics)
				}
			case "reject":
				if len(r.Unsupported) == 0 {
					t.Fatalf("expected unsupported: %+v", r.Diagnostics)
				}
			default:
				if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != tc.code || len(r.Unsupported) != 0 {
					t.Fatalf("diagnostics=%+v unsupported=%+v", r.Diagnostics, r.Unsupported)
				}
			}
		})
	}
}

func TestMemoryIntrinsicUserFunctionWins(t *testing.T) {
	r := analyzeText(t, map[string]string{"main.fy": "module main;fn i32 mem_zero(i32 n){return n;}fn i32 main(){return mem_zero(0);}"})
	assertCleanTypeResult(t, r)
}
