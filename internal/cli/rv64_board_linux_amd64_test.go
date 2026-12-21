package cli

import (
	"debug/elf"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/target"
)

func TestRV64BoardObject(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fairy.toml", "src/main.fy"} {
		data, err := os.ReadFile(filepath.Join("../../examples/rv64_board", path))
		if err != nil {
			t.Fatal(err)
		}
		writeV26(t, root, path, string(data))
	}
	llvmCLI(t, root, "check --backend native --target riscv64-none-elf")
	ir := llvmCLI(t, root, "emit --ir --target riscv64-none-elf")
	for _, want := range []string{"@fy_bare_move(", "@fy_bare_fill(", "@fy_bare_compare(", "@llvm.trap("} {
		if !strings.Contains(ir, want) {
			t.Fatalf("missing %s", want)
		}
	}
	for _, opt := range []string{"", " --release"} {
		llvmCLI(t, root, "build --target riscv64-none-elf"+opt)
		obj, err := elf.Open(filepath.Join(root, "build/riscv64-none-elf/rv64-board.o"))
		if err != nil {
			t.Fatal(err)
		}
		syms, err := obj.Symbols()
		obj.Close()
		if err != nil || obj.Machine != elf.EM_RISCV || obj.Type != elf.ET_REL || obj.Class != elf.ELFCLASS64 {
			t.Fatal(obj.FileHeader, err)
		}
		var imports []string
		for _, s := range syms {
			if s.Section == elf.SHN_UNDEF && s.Name != "" {
				imports = append(imports, s.Name)
			}
		}
		slices.Sort(imports)
		if !slices.Equal(imports, []string{"board_check", "board_count"}) {
			t.Fatal(opt, imports)
		}
	}
}

func TestRV64BoardRejections(t *testing.T) {
	root, _ := llvmProject(t)
	for _, tc := range []struct{ src, why string }{
		{"extern C puts(x: i32) -> i32\nmain() -> i32 { return unsafe { puts(1) } }", "board_ C symbol"},
		{"extern C board_wide() -> f32\nmain() -> i32 { return 0 }", "scalar or void result"},
		{"@ffi_unchecked\nextern C board_read(x: *i32) -> i32\nmain() -> i32 { return 0 }", "checked ownership"},
		{"@effects(filesystem) main() -> i32 { return 0 }", "hosted effects"},
		{"use std.io as io\n@effects(console) main() -> i32 { discard io.write_stderr(\"test\")\n return 0 }", "hosted effects"},
	} {
		writeV26(t, root, "src/main.fy", tc.src+"\n")
		for _, cmd := range []string{"check --backend native", "build"} {
			code, _, diag := runForTest(strings.Fields(cmd+" --target riscv64-none-elf"), root)
			if code == 0 || !strings.Contains(diag, tc.why) {
				t.Fatalf("%s %s: %d %s", cmd, tc.src, code, diag)
			}
		}
	}
}

// A board_ prefix alone must not admit an undeclared reference emitted by LLVM.
func TestRV64BoardUnexpectedImport(t *testing.T) {
	m := llvmbackend.Module{Target: target.RISCV64NoneELF, Units: []llvmbackend.Unit{{
		Symbol: "main", Body: `declare i32 @board_unlisted()
define i32 @main() {
  %v = call i32 @board_unlisted()
  ret i32 %v
}
`}}}
	_, err := cdriver.LLVM(t.Context(), m, "build", cdriver.LLVMOptions{})
	if err == nil || !strings.Contains(err.Error(), "external symbol board_unlisted") {
		t.Fatal(err)
	}
}
