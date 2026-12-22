package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/mircodec"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestEndianReads(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "endian_reads")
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
	p, err := mircodec.Decode(encoded, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	out, err := interpreter.Execute(p, tokenScannerEntry(t, checked))
	if err != nil || out.Kind != interpreter.OutcomeReturn || out.Value != 0 {
		t.Fatalf("%v %+v", err, out)
	}
}

func TestEndianAlias(t *testing.T) {
	root := executionProject(t, "", `use std.bytes as wire
main() -> i32 {
    var data: [3]u8 = [0, 128, 0]
    v := wire.read_i16_be(edit data[0..3], 1) catch err { return 1 }
    if v != -32768 { return 2 }
    return 0
}
`)
	if code, _, msg := runForTest([]string{"check"}, root); code != 0 {
		t.Fatal(code, msg)
	}
}

func TestBorrowedWorkspaceConflicts(t *testing.T) {
	body, err := os.ReadFile("../../examples/borrowed_workspace/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, before, after string }{
		{"two outputs", "out, edit sites, edit lengths", "out, edit sites, edit sites"},
		{"input and output", "out, edit sites, edit lengths", "out, edit pending, edit lengths"},
		{"after reset", "assert(arena[0]", "assert(out[0] == 1)\n    assert(arena[0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := strings.Replace(string(body), tc.before, tc.after, 1)
			if changed == string(body) {
				t.Fatal("fixture drift")
			}
			root := executionProject(t, "", changed)
			if code, _, msg := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(msg, "E2101:") {
				t.Fatal(code, msg)
			}
		})
	}
}
