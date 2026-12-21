package cdriver

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"strings"
	"testing"
)

func TestRV64VirtInputs(t *testing.T) {
	if _, err := readVirtBoard(virtManifest, virtStartup, virtScript); err != nil {
		t.Fatal(err)
	}
	for _, inputs := range [][3][]byte{
		{virtManifest, nil, virtScript}, {virtManifest, virtStartup, nil},
		{bytes.ReplaceAll(virtManifest, []byte("lp64"), []byte("lp64d")), virtStartup, virtScript},
		{bytes.ReplaceAll(virtManifest, []byte("2214592512"), []byte("2214592513")), virtStartup, virtScript},
	} {
		if _, err := readVirtBoard(inputs[0], inputs[1], inputs[2]); err == nil {
			t.Fatal("accepted changed board inputs")
		}
	}
	var h elf.Header64
	copy(h.Ident[:], "\x7fELF\x02\x01\x01")
	h.Machine, h.Type, h.Version, h.Flags = uint16(elf.EM_RISCV), uint16(elf.ET_REL), 1, 5
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.LittleEndian, h); err != nil {
		t.Fatal(err)
	}
	if err := (virtBoard{}).inspect(buf.Bytes(), "kernel.o"); err == nil || !strings.Contains(err.Error(), "expected RV64 LP64") {
		t.Fatalf("LP64D: %v", err)
	}
}

func TestRV64VirtLayout(t *testing.T) {
	b, err := readVirtBoard(virtManifest, virtStartup, virtScript)
	if err != nil {
		t.Fatal(err)
	}
	base := b.ImageStart
	rw := base + 8192
	f := &elf.File{FileHeader: elf.FileHeader{Entry: base}}
	for i, flags := range []elf.ProgFlag{elf.PF_R | elf.PF_X, elf.PF_R, elf.PF_R | elf.PF_W} {
		addr := base + 4096*uint64(i)
		f.Progs = append(f.Progs, &elf.Prog{ProgHeader: elf.ProgHeader{Type: elf.PT_LOAD, Flags: flags, Vaddr: addr, Paddr: addr, Memsz: 256, Filesz: 256, Align: 4096}})
	}
	f.Progs[2].Memsz = 4096 + b.StackBytes
	f.Progs[2].Filesz = 0
	section := func(name string, addr, size uint64, typ elf.SectionType, flags elf.SectionFlag) {
		f.Sections = append(f.Sections, &elf.Section{SectionHeader: elf.SectionHeader{Name: name, Addr: addr, Size: size, Type: typ, Flags: elf.SHF_ALLOC | flags}})
	}
	section(".text", base, 256, elf.SHT_PROGBITS, elf.SHF_EXECINSTR)
	section(".rodata", base+4096, 256, elf.SHT_PROGBITS, 0)
	section(".bss", rw, 16, elf.SHT_NOBITS, elf.SHF_WRITE)
	section(".stack", rw+4096, b.StackBytes, elf.SHT_NOBITS, elf.SHF_WRITE)
	syms := map[string]uint64{"_start": base, "main": base + 16, "__bss_start": rw, "__bss_end": rw + 16, "__stack_bottom": rw + 4096, "__stack_top": rw + 4096 + b.StackBytes}
	if err := b.layout(f, syms); err != nil {
		t.Fatal(err)
	}
	for _, field := range []*uint64{&f.Entry, &f.Progs[1].Vaddr, &f.Sections[1].Addr, &f.Sections[3].Size, &f.Sections[0].Offset} {
		old := *field
		*field = base + 8
		if err := b.layout(f, syms); err == nil {
			t.Fatal("accepted invalid placement")
		}
		*field = old
	}
	f.Progs[2].Flags |= elf.PF_X
	if err := b.layout(f, syms); err == nil {
		t.Fatal("accepted executable stack segment")
	}
}
