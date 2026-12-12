package semantic_test

import "testing"

func TestPointerArithmeticBoundaries(t *testing.T) {
	const pointer = "let p=unsafe{ref mut x as ptr mut i32};"
	for _, tc := range []struct{ name, body, code string }{
		{"offset outside", "discard ptr_offset(p,1);", "E5101"},
		{"byte outside", "discard ptr_byte_offset(p,0);", "E5101"},
		{"distance outside", "discard ptr_distance(p,p);", "E5101"},
		{"index outside", "discard p[0];", "E5101"},
		{"store outside", "p[0]=1;", "E5101"},
		{"readonly", "unsafe{let q=ref x as ptr i32;q[0]=1;}", "E1008"},
		{"byte readonly", "unsafe{let q=ref x as ptr i32;let b=ptr_byte_offset(q,0);b[0]+=1;}", "E1008"},
		{"width", "unsafe{let i32 i=0;discard p[i];}", "E1006"},
		{"type", "unsafe{discard ptr_offset(p,true);}", "E1006"},
		{"arity", "unsafe{discard ptr_offset(p);}", "E1010"},
		{"different pointers", "unsafe{let q=ref x as ptr i32;discard ptr_distance(q,p);}", "E1006"},
		{"distinct literals", `unsafe{let a=b"abc" as ptr u8;let b=b"xyz" as ptr u8;discard ptr_distance(a,b);}`, "reject"},
		{"literal and local", `unsafe{let a=b"abc" as ptr u8;let b=ref x as ptr i32;let c=ptr_byte_offset(b,0);discard ptr_distance(a,c);}`, "reject"},
		{"unrelated", "unsafe{var i32 y=0;let q=ref mut y as ptr mut i32;discard ptr_distance(p,q);}", "reject"},
		{"null", "unsafe{let ptr mut i32 q=null;discard ptr_offset(q,0);}", "reject"},
		{"null index", "unsafe{let ptr i32 q=null;discard q[0];}", "reject"},
		{"void", "unsafe{let q=ref x as ptr void;discard ptr_byte_offset(q,0);}", "reject"},
		{"negative", "unsafe{discard ptr_offset(p,-1);}", "reject"},
		{"one past", "unsafe{let end=ptr_offset(p,1);discard *end;}", "reject"},
		{"past index", "unsafe{discard p[1];}", "reject"},
		{"past byte", "unsafe{let b=ptr_byte_offset(p,3);discard b[1];}", "reject"},
		{"past literal", `unsafe{let b=b"abc" as ptr u8;let q=ptr_offset(b,2);discard q[1];}`, "reject"},
		{"derived store", "unsafe{let q=ptr_offset(p,0);let s=ref x;q[0]=5;discard *s;}", "E2101"},
		{"derived read", "unsafe{let q=ptr_byte_offset(p,1);let s=ref mut x;discard q[0];discard *s;}", "E2101"},
		{"back from end", "unsafe{let end=ptr_offset(p,1);let q=ptr_offset(end,-1);q[0]=2;}", ""},
		{"ordinary array", "var i32[2] a=[1,2];a[0]+=1;discard a[1];", ""},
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

func TestPointerArithmeticUserFunctionWins(t *testing.T) {
	r := analyzeText(t, map[string]string{"main.fy": "module main;fn i32 ptr_offset(i32 n){return n;}fn i32 main(){return ptr_offset(0);}"})
	assertCleanTypeResult(t, r)
}
