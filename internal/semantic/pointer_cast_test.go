package semantic_test

import "testing"

func TestPointerCastBoundaries(t *testing.T) {
	const pointer = "let p=unsafe{ref mut x as ptr mut i32};"
	for _, tc := range []struct{ name, body, code string }{
		{"unsafe required", "discard ptr_cast<u8>(p);", "E5101"},
		{"arity", "unsafe{discard ptr_cast<i32>(p,p);}", "E1010"},
		{"missing type", "unsafe{discard ptr_cast(p);}", "reject"},
		{"reference", "unsafe{discard ptr_cast<u8>(ref x);}", "reject"},
		{"integer", "unsafe{discard ptr_cast<u8>(x);}", "reject"},
		{"invalid target", "unsafe{discard ptr_cast<bool>(p);}", "reject"},
		{"readonly", "unsafe{let r=ref x as ptr i32;let q=ptr_cast<u8>(r);*q=1;}", "E1008"},
		{"weaken", "unsafe{let ptr u8 q=ptr_cast(p);*q=1;}", "E1008"},
		{"upgrade via void", "unsafe{let r=ref x as ptr i32;let v=ptr_cast<void>(r);let ptr mut i32 q=ptr_cast<i32>(v);}", "reject"},
		{"loan", "unsafe{let q=ptr_cast<u8>(p);let s=ref x;*q=1;discard *s;}", "E2101"},
		{"null", "unsafe{let ptr void n=null;let q=ptr_cast<i32>(n);discard *q;}", "reject"},
		{"unaligned", "unsafe{discard ptr_cast<i32>(ptr_byte_offset(p,1));}", "reject"},
		{"short read", "unsafe{let q=ptr_cast<i64>(p);discard *q;}", "reject"},
		{"short store", "unsafe{let q=ptr_cast<i64>(p);q[0]=1;}", "reject"},
		{"past end", "unsafe{let q=ptr_cast<u8>(ptr_offset(p,1));discard *q;}", "reject"},
		{"last byte", "unsafe{let q=ptr_cast<u8>(p);q[3]=1;}", ""},
		{"opaque round trip", "unsafe{let v=ptr_cast<void>(p);let ptr mut i32 q=ptr_cast(v);*q=1;}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := analyzeText(t, map[string]string{"main.fy": "module main;fn void f(){var i32 x=1;" + pointer + tc.body + "}"})
			switch tc.code {
			case "":
				assertCleanTypeResult(t, r)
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

func TestPointerCastUserFunctionWins(t *testing.T) {
	r := analyzeText(t, map[string]string{"main.fy": "module main;fn i32 ptr_cast(i32 n){return n;}fn i32 main(){return ptr_cast(0);}"})
	assertCleanTypeResult(t, r)
}
