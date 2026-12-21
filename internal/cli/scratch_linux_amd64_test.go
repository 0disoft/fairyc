package cli

import (
	"debug/elf"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixedScratchBoundaries(t *testing.T) {
	root := executionProject(t, "", `
use std.scratch as scratch

main() -> i32 {
    var data: [32]u8 = [255 repeat 32]
    assert(!scratch.reset(edit data[0..0]))
    assert(!scratch.reset(edit data[0..7]))
    assert(scratch.used(view data) == 0)
    assert(scratch.reserve(edit data, 1, 1).len == 0)
    for byte in data { assert(byte == 255) }
    assert(scratch.reset(edit data))
    assert(scratch.used(view data) == size_of(usize))
    first := scratch.reserve(edit data, 1, 1)
    first[0] = 71
    cursor := scratch.used(view data)
    assert(cursor == size_of(usize) + 1)
    assert(scratch.reserve(edit data, 0, 1).len == 0)
    assert(scratch.reserve(edit data, 1, 0).len == 0)
    assert(scratch.reserve(edit data, 1, 3).len == 0)
    assert(scratch.reserve(edit data, 1, 9223372036854775808).len == 0)
    assert(scratch.reserve(edit data, 18446744073709551615, 8).len == 0)
    assert(scratch.reserve(edit data, 32 - cursor + 1, 1).len == 0)
    assert(scratch.used(view data) == cursor)
    rest := scratch.reserve(edit data, 32 - cursor, 1)
    assert(rest.len == 32 - cursor)
    rest[rest.len - 1] = 9
    assert(scratch.used(view data) == 32)
    assert(scratch.reserve(edit data, 1, 1).len == 0)
    assert(data[size_of(usize)] == 71 && data[31] == 9)
    assert(scratch.reset(edit data))
    assert(data[size_of(usize)] == 71 && data[31] == 9)
    return 0
}
`)
	for _, backend := range []string{"c", "native"} {
		llvmCLI(t, root, "build --release --backend "+backend)
		llvmStatus(t, filepath.Join(root, "build", "sample"), 0)
	}
}

func TestFixedScratchFreestanding(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"fairy.toml", "src/main.fy"} {
		data, err := os.ReadFile(filepath.Join("../../examples/fixed_scratch", path))
		if err != nil {
			t.Fatal(err)
		}
		writeWorkspaceFile(t, root, path, string(data))
	}
	llvmCLI(t, root, "lock")
	llvmCLI(t, root, "check --locked --cache")
	report := llvmCLI(t, root, "effects --json")
	if !strings.Contains(report, `"profile":"frame.update","effects":[]`) || !strings.Contains(report, `"profile":"kernel.irq","effects":[]`) {
		t.Fatal(report)
	}
	for _, id := range []string{"riscv64-none-elf", "x86_64-none-elf"} {
		for _, opt := range []string{"", " --release"} {
			llvmCLI(t, root, "build --target "+id+opt)
			f, err := elf.Open(filepath.Join(root, "build", id, "fixed-scratch.o"))
			if err != nil {
				t.Fatal(err)
			}
			symbols, err := f.Symbols()
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			for _, symbol := range symbols {
				if symbol.Section == elf.SHN_UNDEF && symbol.Name != "" {
					t.Fatalf("%s%s unexpected external symbol %s", id, opt, symbol.Name)
				}
			}
		}
	}
	llvmCLI(t, root, "build --release --backend native")
	llvmStatus(t, filepath.Join(root, "build", "fixed-scratch"), 0)
}
