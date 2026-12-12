package semantic_test

import "testing"

func TestVolatileBoundaries(t *testing.T) {
	const pointer = "let p=unsafe{ref mut x as ptr mut i32};let b=unsafe{ptr_byte_offset(p,0)};"
	for _, tc := range []struct{ name, body, code string }{
		{"unsafe read", "discard volatile_read<i32>(p);", "E5101"},
		{"unsafe write", "volatile_write<i32>(p,1);", "E5101"},
		{"unsafe fence", "compiler_barrier();", "E5101"},
		{"unsafe register", "discard mmio::read_u8(b);", "E5101"},
		{"missing width", "unsafe{discard volatile_read(p);}", "reject"},
		{"unsupported", "unsafe{discard volatile_read<bool>(b);}", "reject"},
		{"width", "unsafe{discard volatile_read<i32>(b);}", "reject"},
		{"signedness", "unsafe{discard mmio::read_u32(p);}", "reject"},
		{"readonly", "unsafe{let r=ref x as ptr i32;volatile_write<i32>(r,1);}", "reject"},
		{"register readonly", `unsafe{let r=b"A" as ptr u8;mmio::write_u8(r,1);}`, "reject"},
		{"wrong value", "unsafe{mmio::write_u8(b,x);}", "E1006"},
		{"barrier arguments", "unsafe{compiler_barrier(1);}", "E1010"},
		{"null", "unsafe{let ptr i32 z=null;discard volatile_read<i32>(z);}", "reject"},
		{"one past", "unsafe{volatile_write<i32>(ptr_offset(p,1),1);}", "reject"},
		{"live shared", "unsafe{let s=ref x;volatile_write<i32>(p,1);discard *s;}", "E2101"},
		{"live exclusive", "unsafe{let s=ref mut x;discard mmio::read_u8(b);discard *s;}", "E2101"},
		{"shared read", "unsafe{let r=ref x as ptr i32;discard volatile_read<i32>(r);}", ""},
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

func TestVolatileUserFunctionWins(t *testing.T) {
	r := analyzeText(t, map[string]string{"main.fy": "module main;fn i32 volatile_read(i32 n){return n;}fn i32 main(){return volatile_read(0);}"})
	assertCleanTypeResult(t, r)
}
