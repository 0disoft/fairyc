package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/target"
)

func runCodegen(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	if len(args) == 2 && isHelp(args[1]) {
		return writeHelp(out, stderr)
	}
	cmd := args[0]
	opts := map[string]string{}
	var rest []string
	for i := 1; i < len(args); i++ {
		k := args[i]
		if opts[k] != "" {
			return invocationError(stderr, "duplicate "+k)
		}
		switch k {
		case "--backend", "--target", "--cpu", "--function":
			if i+1 == len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return invocationError(stderr, "missing value for "+k)
			}
			i++
			opts[k] = args[i]
		case "--locked", "--release", "--cache", "--mir", "--ir", "--asm", "--allocations", "--vectorization":
			opts[k] = "yes"
		default:
			if cmd == "inspect" && strings.HasSuffix(k, ".fy") && opts["file"] == "" {
				opts["file"] = k
				continue
			}
			rest = append(rest, k)
		}
	}
	if cmd == "build" && opts["--backend"] == "c" {
		var pass []string
		for i := 1; i < len(args); i++ {
			if args[i] == "--backend" {
				i++
				continue
			}
			pass = append(pass, args[i])
		}
		if opts["--target"] == string(target.X8664LinuxGNU) {
			for i, k := range pass {
				if k == "--target" {
					pass = append(pass[:i], pass[i+2:]...)
					break
				}
			}
		}
		if opts["--target"] == string(target.RISCV64LinuxGNU) {
			for i, k := range pass {
				if k == "--target" {
					return buildRV64(ctx, append(pass[:i], pass[i+2:]...), root, out, stderr)
				}
			}
		}
		_, code := runStableBuild(ctx, pass, root, out, stderr)
		return code
	}
	if len(rest) > 0 {
		return invocationError(stderr, "unexpected argument "+rest[0])
	}
	mode := cmd
	for _, k := range []string{"--mir", "--ir", "--asm"} {
		if opts[k] != "" {
			if mode != "emit" {
				return invocationError(stderr, "select exactly one emit format")
			}
			mode = k
		}
	}
	if mode == "emit" || opts["--backend"] != "" && (cmd != "build" || opts["--backend"] != "native") || cmd != "inspect" && (opts["--function"] != "" || opts["--allocations"] != "" || opts["--vectorization"] != "") || cmd != "build" && opts["--cache"] != "" {
		return invocationError(stderr, "invalid "+cmd+" options")
	}
	id := target.ID(opts["--target"])
	if id == "" {
		id = target.X8664LinuxGNU
	}
	if id != target.X8664LinuxGNU && id != target.RISCV64LinuxGNU && id != target.RISCV64NoneELF {
		return invocationError(stderr, "expected x86_64-linux-gnu, riscv64-linux-gnu or riscv64-none-elf")
	}
	cpu := opts["--cpu"]
	if cpu == "rv64gc" && id != target.X8664LinuxGNU {
		cpu = "baseline"
	}
	if id == target.RISCV64NoneELF && opts["--cache"] != "" || cpu == "native" && opts["--cache"] != "" {
		return invocationError(stderr, "--cache requires a Linux baseline CPU")
	}
	if cpu != "" && cpu != "baseline" && (cpu != "native" || id != target.X8664LinuxGNU) {
		return invocationError(stderr, "expected baseline or host x86-64 native CPU")
	}
	w, code := lowerWorkspaceExecutable(root, opts["--locked"] != "", workspaceCompilePolicy{stableDiagnostics: true, selection: id}, "verified MIR", stderr)
	if code != ExitSuccess {
		return code
	}
	if mode == "--mir" {
		if err := json.NewEncoder(out).Encode(w.program); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	m, err := llvmbackend.Generate(w.program, w.entryName, id)
	if err != nil {
		return subsetCapabilityError(stderr, "native LLVM", err)
	}
	if mode == "--ir" {
		if _, err := fmt.Fprint(out, m.IR(m.Units)); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	config := cdriver.LLVMOptions{Release: opts["--release"] != "", HostCPU: cpu == "native"}
	if mode == "build" && id != target.RISCV64NoneELF {
		config.Project, err = linuxbuild.Load(root)
		if err != nil {
			return buildFailure(stderr, err)
		}
	}
	if opts["--cache"] != "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return buildFailure(stderr, err)
		}
		config.CacheDir = filepath.Join(dir, "fairyc", "llvm-v1")
	}
	result, err := cdriver.LLVM(ctx, m, mode, config)
	if err != nil {
		return buildFailure(stderr, err)
	}
	switch mode {
	case "--asm":
		if _, err := out.Write(result.Image); err != nil {
			return outputError(stderr)
		}
	case "inspect":
		var rows []map[string]any
		for _, f := range result.Functions {
			if name := opts["--function"]; name != "" && f.Name != name && !strings.HasSuffix(f.Name, "::"+name) {
				continue
			}
			if path := opts["file"]; path != "" && path != f.Source && path != "src/"+f.Source {
				continue
			}
			row := map[string]any{"function": f.Name, "symbol": f.Symbol, "source": f.Source}
			all := opts["--allocations"] == "" && opts["--vectorization"] == ""
			if all {
				row["inlinedCallees"] = f.Inlined
				row["codeBytes"] = f.CodeBytes
				row["blocks"] = f.Blocks
				row["checkedBranches"] = f.CheckedBranches
			}
			if all || opts["--allocations"] != "" {
				row["stackBytes"] = f.StackBytes
				row["irStackSlots"] = f.LocalSlots
				row["heapSites"] = 0
			}
			if all || opts["--vectorization"] != "" {
				row["vectorInstructions"] = f.VectorInstructions
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			return invocationError(stderr, "no matching native function")
		}
		if err := json.NewEncoder(out).Encode(rows); err != nil {
			return outputError(stderr)
		}
	case "build":
		publication := buildPublicationOptions{Context: ctx}
		path := "build/" + w.rootPackageName
		if id == target.RISCV64LinuxGNU {
			path = "build/" + string(id) + "/" + w.rootPackageName
		}
		if id == target.RISCV64NoneELF {
			publication.Mode = 0600
			path = "build/" + string(id) + "/" + w.rootPackageName + ".o"
		}
		if err := publishBuildArtifactWithOptions(root, path, result.Image, true, publication); err != nil {
			return buildFailure(stderr, err)
		}
		if _, err := fmt.Fprintf(out, "built: %s (%s, LLVM, compiled %d, reused %d, lock %s)\n", path, id, result.Compiled, result.Reused, w.lockState); err != nil {
			return outputError(stderr)
		}
	}
	return ExitSuccess
}
