package cdriver

import (
	"bytes"
	"context"
	"debug/elf"
	_ "embed"
	"fmt"

	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/target"
)

//go:embed x86limine/start.S
var limineStartup []byte

//go:embed x86limine/layout.ld
var limineScript []byte

func X86Kernel(ctx context.Context, m llvmbackend.Module, release bool) ([]byte, error) {
	if m.Target != target.X8664NoneELF || !m.HasBoardImport("board_protect") {
		return nil, fmt.Errorf("x86_64-limine requires board_protect() -> i32")
	}
	obj, err := LLVM(ctx, m, "build", LLVMOptions{Release: release})
	if err != nil {
		return nil, err
	}
	return linkKernel(ctx, obj.Image, limineStartup, limineScript, []string{"--target=x86_64-none-elf"}, []string{"-m", "elf_x86_64", "-static", "-z", "max-page-size=4096"}, inspectX86)
}

func inspectX86(data []byte, name string) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer f.Close()
	kind := elf.ET_REL
	if name == "kernel.elf" {
		kind = elf.ET_EXEC
	}
	if f.Type != kind || f.Machine != elf.EM_X86_64 || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return fmt.Errorf("invalid x86-64 image %s", name)
	}
	symbols, err := f.Symbols()
	if err != nil {
		return err
	}
	defined := map[string]uint64{}
	for _, s := range symbols {
		if s.Name == "" {
			continue
		}
		if s.Section == elf.SHN_UNDEF {
			if name == "kernel.o" && s.Name == "board_protect" {
				continue
			}
			if name == "start.o" && (s.Name == "main" || s.Name == "__stack_top" || s.Name == "__bss_start" || s.Name == "__bss_end") {
				continue
			}
			return fmt.Errorf("%s: unexpected import %s", name, s.Name)
		}
		if elf.ST_BIND(s.Info) == elf.STB_GLOBAL {
			defined[s.Name] = s.Value
		}
	}
	if kind == elf.ET_REL {
		return nil
	}
	const base = 0xffffffff80000000
	if f.Entry != base || defined["_start"] != base || len(f.Progs) != 3 {
		return fmt.Errorf("invalid Limine entry or segments")
	}
	end := uint64(base)
	for i, flags := range []elf.ProgFlag{elf.PF_R | elf.PF_X, elf.PF_R, elf.PF_R | elf.PF_W} {
		p := f.Progs[i]
		if p.Type != elf.PT_LOAD || p.Flags != flags || p.Align != 4096 || p.Vaddr%4096 != 0 || p.Vaddr < end || p.Vaddr >= base+1<<24 || p.Memsz == 0 || p.Memsz > base+(1<<24)-p.Vaddr || p.Filesz > p.Memsz {
			return fmt.Errorf("invalid Limine load region %d", i)
		}
		end = p.Vaddr + p.Memsz
	}
	if defined["main"] < base || defined["main"] >= base+f.Progs[0].Memsz || defined["__stack_top"] != end || end-defined["__bss_end"] != 65536 || defined["__bss_start"] < f.Progs[2].Vaddr {
		return fmt.Errorf("invalid Limine main or stack")
	}
	return nil
}
