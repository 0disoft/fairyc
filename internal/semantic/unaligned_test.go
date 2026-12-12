package semantic_test

import "testing"

func TestUnalignedBoundaries(t *testing.T) {
	const pointer = "let p=unsafe{ref mut x as ptr mut i32};let b=unsafe{ptr_byte_offset(p,0)};"
	for _, tc := range []struct{ name, body, code string }{
		{"unsafe read", "discard read_unaligned<i32>(b);", "E5101"},
		{"unsafe write", "write_unaligned<i32>(b,1);", "E5101"},
		{"missing type", "unsafe{discard read_unaligned(b);}", "reject"},
		{"type", "unsafe{discard read_unaligned<bool>(b);}", "reject"},
		{"nonbyte", "unsafe{discard read_unaligned<i32>(p);}", "reject"},
		{"readonly", `unsafe{let r=b"abcd" as ptr u8;write_unaligned<i32>(r,0);}`, "reject"},
		{"wrong value", "unsafe{write_unaligned<u32>(b,x);}", "E1006"},
		{"null", "unsafe{let ptr u8 z=null;discard read_unaligned<u32>(z);}", "reject"},
		{"short literal", `unsafe{let r=b"abc" as ptr u8;discard read_unaligned<u32>(r);}`, "reject"},
		{"short write", "unsafe{write_unaligned<i32>(ptr_offset(b,1),1);}", "reject"},
		{"fits", "unsafe{write_unaligned<i32>(b,1);discard read_unaligned<i32>(b);}", ""},
		{"live shared", "unsafe{let s=ref x;write_unaligned<i32>(b,1);discard *s;}", "E2101"},
		{"live exclusive", "unsafe{let s=ref mut x;discard read_unaligned<i32>(b);discard *s;}", "E2101"},
		{"swap bool", "discard byte_swap(true);", "reject"},
		{"offset type", `discard bytes::read_u32_le(b"1234",x);`, "E1006"},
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

func TestUnalignedUserFunctionWins(t *testing.T) {
	r := analyzeText(t, map[string]string{"main.fy": "module main;fn i32 byte_swap(i32 n){return n;}fn i32 main(){return byte_swap(0);}"})
	assertCleanTypeResult(t, r)
}
