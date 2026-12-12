package mircodec_test

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestUnalignedArtifact(t *testing.T) {
	program := verifiedSourceProgram(t, `module main;
fn i32 main(){var i32 x=1;unsafe{
let p=ref mut x as ptr mut i32;
let b=ptr_byte_offset(p,0);write_unaligned<i32>(b,2);
}return x;}`)
	data, err := mircodec.Encode(program, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.UnalignedMIRVersion)) {
		t.Fatal("missing memory version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.UnalignedMIRVersion), []byte(mircodec.MemoryMIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted memory-only version")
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
					t.Fatal("accepted write without unsafe scope")
				}
				*op = old
				op.OwnerType = hir.TypeI64
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted forged unaligned width")
				}
				*op = old
			}
		}
	}
	if seen != 1 {
		t.Fatal(seen)
	}
}
