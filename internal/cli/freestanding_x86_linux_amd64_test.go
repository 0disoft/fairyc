package cli

import (
	"debug/elf"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestX86Freestanding(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fairy.toml", "src/main.fy", "board.c", "start.S", "layout.ld"} {
		data, err := os.ReadFile(filepath.Join("../../examples/x86_64_board", name))
		if err != nil {
			t.Fatal(err)
		}
		writeV26(t, root, name, string(data))
	}
	var spec target.Spec
	if err := json.Unmarshal([]byte(llvmCLI(t, root, "experimental target-spec x86_64-none-elf")), &spec); err != nil {
		t.Fatal(err)
	}
	if target.Validate(spec) != nil || spec.ID != target.X8664NoneELF || spec.OperatingSystem != "none" || spec.Environment != "elf" || spec.Stack.RedZoneBytes != 0 || spec.Stack.CallAlignmentBytes != 16 || spec.Evidence.Supported {
		t.Fatal(spec)
	}
	spec.Stack.RedZoneBytes = 128
	if target.Validate(spec) == nil {
		t.Fatal("accepted a hosted red zone")
	}
	llvmCLI(t, root, "check --backend native --target x86_64-none-elf")
	ir := llvmCLI(t, root, "emit --ir --target x86_64-none-elf")
	for _, line := range strings.Split(ir, "\n") {
		if strings.HasPrefix(line, "define ") && !strings.Contains(line, " noredzone nounwind ") {
			t.Fatal(line)
		}
	}
	if !strings.Contains(ir, "@llvm.trap()") || !strings.Contains(ir, "@board_check(") {
		t.Fatal(ir)
	}
	asm := llvmCLI(t, root, "emit --asm --target x86_64-none-elf")
	if !strings.Contains(asm, "ud2") {
		t.Fatal("missing invalid-opcode trap", asm)
	}
	file := func(name string) string { return filepath.Join(root, name) }
	for _, name := range []string{"board.c", "start.S"} {
		cmd := exec.CommandContext(t.Context(), "clang", "--target=x86_64-none-elf", "-ffreestanding", "-mno-red-zone", "-c", file(name), "-o", file(name+".o"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		} else if len(out) > 0 {
			t.Log(string(out))
		}
	}
	for _, opt := range []string{"", " --release"} {
		code, _, report := runForTest(strings.Fields("build --target x86_64-none-elf --timings"+opt), root)
		var counters struct{ ObjectCompiles, Links *int }
		if code != 0 || json.Unmarshal([]byte(report), &counters) != nil || counters.ObjectCompiles == nil || *counters.ObjectCompiles != 1 || counters.Links == nil || *counters.Links != 0 {
			t.Fatal(code, report)
		}
		path := file("build/x86_64-none-elf/x86-board.o")
		obj, err := elf.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if obj.Class != elf.ELFCLASS64 || obj.Type != elf.ET_REL || obj.Machine != elf.EM_X86_64 || obj.Section(".text.main") == nil || obj.Section(".eh_frame") != nil {
			t.Error("unexpected object layout", obj.FileHeader)
		}
		obj.Close()
		runV25(t, 0, "ld", "-static", "-T", file("layout.ld"), "-o", file("probe"), file("start.S.o"), path, file("board.c.o"))
		image, err := elf.Open(file("probe"))
		if err != nil {
			t.Fatal(err)
		}
		boot, bss := image.Section(".text.boot"), image.Section(".bss")
		if boot == nil || image.Entry != boot.Addr || boot.Flags&elf.SHF_EXECINSTR == 0 || bss == nil || bss.Type != elf.SHT_NOBITS || bss.Size < 8 || bss.Flags&elf.SHF_WRITE == 0 {
			t.Error("invalid startup sections")
		}
		for _, seg := range image.Progs {
			if seg.Flags&elf.PF_W != 0 && seg.Flags&elf.PF_X != 0 {
				t.Error("writable executable segment")
			}
		}
		image.Close()
		runV25(t, 42, file("probe"))
	}
}

func TestX86FreestandingRestrictions(t *testing.T) {
	root, _ := llvmProject(t)
	for _, cmd := range []string{"build --cache", "build --backend auto", "build --backend c", "build --cpu native", "check --backend interpreter"} {
		if code, _, _ := runForTest(strings.Fields(cmd+" --target x86_64-none-elf"), root); code == 0 {
			t.Fatal(cmd)
		}
	}
	for _, tc := range []struct{ src, why string }{
		{"@effects(console) main() -> i32 { return 0 }", "hosted effects"},
		{"extern C puts(x: i32) -> i32\nmain() -> i32 { return unsafe {puts(1)} }", "board_ C symbol"},
	} {
		writeV26(t, root, "src/main.fy", tc.src+"\n")
		code, _, diag := runForTest(strings.Fields("build --target x86_64-none-elf"), root)
		if code == 0 || !strings.Contains(diag, tc.why) {
			t.Fatal(code, diag)
		}
	}
}
