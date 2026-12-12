package formatter

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/source"
)

func TestAssemblyFormatting(t *testing.T) {
	input := []byte(`module main; fn void f(){var i32 x=0;unsafe{asm{target x86_64; instruction "bswap {x}"; /* keep */ inout reg x;}}}`)
	a, err := Format("main.fy", input, source.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Format("main.fy", a.Bytes, source.DefaultLimits())
	if err != nil || !bytes.Equal(a.Bytes, b.Bytes) || !bytes.Contains(a.Bytes, []byte(`"bswap {x}"`)) || !bytes.Contains(a.Bytes, []byte("/* keep */")) {
		t.Fatalf("%s %v", a.Bytes, err)
	}
}
