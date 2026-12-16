package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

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
	if cmd == "inspect" && len(args) >= 2 && args[1] == "--dependencies" {
		return inspectDependencies(args[2:], root, out, stderr)
	}
	opts := map[string]string{}
	var rest []string
	for i := 1; i < len(args); i++ {
		k := args[i]
		if opts[k] != "" {
			return invocationError(stderr, "duplicate "+k)
		}
		switch k {
		case "--dispatch-min", "--lto", "--pgo-use", "--jobs", "--backend", "--target", "--cpu", "--function":
			if i+1 == len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return invocationError(stderr, "missing value for "+k)
			}
			i++
			opts[k] = args[i]
		case "--full", "--explain-cache", "--missed", "--json", "--optimization-report", "--pgo-generate", "--timings", "--cost", "--bounds", "--locked", "--release", "--cache", "--mir", "--ir", "--asm", "--registers", "--allocations", "--vectorization":
			opts[k] = "yes"
		default:
			if cmd == "inspect" && strings.HasSuffix(k, ".fy") && opts["file"] == "" {
				opts["file"] = k
				continue
			}
			rest = append(rest, k)
		}
	}
	lto, use, generate := opts["--lto"], opts["--pgo-use"], opts["--pgo-generate"] != ""
	tuned := lto != "" || use != "" || generate
	crossLTO := opts["--backend"] == "native" && lto != "" && !generate && use == "" && (opts["--target"] == string(target.AArch64LinuxGNU) || opts["--target"] == string(target.RISCV64LinuxGNU))
	if tuned {
		if cmd != "build" || opts["--release"] == "" || opts["--backend"] == "c" || !crossLTO && opts["--target"] != "" && opts["--target"] != string(target.X8664LinuxGNU) || generate && use != "" || lto != "" && lto != "thin" && lto != "full" {
			return invocationError(stderr, "use native Linux release, thin/full LTO, explicit --backend native for cross LTO and x86-64 for PGO")
		}
		if use != "" && !filepath.IsAbs(use) {
			use = filepath.Join(root, use)
		}
	}
	if opts["--full"] != "" && cmd != "inspect" {
		return invocationError(stderr, "--full requires inspect")
	}
	if opts["--json"] != "" && cmd != "inspect" {
		return invocationError(stderr, "--json requires inspect")
	}
	if opts["--missed"] != "" {
		opts["--optimization-report"] = "yes"
	}
	if opts["--optimization-report"] != "" {
		if cmd != "inspect" {
			return invocationError(stderr, "--optimization-report requires inspect")
		}
		for _, key := range []string{"--cost", "--bounds", "--vectorization", "--registers"} {
			opts[key] = "yes"
		}
	}
	var floor int
	if raw := opts["--dispatch-min"]; raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 0 || n > 1<<30 || strconv.Itoa(n) != raw || opts["--backend"] == "c" || opts["--mir"] != "" || opts["--target"] == string(target.RISCV64NoneELF) {
			return invocationError(stderr, "--dispatch-min requires Linux native code and 0..1073741824 bytes")
		}
		floor = n
	}
	var jobs int
	if raw := opts["--jobs"]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 16 || strconv.Itoa(n) != raw || cmd != "build" || opts["--backend"] != "native" || opts["--cache"] == "" {
			return invocationError(stderr, "--jobs requires build --backend native --cache and a value from 1 to 16")
		}
		jobs = n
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
	if opts["--explain-cache"] != "" {
		if cmd != "build" || opts["--cache"] == "" {
			return invocationError(stderr, "--explain-cache requires build --cache")
		}
		opts["--timings"] = "yes"
	}
	if len(rest) > 0 {
		return invocationError(stderr, "unexpected argument "+rest[0])
	}
	mode := cmd
	for _, k := range []string{"--mir", "--ir", "--asm"} {
		if opts[k] != "" {
			if cmd == "inspect" && k == "--asm" {
				continue
			}
			if mode != "emit" {
				return invocationError(stderr, "select exactly one emit format")
			}
			mode = k
		}
	}
	if cmd != "build" && opts["--timings"] != "" || cmd != "inspect" && (opts["--cost"] != "" || opts["--bounds"] != "") || mode == "emit" || opts["--backend"] != "" && (cmd != "build" || opts["--backend"] != "native") || cmd != "inspect" && (opts["--registers"] != "" || opts["--function"] != "" || opts["--allocations"] != "" || opts["--vectorization"] != "") || cmd != "build" && opts["--cache"] != "" {
		return invocationError(stderr, "invalid "+cmd+" options")
	}
	id := target.ID(opts["--target"])
	if id == "" {
		id = target.X8664LinuxGNU
	}
	if id != target.AArch64LinuxGNU && id != target.X8664LinuxGNU && id != target.RISCV64LinuxGNU && id != target.RISCV64NoneELF {
		return invocationError(stderr, "expected aarch64-linux-gnu, x86_64-linux-gnu, riscv64-linux-gnu or riscv64-none-elf")
	}
	cpu := opts["--cpu"]
	if cpu == "rv64gc" && (id == target.RISCV64LinuxGNU || id == target.RISCV64NoneELF) {
		cpu = "baseline"
	}
	if id == target.RISCV64NoneELF && opts["--cache"] != "" || cpu == "native" && opts["--cache"] != "" {
		return invocationError(stderr, "--cache requires a Linux baseline CPU")
	}
	if cpu != "" && cpu != "baseline" && (cpu != "native" || id != target.X8664LinuxGNU) {
		return invocationError(stderr, "expected baseline or host x86-64 native CPU")
	}
	started := time.Now()
	cached := opts["--cache"] != ""
	locked := opts["--locked"] != ""
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id, reuseCheckedMIR: cached, captureBuildInputs: cached}
	workspace, state, digest, code := loadForLowering(root, locked, policy, stderr)
	if code != ExitSuccess {
		return code
	}
	var err error
	config := cdriver.LLVMOptions{LTO: lto, ProfileUse: use, ProfileGenerate: generate, Jobs: jobs, Release: opts["--release"] != "", HostCPU: cpu == "native"}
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

	var result cdriver.LLVMResult
	reason := "disabled"
	if err := config.SnapshotProfile(); err != nil {
		return buildFailure(stderr, err)
	}
	if cached {
		hash := sha256.New()
		fmt.Fprintf(hash, "dispatch-v1 %d\n", floor)
		fmt.Fprintf(hash, "%q %x %t\n", workspace.Root, *digest, locked)
		for _, pkg := range workspace.Packages {
			writePackageIdentity(hash, pkg)
		}
		config.Final, result, reason = cdriver.LookupLLVM(hash.Sum(nil), id, config)
	}
	lookup := time.Since(started)
	var frontend, generation time.Duration
	irReused := 0
	var w loweredWorkspace
	if reason == "hit" {
		pkg, ok := workspace.Package(".")
		if !ok {
			return buildFailure(stderr, fmt.Errorf("missing workspace root"))
		}
		w.rootPackageName = pkg.Manifest.Package.Name
		w.lockState = state
	} else {
		phase := time.Now()
		w, code = lowerFromSnapshot(workspace, state, digest, policy, "verified MIR", stderr)
		if code != ExitSuccess {
			return code
		}
		frontend = time.Since(phase)
		phase = time.Now()
		if mode == "--mir" {
			if err := json.NewEncoder(out).Encode(w.program); err != nil {
				return outputError(stderr)
			}
			return ExitSuccess
		}
		var cache llvmbackend.UnitCache
		if cached {
			if units := config.Final.OpenUnits(); units != nil {
				defer units.Close()
				cache = units
			}
		}
		if opts["--full"] == "" {
			w.program = reachableSDK(w.program, workspace, w.sdkStorage)
		}
		m, err := llvmbackend.GenerateTuned(w.program, w.entryName, id, false, cache, w.sdkStorage, floor)
		irReused = m.Reused
		if err != nil {
			return subsetCapabilityError(stderr, "native LLVM", err)
		}
		if mode == "--ir" {
			if _, err := fmt.Fprint(out, m.IR(m.Units)); err != nil {
				return outputError(stderr)
			}
			return ExitSuccess
		}
		generation = time.Since(phase)
		result, err = cdriver.LLVM(ctx, m, mode, config)
		if err != nil {
			return buildFailure(stderr, err)
		}
	}
	switch mode {
	case "--asm":
		if _, err := out.Write(result.Image); err != nil {
			return outputError(stderr)
		}
	case "inspect":
		var rows []map[string]any
		costs := nativeCosts(w.program)
		plans := map[string]map[string]int{}
		for i := range w.program.Functions {
			fn := &w.program.Functions[i]
			if fn.CPU == "auto" {
				plans[fn.Name] = llvmbackend.TunedThresholds(id, fn, floor)
			}
		}
		lineFor := functionLines(workspace)
		for _, f := range result.Functions {
			if name := opts["--function"]; name != "" && f.Name != name && !strings.HasSuffix(f.Name, "::"+name) {
				continue
			}
			if path := opts["file"]; path != "" && path != f.Source && path != "src/"+f.Source {
				continue
			}
			row := map[string]any{"function": f.Name, "symbol": f.Symbol, "source": f.Source}
			row["functionLine"] = lineFor(costs[f.Name].span)
			machine := opts["--asm"] != "" || opts["--registers"] != ""
			if machine {
				row["target"] = id
				row["release"] = config.Release
				row["cpu"] = "baseline"
				if config.HostCPU {
					row["cpu"] = "native"
				}
				row["specialization"] = costs[f.Name].cpu
				if opts["--asm"] != "" {
					row["assembly"] = nil
					if f.Machine != nil {
						row["assembly"] = f.Machine.Assembly
					}
				}
				if opts["--registers"] != "" {
					row["registers"], row["spillLoads"], row["spillStores"], row["maxVectorRegisterBits"] = nil, nil, nil, nil
					if m := f.Machine; m != nil {
						row["registers"], row["spillLoads"], row["spillStores"], row["maxVectorRegisterBits"] = m.Registers, m.SpillLoads, m.SpillStores, m.MaxVectorRegisterBits
					}
				}
			}
			all := !machine && opts["--allocations"] == "" && opts["--vectorization"] == "" && opts["--bounds"] == "" && opts["--cost"] == ""
			if machine || all || opts["--cost"] != "" {
				row["instructionCount"] = nil
				if f.Machine != nil {
					row["instructionCount"] = f.Machine.Instructions
				}
			}
			if all || opts["--bounds"] != "" {
				row["boundsChecks"] = f.Bounds
				row["provenBoundsChecks"] = f.ProvenBounds
				row["optimizedBoundsTrapSites"] = f.RemainingBounds
			}
			if all || opts["--cost"] != "" {
				if opts["--cost"] != "" {
					row["layoutDependencies"] = f.Layouts
				}
				row["cleanupPaths"] = costs[f.Name].cleanups
				row["directDrops"] = f.DirectDrops
				row["exclusiveLoanArguments"] = f.ProvenLoans
				row["promotedLocals"] = f.Promoted
				row["reusedBorrowLoads"] = f.ReusedLoads
				row["lockFreeAtomicBits"] = []int{32, 64}
				row["foreignCalls"] = costs[f.Name].foreign
			}
			if all || opts["--cost"] != "" {
				row["inlinedCallees"] = f.Inlined
				row["codeBytes"] = f.CodeBytes
				row["blocks"] = f.Blocks
				row["checkedBranches"] = f.CheckedBranches
			}
			if machine || all || opts["--cost"] != "" || opts["--allocations"] != "" {
				row["stackBytes"] = f.StackBytes
				row["irStackSlots"] = f.LocalSlots
				row["heapSites"] = costs[f.Name].heap
			}
			if all || opts["--vectorization"] != "" {
				row["vectorInstructions"] = f.VectorInstructions
				row["vectorizationRemarks"] = f.VectorRemarks
				row["vectorizationDetails"] = f.VectorDetails
			}
			if opts["--optimization-report"] != "" {
				if p := plans[f.Name]; p != nil {
					row["dispatchThresholds"] = p
				}
				events := []map[string]any{}
				add := func(kind, code, reason string, applied bool, count int) {
					if count > 0 && !(applied && opts["--missed"] != "") {
						events = append(events, map[string]any{"optimization": kind, "reasonCode": code, "source": f.Source, "functionLine": row["functionLine"], "reason": reason, "applied": applied, "count": count})
					}
				}
				add("bounds", "bounds.proven", "proven by frontend or native analysis", true, f.ProvenBounds)
				add("bounds", "bounds.unproven", "no static proof before LLVM", false, f.Bounds-f.ProvenBounds)
				for _, r := range f.VectorDetails {
					if r.Kind == "Analysis" {
						continue
					}
					reason := r.Name
					if r.Message != "" {
						reason = r.Message
					}
					add(r.Pass, r.Pass+"."+r.Name, reason, r.Kind == "Passed", 1)
				}
				if opts["--missed"] != "" && len(events) == 0 {
					continue
				}
				row["decisions"] = events
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 && opts["--missed"] != "" {
			rows = []map[string]any{}
		} else if len(rows) == 0 {
			return invocationError(stderr, "no matching native function")
		}
		if err := json.NewEncoder(out).Encode(rows); err != nil {
			return outputError(stderr)
		}
	case "build":
		publication := buildPublicationOptions{Context: ctx}
		path := "build/" + w.rootPackageName
		if id == target.RISCV64LinuxGNU || id == target.AArch64LinuxGNU {
			path = "build/" + string(id) + "/" + w.rootPackageName
		}
		if id == target.RISCV64NoneELF {
			publication.Mode = 0600
			path = "build/" + string(id) + "/" + w.rootPackageName + ".o"
		}
		phase := time.Now()
		if err := publishBuildArtifactWithOptions(root, path, result.Image, true, publication); err != nil {
			return buildFailure(stderr, err)
		}
		if opts["--timings"] != "" {
			report := map[string]any{
				"schema": "fairyc.llvm-build-timings/v1", "target": id, "output": path, "finalCache": reason,
				"finalRecorded": config.Final != nil && config.Final.Recorded, "irReused": irReused, "compiled": result.Compiled, "reused": result.Reused, "cCompiled": result.CCompiled, "links": result.Links,
				"loadAndLookupNs": lookup.Nanoseconds(), "frontendNs": frontend.Nanoseconds(), "generationNs": generation.Nanoseconds(),
				"compileNs": result.CompileNS, "linkNs": result.LinkNS, "publicationNs": time.Since(phase).Nanoseconds(), "totalNs": time.Since(started).Nanoseconds(),
			}
			if c := config.Final; c != nil {
				report["recordReason"] = c.RecordReason
				if c.Revalidated {
					report["finalCache"] = "revalidated"
					report["revalidated"] = true
				}
			}
			if jobs != 0 {
				report["schema"] = "fairyc.llvm-build-timings/v2"
				report["workers"] = result.Workers
				report["cReused"] = result.CReused
				report["cWorkNs"] = result.CWorkNS
				report["irWorkNs"] = result.IRWorkNS
			}
			if err := json.NewEncoder(stderr).Encode(report); err != nil {
				return outputError(stderr)
			}
		}
		if _, err := fmt.Fprintf(out, "built: %s (%s, LLVM, compiled %d, reused %d, lock %s)\n", path, id, result.Compiled, result.Reused, w.lockState); err != nil {
			return outputError(stderr)
		}
	}
	return ExitSuccess
}
