package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/nativesupport"
	"github.com/0disoft/fairyc/internal/target"
)

func buildRV64(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	profile := cdriver.LowProfile
	if len(args) == 1 && args[0] == "--release" {
		profile = cdriver.OptimizedProfile
	} else if len(args) != 0 {
		return invocationError(stderr, "RV64 cross build accepts only --release")
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: target.RISCV64LinuxGNU}
	w, code := lowerWorkspaceExecutable(root, false, policy, "RV64 workspace C11", stderr)
	if code != ExitSuccess {
		return code
	}
	image, code := rv64Image(ctx, w, profile, stderr)
	if code != ExitSuccess {
		return code
	}
	path := "build/" + string(target.RISCV64LinuxGNU) + "/" + w.rootPackageName
	if err := publishBuildArtifactWithOptions(root, path, image, true, buildPublicationOptions{Context: ctx}); err != nil {
		return buildFailure(stderr, err)
	}
	if _, err := fmt.Fprintf(out, "built: %s (RV64GC LP64D, %s, static, unlocked)\n", path, profile.Name); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func rv64Image(ctx context.Context, w loweredWorkspace, profile cdriver.Profile, stderr io.Writer) ([]byte, int) {
	emit := cbackend.EmitContext
	if w.sdkStorage {
		emit = cbackend.EmitStorageTransfersContext
	}
	unit, err := emit(ctx, w.program, w.entryName, cbackend.RV64PreviewProfile())
	if err != nil {
		return nil, workspaceSubsetCapabilityError(workspaceCompilePolicy{stableDiagnostics: true}, stderr, "RV64 workspace C11", err)
	}
	support, err := nativesupport.Source(target.RISCV64LinuxGNU, unit.ForeignSymbols, nativesupport.Options{SDKStorage: w.sdkStorage})
	if err != nil {
		return nil, buildFailure(stderr, err)
	}
	image, err := cdriver.BuildRV64(ctx, profile, unit.Source, support)
	if err != nil {
		return nil, buildFailure(stderr, err)
	}
	return image, ExitSuccess
}

func testRV64(ctx context.Context, program mir.Program, tests []workspaceTest, storage bool, options stableTestOptions, stderr io.Writer) ([]workspaceTestOutcome, int) {
	outcomes := make([]workspaceTestOutcome, 0, len(tests))
	profile := cdriver.LowProfile
	if options.release {
		profile = cdriver.OptimizedProfile
	}
	for _, test := range tests {
		p, entry, err := nativeWorkspaceTestProgram(program, test.entry, storage)
		if err != nil {
			return nil, internalError(stderr)
		}
		image, code := rv64Image(ctx, loweredWorkspace{program: p, entryName: entry, sdkStorage: storage}, profile, stderr)
		if code != ExitSuccess {
			return nil, code
		}
		status, err := cdriver.RunRV64Test(ctx, image, time.Duration(options.timeoutSeconds)*time.Second)
		if err != nil {
			return nil, buildFailure(stderr, fmt.Errorf("%s: %w", test.display, err))
		}
		result := workspaceTestOutcome{display: test.display, source: test.source}
		if status != 0 {
			result.trapCategory = fmt.Sprintf("qemu-riscv64 exit %d", status)
		}
		outcomes = append(outcomes, result)
	}
	return outcomes, ExitSuccess
}
