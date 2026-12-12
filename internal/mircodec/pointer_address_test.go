package mircodec_test

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestPointerAddressArtifact(t *testing.T) {
	program := verifiedSourceProgram(t, `module main;
fn i32 main(){var i32 x=1;unsafe{
let p=ref mut x as ptr mut i32;
let a=ptr_to_addr(p);
let ptr mut i32 q=ptr_from_addr(a);
let r=ptr_with_addr(p,a);
*q+=1;
*r+=1;
}return x;}`)
	data, err := mircodec.Encode(program, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.PointerAddressMIRVersion)) {
		t.Fatal("missing pointer address version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.PointerAddressMIRVersion), []byte(mircodec.PointerArithmeticMIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted pointer-arithmetic-only version")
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
				case mir.OperationPointerToAddress, mir.OperationAddressToPointer, mir.OperationPointerWithAddress:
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
				op.OwnerType = hir.TypeBool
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
	if seen[mir.OperationPointerToAddress] != 1 || seen[mir.OperationAddressToPointer] != 1 || seen[mir.OperationPointerWithAddress] != 1 {
		t.Fatal(seen)
	}
}
