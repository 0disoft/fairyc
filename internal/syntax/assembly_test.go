package syntax

import (
	"testing"

	"github.com/0disoft/fairyc/internal/source"
)

func TestAssemblySyntax(t *testing.T) {
	for _, bad := range []string{
		`asm { target x86_64; instruction 1; }`,
		`asm { target x86_64; instruction "bswap {x}"; inout x; }`,
		`asm { target x86_64; instruction "nop" }`,
		`asm { target x86_64; instruction "nop"; mystery x; }`,
		`asm { target x86_64; instruction "nop"; memory read; `,
	} {
		file := source.NewFile("main.fy", []byte("module main; fn void f(){unsafe{"+bad+"}}"))
		if Parse(file, source.DefaultLimits()).ErrorFree() {
			t.Fatal("accepted " + bad)
		}
	}
}
