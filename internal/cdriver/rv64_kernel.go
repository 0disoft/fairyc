package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/target"
)

//go:embed rv64virt/board.json
var virtManifest []byte

//go:embed rv64virt/start.S
var virtStartup []byte

//go:embed rv64virt/layout.ld
var virtScript []byte

//go:embed rv64virt/sv39.S
var virtPages []byte

//go:embed rv64virt/sv39.ld
var pageScript []byte

const virtISA = "rv64imac_zicsr_zifencei_zicntr"

var rv64KernelFlags = []string{"-march=" + virtISA, "-mabi=lp64", "-mcmodel=medany", "-mno-relax", "-fno-unwind-tables", "-fno-asynchronous-unwind-tables"}

type virtBoard struct {
	Schema, ISA, ABI, Entry            string
	ImageStart, ImageLimit, StackBytes uint64
	Sections                           []string
	StartupSHA256, LinkerSHA256        string
	UARTSHA256, TimerSHA256            string
	PagesSHA256, PageLinkerSHA256      string
	pages                              bool
	UARTTX, UARTStatus, RegisterBytes  uint64
	timer                              bool
}

func readVirtBoard(manifest, start, script []byte) (virtBoard, error) {
	var b virtBoard
	if err := json.Unmarshal(manifest, &b); err != nil {
		return b, err
	}
	if b.Schema != "fairyc.rv64-virt/v1" || b.ISA != virtISA || b.ABI != "lp64" || b.Entry != "_start" ||
		b.ImageStart != 0x80200000 || b.ImageLimit != 0x84000000 || b.StackBytes != 65536 ||
		!slices.Equal(b.Sections, []string{".text", ".rodata", ".data", ".bss", ".stack"}) ||
		b.UARTTX != 0x10000000 || b.UARTStatus != 0x10000005 || b.RegisterBytes != 1 ||
		fmt.Sprintf("%x", sha256.Sum256(virtPages)) != b.PagesSHA256 || fmt.Sprintf("%x", sha256.Sum256(pageScript)) != b.PageLinkerSHA256 ||
		fmt.Sprintf("%x", sha256.Sum256(virtUART)) != b.UARTSHA256 || fmt.Sprintf("%x", sha256.Sum256(virtTimer)) != b.TimerSHA256 ||
		fmt.Sprintf("%x", sha256.Sum256(start)) != b.StartupSHA256 || fmt.Sprintf("%x", sha256.Sum256(script)) != b.LinkerSHA256 {
		return b, fmt.Errorf("rv64-virt board manifest or input digest mismatch")
	}
	return b, nil
}

// RV64Kernel links only the compiler's reviewed boot inputs. The object-only
// RV64GC route never participates in this LP64 link.
func RV64Kernel(ctx context.Context, m llvmbackend.Module, release bool, timer string, pages, metrics bool) ([]byte, error) {
	if m.Target != target.RISCV64NoneELF {
		return nil, fmt.Errorf("expected RV64 freestanding module")
	}
	board, err := readVirtBoard(virtManifest, virtStartup, virtScript)
	if err != nil {
		return nil, err
	}
	startupSource := virtStartup
	if m.HasBoardImport("board_map") || m.HasBoardImport("board_read") || m.HasBoardImport("board_write") {
		startupSource = slices.Concat(startupSource, virtUART)
	}
	if timer != "" {
		board.timer = true
		startupSource = slices.Concat(startupSource, virtTimer)
		m, err = m.WithTimerEvent(timer)
		if err != nil {
			return nil, err
		}
	}
	result, err := LLVM(ctx, m, "build", LLVMOptions{Release: release, rv64Kernel: true})
	if err != nil {
		return nil, err
	}

	script := virtScript
	args := append([]string{"--target=riscv64-none-elf"}, rv64KernelFlags...)
	if metrics {
		if timer == "" || !pages {
			return nil, fmt.Errorf("IRQ metrics require timer and Sv39")
		}
		args = append(args, "-DFAIRY_IRQ_METRICS")
	}
	if pages {
		if timer != "" {
			args = append(args, "-DFAIRY_COMBINED")
		}
		board.pages = true
		startupSource = slices.Concat(startupSource, virtPages)
		script = slices.Concat(script, pageScript)
		args = append(args, "-DFAIRY_SV39")
	}
	return linkKernel(ctx, result.Image, startupSource, script, args, []string{"-m", "elf64lriscv", "-static", "--no-relax"}, board.inspect)
}

func linkKernel(ctx context.Context, object, startupSource, script []byte, args, link []string, inspect func([]byte, string) error) ([]byte, error) {
	cc, err := exec.LookPath("clang")
	if err != nil {
		return nil, err
	}
	ld, err := exec.LookPath("ld.lld")
	if err != nil {
		return nil, err
	}
	if err = inspect(object, "kernel.o"); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "fairyc-kernel-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := func(name string) string { return filepath.Join(dir, name) }
	for name, data := range map[string][]byte{"kernel.o": object, "layout.ld": script, "start.S": startupSource} {
		if err = os.WriteFile(path(name), data, 0600); err != nil {
			return nil, err
		}
	}

	args = append(args, "-c", path("start.S"), "-o", path("start.o"))
	if _, err = runBoundedContext(ctx, commandTimeout, cc, args...); err != nil {
		return nil, err
	}
	startup, err := readArtifact(path("start.o"))
	if err != nil {
		return nil, err
	}
	if err = inspect(startup, "start.o"); err != nil {
		return nil, err
	}
	if _, err = runBoundedContext(ctx, commandTimeout, ld, append(link, "-T", path("layout.ld"), path("start.o"), path("kernel.o"), "-o", path("kernel.elf"))...); err != nil {
		return nil, err
	}
	image, err := readArtifact(path("kernel.elf"))
	if err != nil {
		return nil, err
	}
	if err = inspect(image, "kernel.elf"); err != nil {
		return nil, err
	}
	return image, nil
}

