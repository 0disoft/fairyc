package semantic_test

import "testing"

func TestPointerAddressBoundaries(t *testing.T) {
	const pointer = "let p=unsafe{ref mut x as ptr mut i32};"
	for _, tc := range []struct{ name, body, code string }{
		{"to outside", "discard ptr_to_addr(p);", "E5101"},
		{"from outside", "let ptr i32 q=ptr_from_addr(0);", "E5101"},
		{"with outside", "discard ptr_with_addr(p,1);", "E5101"},
		{"width", "unsafe{let i32 a=1;let ptr i32 q=ptr_from_addr(a);}", "E1006"},
		{"arity", "unsafe{discard ptr_with_addr(p);}", "E1010"},
		{"safe ref", "unsafe{discard ptr_to_addr(ref x);}", "reject"},
		{"readonly", "unsafe{let q=ptr_from_addr<i32>(ptr_to_addr(p));*q=1;}", "E1008"},
		{"strengthening", "unsafe{let r=ref x as ptr i32;let a=ptr_to_addr(r);let b=a;let ptr mut i32 q=ptr_from_addr(b);}", "reject"},
		{"retype", "unsafe{let ptr u8 q=ptr_from_addr(ptr_to_addr(p));}", "reject"},
		{"unrelated", "unsafe{var i32 y=0;let r=ref mut y as ptr mut i32;discard ptr_with_addr(p,ptr_to_addr(r));}", "reject"},
		{"zero", "unsafe{let ptr i32 q=ptr_from_addr(0);discard *q;}", "reject"},
		{"with zero", "unsafe{discard ptr_with_addr(p,0);}", "reject"},
		{"one past", "unsafe{let end=ptr_from_addr(p,1);let ptr i32 q=ptr_from_addr(ptr_to_addr(end));discard *q;}", "reject"},
		{"loan", "unsafe{let a=ptr_to_addr(p);let b=a;let ptr mut i32 q=ptr_from_addr(b);let s=ref x;*q=5;discard *s;}", "E2101"},
		{"with loan", "unsafe{let q=ptr_with_addr(p,ptr_to_addr(p));let s=ref x;*q=5;discard *s;}", "E2101"},
		{"compare null", "unsafe{let ptr i32 q=ptr_from_addr(0);assert(q==null);}", ""},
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

func TestPointerAddressUserFunctionWins(t *testing.T) {
	r := analyzeText(t, map[string]string{"main.fy": "module main;fn i32 ptr_from_addr(i32 n){return n;}fn i32 main(){return ptr_from_addr(0);}"})
	assertCleanTypeResult(t, r)
}

func TestPointerAddressIndirectStore(t *testing.T) {
	const start = `module main; fn void f(){var i32 x=7;unsafe{
        var usize a=0;let p=ref mut a as ptr mut usize;a=0;
        let addr=ptr_to_addr(ref x as ptr i32);`
	for _, store := range []string{
		"*p=addr;", "p[0]=addr;", "volatile_write<usize>(p,addr);",
		`asm{target x86_64;instruction "mov {addr}, ({p})";in reg addr;in reg p;memory write;}`,
	} {
		t.Run(store, func(t *testing.T) {
			r := analyzeText(t, map[string]string{"main.fy": start + store + "let q=ptr_from_addr<i32>(a);discard *q;}}"})
			assertCleanTypeResult(t, r)
			r = analyzeText(t, map[string]string{"main.fy": start + store + "let ptr mut i32 q=ptr_from_addr(a);*q=1;}}"})
			if len(r.Unsupported) == 0 {
				t.Fatal("indirect store lost read-only address origin")
			}
		})
	}
}

func TestPointerAddressIndirectReplacement(t *testing.T) {
	const start = `module main; fn void f() {
        var i32 x=7; var i32 y=8;
        unsafe {
            var usize a=0;
            let p=ref mut a as ptr mut usize;
            a=ptr_to_addr(ref mut x as ptr mut i32);
    `
	const next = "let addr=ptr_to_addr(ref mut y as ptr mut i32);"
	const recoverPointer = "let ptr mut i32 q=ptr_from_addr(a);"
	for _, tc := range []struct{ name, store string }{
		{"deref", "*p=addr;"},
		{"index", "p[0]=addr;"},
		{"volatile", "volatile_write<usize>(p,addr);"},
		{"assembly", `asm{target x86_64;instruction "mov {addr}, ({p})";in reg addr;in reg p;memory write;}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := start + next + tc.store + recoverPointer
			old := analyzeText(t, map[string]string{"main.fy": prefix + "let s=ref x;*q=5;discard *s;}}"})
			assertCleanTypeResult(t, old)
			current := analyzeText(t, map[string]string{"main.fy": prefix + "let s=ref y;*q=5;discard *s;}}"})
			if len(current.Unsupported) != 0 || len(current.Diagnostics) != 1 || current.Diagnostics[0].Code != "E2101" {
				t.Fatalf("expected conflict on new owner: %+v %+v", current.Diagnostics, current.Unsupported)
			}
			zero := analyzeText(t, map[string]string{"main.fy": start + "let usize addr=0;" + tc.store + recoverPointer + "discard *q;}}"})
			if len(zero.Diagnostics) != 0 || len(zero.Unsupported) != 1 || zero.Unsupported[0].Feature != "dereference of a known null pointer" {
				t.Fatalf("expected null after replacement: %+v %+v", zero.Diagnostics, zero.Unsupported)
			}
		})
	}
}
