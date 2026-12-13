package cdriver

import (
	"bytes"
	"context"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/target"
)

// BuildRV64 produces a static Linux guest executable. It never runs it on the host.
func BuildRV64(ctx context.Context, profile Profile, unit, support string) ([]byte, error) {
	if runtime.GOOS != "linux" || (profile != LowProfile && profile != OptimizedProfile) {
		return nil, fmt.Errorf("RV64 cross builds require Linux and an ordinary GCC profile")
	}
	cc, err := exec.LookPath("riscv64-linux-gnu-gcc")
	if err != nil {
		return nil, err
	}
	triple, err := runBoundedContext(ctx, commandTimeout, cc, "-dumpmachine")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(triple) != string(target.RISCV64LinuxGNU) {
		return nil, fmt.Errorf("unexpected RV64 compiler target %q", triple)
	}
	dir, err := os.MkdirTemp("", "fairyc-rv64-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	src, rt, out := filepath.Join(dir, "unit.c"), filepath.Join(dir, "runtime.c"), filepath.Join(dir, "program")
	if err = os.WriteFile(src, []byte(unit), 0600); err != nil {
		return nil, err
	}
	if err = os.WriteFile(rt, []byte(support), 0600); err != nil {
		return nil, err
	}
	args := buildArguments(profile, []string{"-march=rv64gc", "-mabi=lp64d", "-static"}, src, rt, out)
	if err = runNativeGNUCommand(ctx, "RV64 compile/link", commandTimeout, cc, args...); err != nil {
		return nil, buildStep("RV64 compile/link", "unit.c, runtime.c", dir, err)
	}
	data, err := readArtifact(out)
	if err != nil {
		return nil, err
	}
	if err = verifyRV64(data); err != nil {
		return nil, err
	}
	return data, nil
}

func verifyRV64(data []byte) error {
	image, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer image.Close()
	if image.Class != elf.ELFCLASS64 || image.Data != elf.ELFDATA2LSB || image.Type != elf.ET_EXEC || image.Machine != elf.EM_RISCV || len(data) < 64 || binary.LittleEndian.Uint32(data[48:52])&6 != 4 {
		return fmt.Errorf("expected little-endian RISC-V ELF64 executable with double-float ABI")
	}
	entry := false
	for _, p := range image.Progs {
		if p.Type == elf.PT_INTERP {
			return fmt.Errorf("unexpected dynamic loader in RV64 image")
		}
		if p.Type == elf.PT_LOAD && p.Flags&elf.PF_X != 0 && image.Entry >= p.Vaddr && image.Entry-p.Vaddr < p.Filesz {
			entry = true
		}
	}
	if !entry {
		return fmt.Errorf("no executable RV64 entry")
	}
	return nil
}

// RunRV64Test runs only a verified static test guest. QEMU is an emulator,
// not an isolation boundary. The same trust assumptions apply as for --native.
func RunRV64Test(parent context.Context, data []byte, timeout time.Duration) (int, error) {
	if err := verifyRV64(data); err != nil {
		return 0, err
	}
	dir, err := os.MkdirTemp("", "fairyc-qemu-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	guest := filepath.Join(dir, "test")
	if err = os.WriteFile(guest, data, 0700); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "qemu-riscv64", guest)
	configureToolCancellation(cmd)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	var output boundedBuffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err = cmd.Run()
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if output.truncated {
		return 0, fmt.Errorf("QEMU test exceeded output limit")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		return exit.ExitCode(), nil
	}
	return 0, err
}
