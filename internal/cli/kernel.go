package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

func buildKernel(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	schema := flagSchema{Command: "build-kernel", Experimental: true, Flags: []flagDefinition{{Name: "--board", Kind: flagScalar}, {Name: "--release"}, {Name: "--locked"}}, Required: []string{"--board"}}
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
	for _, f := range plan.Program.ForeignFunctions {
		if (f.LinkName != "board_hart" && f.LinkName != "board_dtb") || len(f.ParameterTypes) != 0 || f.ResultType != hir.TypeUSize {
			return buildFailure(stderr, fmt.Errorf("rv64-virt only admits board_hart() and board_dtb() returning usize, got %s", f.LinkName))
		}
	}
	image, err := cdriver.RV64Kernel(ctx, plan.Module, flags["--release"])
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
