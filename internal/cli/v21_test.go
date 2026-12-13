package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/layout"
)

func TestV21Layout(t *testing.T) {
	root := "../../examples/rv64_memory"
	for _, tc := range []struct {
		name                string
		size, align, offset uint64
	}{{"Header", 6, 1, 2}, {"NativeHeader", 8, 4, 4}, {"Counter", 64, 64, 0}} {
		for _, arch := range []string{"x86_64-linux-gnu", "riscv64-linux-gnu"} {
			code, out, diag := runForTest([]string{"layout", tc.name, "--target", arch, "--json"}, root)
			var data struct {
				Schema, Target, Name string
				layout.Result
			}
			if code != 0 || json.Unmarshal([]byte(out), &data) != nil || data.Schema != "fairyc.layout/v1" || data.Target != arch || data.Name != tc.name || data.SizeBytes != tc.size || data.AlignmentBytes != tc.align || len(data.Fields) == 0 || data.Fields[len(data.Fields)-1].OffsetBytes != tc.offset {
				t.Fatalf("%d %s %s", code, out, diag)
			}
			if tc.name == "NativeHeader" && (len(data.Padding) != 1 || data.Padding[0].SizeBytes != 2 || data.Fields[1].Name != "size") {
				t.Fatalf("lost field layout: %s", out)
			}
		}
	}
}

func TestV21RejectInvalidContracts(t *testing.T) {
	dir := t.TempDir()
	if code, _, diag := runForTest([]string{"new", "demo", "--uid", "example.demo", "--template", "v2"}, dir); code != 0 {
		t.Fatal(diag)
	}
	root := filepath.Join(dir, "demo")
	for _, tc := range []struct{ source, want string }{
		{"@align(3) struct S { n: i32 }", "@align"},
		{"@align(8192) struct S { n: i32 }", "@align"},
		{"@packed @layout(C) struct S { n: i32 }", "custom layout"},
		{"@packed struct S { n: [3]i32 }", "packed fields"},
		{"@packed struct S { n: i32 }\nmain() { x := S { n: 1 }\n y := view x.n }", "packed field"},
		{"n() -> u16 { return 65536 }", "E1013"},
		{"n() -> i8 { return -129 }", "E1013"},
		{"n() -> u64 { return 18446744073709551616 }", "E1013"},
	} {
		if err := os.WriteFile(filepath.Join(root, "src", "main.fy"), []byte(tc.source), 0600); err != nil {
			t.Fatal(err)
		}
		code, _, diag := runForTest([]string{"check"}, root)
		if code == 0 || !strings.Contains(diag, tc.want) {
			t.Errorf("%s: %d %s", tc.source, code, diag)
		}
	}
}

func TestV21RV64Policy(t *testing.T) {
	for _, args := range [][]string{
		{"build", "--target", "riscv64-linux-gnu", "--locked"},
		{"test", "--target", "riscv64-linux-gnu", "--runner", "qemu", "--locked"},
		{"experimental", "emit-workspace-cxx", "--target", "riscv64-linux-gnu"},
	} {
		if code, _, _ := runForTest(args, t.TempDir()); code != ExitInvalidInvocation {
			t.Errorf("expected invocation error for %v, got %d", args, code)
		}
	}
}
