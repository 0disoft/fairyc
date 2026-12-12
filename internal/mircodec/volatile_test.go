package mircodec_test

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestVolatileArtifact(t *testing.T) {
	program := verifiedSourceProgram(t, `module main;
fn i32 main(){var i32 x=1;unsafe{
let p=ref mut x as ptr mut i32;
volatile_write<i32>(p,2);compiler_barrier();discard volatile_read<i32>(p);
}return x;}`)
	data, err := mircodec.Encode(program, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.VolatileMIRVersion)) {
		t.Fatal("missing memory version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.VolatileMIRVersion), []byte(mircodec.UnalignedMIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted unaligned-only version")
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
					t.Fatal("accepted operation without unsafe scope")
				}
				*op = old
				op.OwnerType = hir.TypeI64
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted forged volatile width")
				}
				*op = old
			}
		}
	}
	if seen != 3 {
		t.Fatal(seen)
	}
}
