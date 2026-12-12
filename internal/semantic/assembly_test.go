package semantic_test

import "testing"

func TestAssemblyBoundaries(t *testing.T) {
	const pointer = "let p=unsafe{ref mut x as ptr mut i32};let b=unsafe{ptr_byte_offset(p,0)};"
	for _, tc := range []struct{ name, body, code string }{
		{"unsafe", `asm{target x86_64;instruction "bswap {x}";inout reg x;}`, "E5101"},
		{"target", `unsafe{asm{target aarch64;instruction "nop";}}`, "reject"},
		{"stack", `unsafe{asm{target x86_64;instruction "nop";clobber rsp;}}`, "reject"},
		{"call", `unsafe{asm{target x86_64;instruction "call foo";}}`, "reject"},
		{"jump", `unsafe{asm{target x86_64;instruction "jmp label";}}`, "reject"},
		{"extra", `unsafe{asm{target x86_64;instruction "bswap {x}; nop";inout reg x;}}`, "reject"},
		{"missing cc", `unsafe{asm{target x86_64;instruction "neg {x}";inout reg x;}}`, "reject"},
		{"duplicate", `unsafe{asm{target x86_64;instruction "nop";clobber cc;clobber cc;}}`, "reject"},
		{"placeholder", `unsafe{asm{target x86_64;instruction "bswap {y}";inout reg x;}}`, "reject"},
		{"immutable", `let y=2;unsafe{asm{target x86_64;instruction "mov {x}, {y}";in reg x;out reg y;}}`, "E1008"},
		{"width", `let u32 y=2;unsafe{asm{target x86_64;instruction "mov {y}, {x}";in reg y;out reg x;}}`, "reject"},
		{"borrowed output", `let s=ref x;unsafe{asm{target x86_64;instruction "bswap {x}";inout reg x;}}discard *s;`, "E2101"},
		{"memory mode", `unsafe{asm{target x86_64;instruction "mov ({p}), {x}";in reg p;out reg x;memory write;}}`, "reject"},
		{"null", `unsafe{let ptr i32 q=null;asm{target x86_64;instruction "mov ({q}), {x}";in reg q;out reg x;memory read;}}`, "reject"},
		{"readonly", `unsafe{let q=ref x as ptr i32;asm{target x86_64;instruction "mov {x}, ({q})";in reg x;in reg q;memory write;}}`, "reject"},
		{"borrowed memory", `let y=2;let s=ref x;unsafe{asm{target x86_64;instruction "mov {y}, ({p})";in reg y;in reg p;memory write;}}discard *s;`, "E2101"},
		{"fence effect", `unsafe{asm{target x86_64;instruction "mfence";}}`, "reject"},
		{"inout", `unsafe{asm{target x86_64;instruction "bswap {x}";inout reg x;}}`, ""},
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

func TestAssemblyUserFunctionWins(t *testing.T) {
	r := analyzeText(t, map[string]string{"main.fy": "module main;fn i32 asm(i32 n){return n;}fn i32 main(){return asm(0);}"})
	assertCleanTypeResult(t, r)
}

func TestAssemblyExplicitBlock(t *testing.T) {
	r := analyzeText(t, map[string]string{"main.fy": `module main;unsafe fn void f(){asm{target x86_64;instruction "pause";}}`})
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "E5101" {
		t.Fatalf("%+v", r.Diagnostics)
	}
}
