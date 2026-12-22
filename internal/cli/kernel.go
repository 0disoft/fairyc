package cli

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

func buildKernel(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	schema := flagSchema{Command: "build-kernel", Experimental: true, Flags: []flagDefinition{{Name: "--board", Kind: flagScalar}, {Name: "--timer-irq"}, {Name: "--release"}, {Name: "--locked"}}, Required: []string{"--board"}}
	flags, err := parseCommandFlags(args, schema, func(name, value string) error {
		if name == "--board" && value != "rv64-virt" {
			return fmt.Errorf("expected --board rv64-virt")
		}
		return nil
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	const id = target.RISCV64NoneELF
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id}
	ws, state, digest, code := loadForLowering(root, flags["--locked"], policy, stderr)
	if code != ExitSuccess {
		return code
	}
	if ws.Packages[0].Manifest.Package.Language != source.LanguageV4 {
		return invocationError(stderr, "rv64-virt requires fairyc-language/24")
	}
	w, code := lowerFromSnapshot(ws, state, digest, policy, "verified MIR", stderr)
	if code != ExitSuccess {
		return code
	}
	plan := planNative(w, ws, id, false, false, nil, 0, nil)
	if plan.Err != nil {
		return subsetCapabilityError(stderr, "rv64-virt", plan.Err)
	}
	timer := ""
	if flags["--timer-irq"] {
		pkg, err := ws.RootPackageID()
		if err != nil {
			return buildFailure(stderr, err)
		}
		timer = hir.QualifiedModulePath(pkg, "main::timer_event")
		if err := checkTimerEvent(plan.Program, timer); err != nil {
			return buildFailure(stderr, err)
		}
	}
	for _, f := range plan.Program.ForeignFunctions {
		if !cdriver.VirtImport(f, timer != "") {
			return buildFailure(stderr, fmt.Errorf("rv64-virt only admits registered board signatures, got %s", f.LinkName))
		}
	}
	image, err := cdriver.RV64Kernel(ctx, plan.Module, flags["--release"], timer)
	if err != nil {
		return buildFailure(stderr, err)
	}
	path := "build/rv64-virt/" + w.rootPackageName + ".elf"
	if err := publishBuildArtifactWithOptions(root, path, image, true, buildPublicationOptions{Context: ctx, Mode: 0600}); err != nil {
		return buildFailure(stderr, err)
	}
	if _, err := fmt.Fprintf(out, "built: %s (rv64-virt, LP64, OpenSBI S-mode)\n", path); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func checkTimerEvent(p mir.Program, name string) error {
	for _, fn := range p.Functions {
		if fn.Name != name {
			continue
		}
		if fn.Execution != "kernel.irq" || !slices.Equal(fn.ParameterTypes, []hir.Type{hir.MutableBorrow(hir.TypeUsizeSlice), hir.TypeUSize}) || fn.ResultType != hir.TypeI32 {
			return fmt.Errorf("expected kernel.irq timer_event(edit []usize, usize) -> i32, got %s %v -> %s", fn.Execution, fn.ParameterTypes, fn.ResultType)
		}
		for _, r := range mir.ExecutionReports(p) {
			if r.Function == name && r.Forbidden != "" {
				return fmt.Errorf("%s", r.Message())
			}
		}
		return nil
	}
	return fmt.Errorf("--timer-irq requires main::timer_event")
}
