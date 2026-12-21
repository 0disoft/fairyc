package cli

import (
	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/cstdlib"
	"github.com/0disoft/fairyc/internal/target"
	"io"
)

type nativePlan struct {
	mode           string
	id             target.ID
	config         cdriver.LLVMOptions
	policy         workspaceCompilePolicy
	cached, locked bool
}

func resolveNativePlan(cmd string, opts map[string]string, rest []string, stderr io.Writer, lto, use string, generate bool, jobs int) (nativePlan, int) {
	if opts["--explain-cache"] != "" {
		if cmd != "build" || opts["--cache"] == "" {
			return nativePlan{}, invocationError(stderr, "--explain-cache requires build --cache")
		}
		opts["--timings"] = "yes"
	}
	if len(rest) > 0 {
		return nativePlan{}, invocationError(stderr, "unexpected argument "+rest[0])
	}
	mode := cmd
	for _, k := range []string{"--mir", "--ir", "--asm"} {
		if opts[k] != "" {
			if cmd == "inspect" && k == "--asm" {
				continue
			}
			if mode != "emit" {
				return nativePlan{}, invocationError(stderr, "select exactly one emit format")
			}
			mode = k
		}
	}
	if cmd != "build" && opts["--timings"] != "" || cmd != "inspect" && (opts["--cost"] != "" || opts["--bounds"] != "") || mode == "emit" || opts["--backend"] != "" && (cmd != "build" || opts["--backend"] != "native") || cmd != "inspect" && (opts["--registers"] != "" || opts["--function"] != "" || opts["--allocations"] != "" || opts["--vectorization"] != "") || cmd != "build" && opts["--cache"] != "" {
		return nativePlan{}, invocationError(stderr, "invalid "+cmd+" options")
	}
	id := target.ID(opts["--target"])
	if id == "" {
		id = target.X8664LinuxGNU
	}
	if !backend.Supports(backend.Native, id) {
		return nativePlan{}, invocationError(stderr, "expected aarch64-linux-gnu, x86_64-linux-gnu, riscv64-linux-gnu, riscv64-none-elf or x86_64-none-elf")
	}
	cpu := opts["--cpu"]
	if cpu == "rv64gc" && (id == target.RISCV64LinuxGNU || id == target.RISCV64NoneELF) {
		cpu = "baseline"
	}
	if target.Freestanding(id) && opts["--cache"] != "" || cpu == "native" && opts["--cache"] != "" {
		return nativePlan{}, invocationError(stderr, "--cache requires a Linux baseline CPU")
	}
	if cpu != "" && cpu != "baseline" && (cpu != "native" || id != target.X8664LinuxGNU) {
		return nativePlan{}, invocationError(stderr, "expected baseline or host x86-64 native CPU")
	}

	cached := opts["--cache"] != ""
	locked := opts["--locked"] != ""
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id, reuseCheckedMIR: cached, captureBuildInputs: cached}
	config := cdriver.LLVMOptions{SDKSource: cstdlib.SourceForSymbols, LTO: lto, ProfileUse: use, ProfileGenerate: generate, Jobs: jobs, Release: opts["--release"] != "", HostCPU: cpu == "native"}
	return nativePlan{mode, id, config, policy, cached, locked}, ExitSuccess
}
