package mircodec_test

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestPointerArithmeticArtifact(t *testing.T) {
	program := verifiedSourceProgram(t, `module main;
fn i32 main(){var i32 x=1;unsafe{
let p=ref mut x as ptr mut i32;
p[0]+=1;
let q=ptr_offset(p,1);
let b=ptr_byte_offset(p,0);
assert(ptr_distance(p,q)== -1);
discard *b;
}return x;}`)
	data, err := mircodec.Encode(program, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.PointerArithmeticMIRVersion)) {
		t.Fatal("missing pointer arithmetic version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.PointerArithmeticMIRVersion), []byte(mircodec.RawAccessMIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted raw-access-only version")
	}
	decoded, err := mircodec.Decode(data, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[mir.OperationKind]int{}
	for _, fn := range decoded.Functions {
		for _, block := range fn.Blocks {
			for i := range block.Operations {
				op := &block.Operations[i]
				switch op.Kind {
				case mir.OperationPointerOffset, mir.OperationPointerByteOffset, mir.OperationPointerDistance:
				default:
					continue
				}
				seen[op.Kind]++
				old := *op
				op.UnsafeScope = hir.Span{}
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted missing unsafe scope")
				}
				*op = old
				op.IndexType = hir.TypeBool
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted forged operand type")
				}
				*op = old
				op.Type = hir.RawPointer(hir.TypeI64, true)
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted forged result type")
				}
				*op = old
			}
		}
	}
	if seen[mir.OperationPointerOffset] != 2 || seen[mir.OperationPointerByteOffset] != 1 || seen[mir.OperationPointerDistance] != 1 {
		t.Fatal(seen)
	}
}
