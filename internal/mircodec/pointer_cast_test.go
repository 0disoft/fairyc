package mircodec_test

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestPointerCastArtifact(t *testing.T) {
	program := verifiedSourceProgram(t, `module main;
fn i32 main(){var i32 x=1;unsafe{
let p=ref x as ptr i32;
let a=ptr_to_addr(p);
let ptr u8 q=ptr_cast(p);
assert(ptr_to_addr(q)==a);
}return x;}`)
	data, err := mircodec.Encode(program, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.PointerCastMIRVersion)) {
		t.Fatal("missing pointer cast version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.PointerCastMIRVersion), []byte(mircodec.PointerAddressMIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted pointer-address-only version")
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
				if op.Kind != mir.OperationPointerCast {
					continue
				}
				seen++
				old := *op
				op.UnsafeScope = hir.Span{}
				if len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted cast without unsafe scope")
				}
				*op = old
				op.Type = hir.RawPointer(hir.TypeU8, true)
				if mir.ValidPointerAddress(*op) || len(mir.Verify(decoded)) == 0 {
					t.Fatal("accepted write upgrade")
				}
				*op = old
			}
		}
	}
	if seen != 1 {
		t.Fatal(seen)
	}
}
