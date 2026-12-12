package semantic_test

import "testing"

func TestSIMDBoundaries(t *testing.T) {
	const pointer = "let p=unsafe{ref mut x as ptr mut i32};let b=unsafe{ptr_byte_offset(p,0)};"
	for _, tc := range []struct{ name, body, code string }{
		{"unsafe load", "let ptr u8 q=unsafe{ptr_from_addr<u8>(100)};discard simd::load_u8x16(q);", "E5101"},
		{"unsafe store", "let ptr mut u8 q=unsafe{ptr_from_addr<u8>(100)};simd::store_unaligned_u8x16(q,simd::splat_u8x16(1));", "E5101"},
		{"mismatched lanes", "discard simd::add(simd::splat_i32x4(1),simd::splat_u32x4(1));", "E1006"},
		{"mask type", "discard simd::select(simd::splat_u8x16(1),simd::splat_i32x4(1),simd::splat_i32x4(0));", "E1006"},
		{"arity", "discard simd::add(simd::splat_i32x4(1));", "E1010"},
		{"scalar", "discard simd::add(x,x);", "reject"},
		{"wrong pointer", "unsafe{discard simd::load_u32x4(p);}", "E1006"},
		{"short owner", "unsafe{discard simd::load_unaligned_i32x4(p);}", "reject"},
		{"null", "unsafe{let ptr i32 q=null;discard simd::load_i32x4(q);}", "reject"},
		{"short literal", `unsafe{let r=b"123456789abcdef" as ptr u8;discard simd::load_unaligned_u8x16(r);}`, "reject"},
		{"readonly", `unsafe{let r=b"0123456789abcdef" as ptr u8;simd::store_unaligned_u8x16(r,simd::splat_u8x16(1));}`, "E1006"},
		{"exact", `unsafe{let r=b"0123456789abcdef" as ptr u8;discard simd::load_unaligned_u8x16(r);}`, ""},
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
