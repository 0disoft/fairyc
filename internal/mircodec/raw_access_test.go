package mircodec_test

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestRawAccessArtifact(t *testing.T) {
	program := verifiedSourceProgram(t, "module main;fn i32 main(){var i32 x=0;unsafe {let ptr mut i32 p=ref mut x as ptr mut i32;*p=42;return *p;}}")
	data, err := mircodec.Encode(program, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.RawAccessMIRVersion)) {
		t.Fatal("missing raw access version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.RawAccessMIRVersion), []byte(mircodec.MIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted a version downgrade")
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
				if op.Kind != mir.OperationRawStore && op.Kind != mir.OperationRawLoad {
					continue
				}
				seen[op.Kind]++
				old := *op
				op.UnsafeScope = hir.Span{}
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted missing unsafe scope")
				}
				*op = old
				op.OwnerType = hir.RawPointer(hir.TypeI32, false)
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted forged pointer mutability")
				}
				*op = old
			}
		}
	}
	if seen[mir.OperationRawLoad] != 1 || seen[mir.OperationRawStore] != 1 {
		t.Fatalf("operations: %v", seen)
	}
}
