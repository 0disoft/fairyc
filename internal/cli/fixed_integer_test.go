package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/mircodec"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestFixedIntegerExecution(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "fixed_integer")
	w, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := workspacecompiler.Check(w)
	if err != nil || !checked.Verified {
		t.Fatalf("%v %+v %+v", err, checked.Semantic.Diagnostics, checked.Semantic.Unsupported)
	}
	encoded, err := mircodec.Encode(checked.MIR, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := mircodec.Decode(encoded, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	out, err := interpreter.Execute(decoded, tokenScannerEntry(t, checked))
	if err != nil || out.Kind != interpreter.OutcomeReturn || out.Value != 0 {
		t.Fatalf("fixed integers: %v %+v", err, out)
	}
}

func TestFixedIntegerRejection(t *testing.T) {
	for _, tc := range []struct{ body, code string }{
		{"x := bits.u64_low(18446744073709551616)", "E1013"},
		{"x := bits.u64_low(0x10000000000000000)", "E1013"},
		{"x: usize = 1\n    y := bits.u64_low(x)", "E1006"},
		{"x := bits.u64_checked_mul(1)", "E1010"},
		{"x: i64 = 1\n    y := bits.u64_low(x)", "E1006"},
	} {
		root := boundaryProject(t, "v4")
		putBoundary(t, root, "main() -> i32 {\n    "+tc.body+"\n    return 0\n}\n")
		code, _, msg := runForTest([]string{"check"}, root)
		if code == 0 || !strings.Contains(msg, tc.code) {
			t.Fatalf("%s: %d %s", tc.body, code, msg)
		}
	}
}