// Accept the reviewed LLVM file attributes only: one riscv vendor, one
// Tag_File with 16-byte stack alignment and the pinned integer ISA.
func virtAttributes(data []byte) bool {
	const arch = "rv64i2p1_m2p0_a2p1_c2p0_zicntr2p0_zicsr2p0_zifencei2p0_zmmul1p0_zaamo1p0_zalrsc1p0_zca1p0"
	const stackTag = "\x04\x10"
	const isaTag = "\x05" + arch + "\x00"
	return len(data) == 20+len(arch) && data[0] == 'A' && binary.LittleEndian.Uint32(data[1:]) == uint32(len(data)-1) &&
		string(data[5:12]) == "riscv\x00\x01" && binary.LittleEndian.Uint32(data[12:]) == uint32(len(data)-11) && (string(data[16:]) == stackTag+isaTag || string(data[16:]) == isaTag+stackTag)
}

func (b virtBoard) inspect(data []byte, name string) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer f.Close()
	kind := elf.ET_REL
	if name == "kernel.elf" {
		kind = elf.ET_EXEC
	}
	// ELF64 e_flags at byte 48: EF_RISCV_RVC only, soft-float ABI.
	if f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Machine != elf.EM_RISCV || f.Type != kind || binary.LittleEndian.Uint32(data[48:]) != 1 {
		return fmt.Errorf("%s: expected RV64 LP64 ELF with compressed instructions", name)
	}
	attr := f.Section(".riscv.attributes")
	if attr == nil || attr.Size > 256 {
		return fmt.Errorf("%s: missing or invalid RISC-V attributes", name)
	}
	a, err := attr.Data()
	if err != nil || !virtAttributes(a) {
		return fmt.Errorf("%s: unexpected RISC-V ISA or stack ABI", name)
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
			if call, ok := virtCalls[s.Name]; name == "kernel.o" && ok && (!call.timer || b.timer) && (!call.pages || b.pages) {
				continue
			}
			if name == "start.o" && b.pages && (s.Name == "__ro_start" || s.Name == "__rw_start") {
				continue
			}
			if name == "start.o" && b.timer && s.Name == "fy_timer_event" {
				continue
			}
			if name == "start.o" && slices.Contains([]string{"main", "__stack_bottom", "__stack_top", "__bss_start", "__bss_end"}, s.Name) {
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
	return b.layout(f, defined)
}

func (b virtBoard) layout(f *elf.File, symbols map[string]uint64) error {
	if f.Entry != b.ImageStart || symbols[b.Entry] != f.Entry {
		return fmt.Errorf("invalid rv64-virt entry")
	}
	var loads []*elf.Prog
	end := b.ImageStart
	for _, p := range f.Progs {
		if p.Type != elf.PT_LOAD {
			if p.Type != elf.PT_LOPROC+3 {
				return fmt.Errorf("unexpected rv64-virt segment %v", p.Type)
			}
			continue
		}
		if p.Align != 4096 || p.Vaddr < end || p.Vaddr >= b.ImageLimit || p.Paddr != p.Vaddr || p.Vaddr%4096 != 0 || p.Memsz == 0 || p.Memsz > b.ImageLimit-p.Vaddr || p.Filesz > p.Memsz {
			return fmt.Errorf("overlapping or invalid rv64-virt load region")
		}
		end = p.Vaddr + p.Memsz
		loads = append(loads, p)
	}
	if len(loads) != 3 || loads[0].Flags != elf.PF_R|elf.PF_X || loads[1].Flags != elf.PF_R || loads[2].Flags != elf.PF_R|elf.PF_W {
		return fmt.Errorf("expected RX, R and RW segments")
	}
	end = b.ImageStart
	seen := map[string]bool{}
	for _, s := range f.Sections {
		if s.Flags&elf.SHF_ALLOC == 0 {
			continue
		}
		i := slices.Index(b.Sections, s.Name)
		if i < 0 || seen[s.Name] || s.Addr < end || s.Addr >= b.ImageLimit || s.Size > b.ImageLimit-s.Addr {
			return fmt.Errorf("unexpected or overlapping section %s", s.Name)
		}
		seen[s.Name] = true
		end = s.Addr + s.Size
		p := loads[min(i, 2)]
		if i < 3 && (s.Type != elf.SHT_PROGBITS || s.Offset < p.Off || s.Offset-p.Off != s.Addr-p.Vaddr || end > p.Vaddr+p.Filesz) {
			return fmt.Errorf("invalid rv64-virt file mapping of %s", s.Name)
		}
		if s.Addr < p.Vaddr || end > p.Vaddr+p.Memsz || (i >= 3) != (s.Type == elf.SHT_NOBITS) || (i == 0) != (s.Flags&elf.SHF_EXECINSTR != 0) || (i >= 2) != (s.Flags&elf.SHF_WRITE != 0) {
			return fmt.Errorf("unexpected rv64-virt placement of %s", s.Name)
		}
	}
	text, bss, stack := f.Section(".text"), f.Section(".bss"), f.Section(".stack")
	if text == nil || !seen[".rodata"] || bss == nil || stack == nil || text.Addr != f.Entry || symbols["main"] < text.Addr || symbols["main"] >= text.Addr+text.Size ||
		bss.Addr != symbols["__bss_start"] || bss.Addr+bss.Size != symbols["__bss_end"] || stack.Size != b.StackBytes || stack.Addr != symbols["__stack_bottom"] || stack.Addr+stack.Size != symbols["__stack_top"] {
		return fmt.Errorf("invalid rv64-virt kernel, BSS or stack symbols")
	}
	return nil
}
