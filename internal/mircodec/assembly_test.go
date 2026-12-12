package mircodec_test

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestAssemblyArtifact(t *testing.T) {
	program := verifiedSourceProgram(t, `module main;
fn i32 main(){var i32 x=1;unsafe{
asm {target x86_64;instruction "neg {x}";inout reg x;clobber cc;}
}return x;}`)
	data, err := mircodec.Encode(program, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.AssemblyMIRVersion)) {
		t.Fatal("missing assembly version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.AssemblyMIRVersion), []byte(mircodec.SIMDMIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted SIMD-only version")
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
				if op.Kind != mir.OperationAssembly {
					continue
				}
				seen++
				old := *op
				op.UnsafeScope = hir.Span{}
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted operation without unsafe scope")
				}
				*op = old
				op.Fields = nil
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("missing cc accepted")
				}
				*op = old
				op.Operator = "call"
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("unknown instruction accepted")
				}
				*op = old
				op.Field = "aarch64"
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted forged target")
				}
				*op = old
			}
		}
	}
	if seen != 1 {
		t.Fatal(seen)
	}
}
