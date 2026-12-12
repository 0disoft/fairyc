package mircodec_test

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestMemoryIntrinsicArtifact(t *testing.T) {
	program := verifiedSourceProgram(t, `module main;
fn i32 main(){var i32 x=1;unsafe{
let p=ref mut x as ptr mut i32;
mem_zero(p,4);
}return x;}`)
	data, err := mircodec.Encode(program, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.MemoryMIRVersion)) {
		t.Fatal("missing memory version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.MemoryMIRVersion), []byte(mircodec.PointerCastMIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted pointer-cast-only version")
	}
	decoded, err := mircodec.Decode(data, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, fn := range decoded.Functions {
		for _, block := range fn.Blocks {
			for i := range block.Operations {
				op := &block.Operations[i]
				if op.Kind != mir.OperationMemory {
					continue
				}
				seen++
				old := *op
				op.UnsafeScope = hir.Span{}
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted cast without unsafe scope")
				}
				*op = old
				op.Operator = "mem::fill"
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted raw storage as a slice")
				}
				*op = old
			}
		}
	}
	if seen != 1 {
		t.Fatal(seen)
	}
}
