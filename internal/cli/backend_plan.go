package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/cstdlibcontract"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
	"io"
)

type backendPlan struct {
	Program    mir.Program
	Projection string
	Module     llvmbackend.Module
	Err        error
}

func planNative(w loweredWorkspace, ws workspaceloader.Workspace, id target.ID, full, check bool, cache llvmbackend.UnitCache, floor int, floors map[string]int) backendPlan {
	p := backendPlan{Program: w.program, Projection: "full"}
	if !full {
		p.Program, p.Projection = reachableSDK(w.program, ws, w.sdkStorage)
	}
	p.Module, p.Err = llvmbackend.GenerateWorkspace(p.Program, w.entryName, id, check, cache, w.sdkStorage, floor, floors, sdkPackage(ws))
	return p
}

func (p backendPlan) fallback() bool {
	var blocked *backend.Incompatible
	return errors.As(p.Err, &blocked)
}

func buildPlan(ctx context.Context, root string, opts map[string]string, out, stderr io.Writer) int {
	for k := range opts {
		switch k {
		case "--plan", "--json", "--locked", "--backend", "--target", "--release", "--cache":
		default:
			return invocationError(stderr, "unsupported plan option "+k)
		}
	}
	requested := opts["--backend"]
	if requested == "" {
		requested = "auto"
	}
	if requested != "auto" && requested != "native" && requested != "c" {
		return invocationError(stderr, "invalid backend")
	}
	id := target.ID(opts["--target"])
	if id == "" {
		id = target.X8664LinuxGNU
	}
	if !backend.Supports(backend.Native, id) || id == target.RISCV64NoneELF && (requested != "native" || opts["--cache"] != "") {
		return invocationError(stderr, "unsupported plan target")
	}
	// Match the explicit C routes in runCodegen before loading a lock
	// that the RV64 C driver cannot accept.
	checkCOptions := func() int {
		switch id {
		case target.RISCV64LinuxGNU:
			if opts["--cache"] != "" || opts["--locked"] != "" {
				return invocationError(stderr, "RV64 cross build accepts only --release")
			}
		case target.AArch64LinuxGNU:
			return invocationError(stderr, "build --backend c does not accept --target aarch64-linux-gnu")
		}
		return ExitSuccess
	}
	if requested == "c" {
		if code := checkCOptions(); code != ExitSuccess {
			return code
		}
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id}
	ws, state, digest, code := loadForLowering(root, opts["--locked"] != "", policy, stderr)
	if code != 0 {
		return code
	}
	w, code := lowerFromSnapshot(ws, state, digest, policy, "build plan", stderr)
	if code != 0 {
		return code
	}
	selected := requested
	reason := ""
	p := backendPlan{Program: w.program, Projection: "full"}
	if requested != "c" {
		selected = "native"
		p = planNative(w, ws, id, false, true, nil, 0, nil)
		if p.Err != nil {
			if requested != "auto" || !p.fallback() {
				return subsetCapabilityError(stderr, "native LLVM", p.Err)
			}
			if code := checkCOptions(); code != ExitSuccess {
				return code
			}
			selected = "c"
			reason = p.Err.Error()
		}
	}
	symbols := p.Module.SDKSymbols
	if selected == "c" {
		profile, ok := workspaceEmissionProfile(id)
		if !ok {
			return invocationError(stderr, "unsupported C target")
		}
		var err error
		symbols, err = cbackend.ApplicationForeignSymbols(ctx, w.program, w.entryName, profile, w.sdkStorage)
		if err != nil {
			return subsetCapabilityError(stderr, "C", err)
		}
		p.Program = w.program
		p.Projection = "full"
	}
	components, err := cstdlibcontract.ComponentsForSymbols(symbols)
	if err != nil {
		return subsetCapabilityError(stderr, selected, err)
	}
	count := 0
	if selected == "native" {
		count = len(p.Program.Functions)
	}
	cacheSupported := id != target.RISCV64NoneELF && !(selected == "c" && id == target.RISCV64LinuxGNU)
	report := map[string]any{"schema": "fairyc.build-plan/v1", "target": id, "requested": requested, "backend": selected, "reason": reason, "projection": p.Projection, "nativeFunctions": count, "runtime": components, "cacheRequested": opts["--cache"] != "", "cacheSupported": cacheSupported}
	// The preview target can differ from the stable build host. Do not
	// discover or run a compiler during planning.
	host, hostErr := cdriver.HostNativeTarget()
	var hint string
	if hostErr == nil {
		support := cdriver.StableBuildPolicy(host, "")
		report["stableHostPolicy"] = support
		hint = fmt.Sprintf(" stableHost=%s compiler=%s sourceLock=%t nativeLock=%t finalImageCache=%t reviewEvidence=%t", host, support.Compiler, support.SourceLock, support.NativeLock, support.FinalImageCache, support.ReviewEvidence)
		if support.Reason != "" {
			hint += fmt.Sprintf(" policyReason=%s suggestion=%q", support.Reason, support.Suggestion)
		}
	}
	if opts["--json"] != "" {
		err = json.NewEncoder(out).Encode(report)
	} else {
		_, err = fmt.Fprintf(out, "backend=%s target=%s projection=%s nativeFunctions=%d runtime=%v cacheSupported=%t reason=%s%s\n", selected, id, p.Projection, count, components, cacheSupported, reason, hint)
	}
	if err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
