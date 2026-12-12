package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/nativesupport"
	"github.com/0disoft/fairyc/internal/target"
)

type nativeCompilation struct {
	artifact  cdriver.NativeArtifact
	toolchain cdriver.NativeToolchain
	target    cdriver.NativeTarget
}

// A plan retains only C inputs and target facts, never frontend/MIR state.
type nativeBuildPlan struct {
	options   cdriver.NativeBuildOptions
	toolchain cdriver.NativeToolchain
	target    cdriver.NativeTarget
}

func compileNativeProgram(program mir.Program, entry string, options workspaceTargetOptions, policy workspaceCompilePolicy, sdkStorage bool, stderr io.Writer) (nativeCompilation, int) {
	plan, code := prepareNativeProgram(program, entry, options, policy, sdkStorage, stderr)
	if code != ExitSuccess {
		return nativeCompilation{}, code
	}
	return plan.compile(stderr)
}

func prepareNativeProgram(program mir.Program, entry string, options workspaceTargetOptions, policy workspaceCompilePolicy, sdkStorage bool, stderr io.Writer) (nativeBuildPlan, int) {
	ctx := options.control.Context
	if ctx == nil {
		ctx = context.Background()
	}
	native, found := cdriver.LookupNativeTarget(options.targetID)
	if !found {
		return nativeBuildPlan{}, invocationError(stderr, fmt.Sprintf("unsupported native target %q", options.targetID))
	}
	profile := cbackend.Profile{Target: options.targetID, Dialect: cbackend.DialectC11, PackageTrapSources: policy.packageTrapSources, DebugSources: policy.debugSources}
	var partitionBytes int
	var privateFunctions []string
	switch {
	case options.windows != nil && len(options.windows.PrivateFunctions) != 0:
		partitionBytes = 512 << 10
		privateFunctions = options.windows.PrivateFunctions
	case options.linux != nil:
		partitionBytes = cbackend.DefaultPartitionBytes
		privateFunctions = options.linux.PrivateFunctions
	case options.control.Lock != nil:
		partitionBytes = cbackend.DefaultPartitionBytes
	}
	incremental := policy.build != nil && options.profile == cdriver.LowProfile && options.targetID == target.X8664LinuxGNU && policy.debugSources == nil && options.linux == nil
	var build cbackend.BuildUnit
	var err error
	if partitionBytes != 0 {
		build, err = cbackend.EmitPrivateApplicationBuild(ctx, program, entry, profile, sdkStorage, partitionBytes, privateFunctions)
	} else if incremental {
		build, err = cbackend.EmitDevelopmentBuild(ctx, program, entry, profile, sdkStorage)
	} else {
		build, err = emitNativeBuildUnitContext(ctx, program, entry, profile, sdkStorage)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nativeBuildPlan{}, buildFailure(stderr, fmt.Errorf("emit C: %w", ctx.Err()))
		}
		var capability cbackend.CapabilityError
		if errors.As(err, &capability) {
			return nativeBuildPlan{}, workspaceSubsetCapabilityError(policy, stderr, native.EmissionLabel+" C-emission", capability)
		}
		if partitionBytes != 0 {
			return nativeBuildPlan{}, buildFailure(stderr, err)
		}
		return nativeBuildPlan{}, internalError(stderr)
	}
	if err := ctx.Err(); err != nil {
		return nativeBuildPlan{}, buildFailure(stderr, fmt.Errorf("emit C: %w", err))
	}
	unit := build.Unit
	if unit.Target != string(options.targetID) || unit.Dialect != cbackend.DialectC11 || unit.Instrumentation != "" {
		return nativeBuildPlan{}, internalError(stderr)
	}
	support, err := nativesupport.Source(options.targetID, unit.ForeignSymbols, nativesupport.Options{ExternalC: options.windows != nil, SDKStorage: sdkStorage, TrapReceipt: policy.runTrapReceipt, CandidateHost: true})
	if err != nil {
		return nativeBuildPlan{}, workspaceSubsetCapabilityError(policy, stderr, native.EmissionLabel+" support linkage", err)
	}
	toolchain, err := cdriver.ResolveNativeToolchain(options.targetID, options.compilerName)
	if err != nil {
		return nativeBuildPlan{}, buildFailure(stderr, err)
	}
	buildOptions := nativeBuildOptions(build, options.profile, support, policy.runTrapReceipt)
	if buildOptions.Partitions != nil {
		buildOptions.Partitions.SourceDebug = policy.debugSources != nil
		buildOptions.Partitions.Incremental = incremental
	}
	buildOptions.Control = options.control
	buildOptions.Windows = options.windows
	buildOptions.Linux = options.linux
	buildOptions.OverlapRuntimePreprocessing = policy.overlapRuntimePreprocessing
	return nativeBuildPlan{options: buildOptions, toolchain: toolchain, target: native}, ExitSuccess
}

func (plan nativeBuildPlan) compile(stderr io.Writer) (nativeCompilation, int) {
	compiled, err := plan.build()
	if err != nil {
		return nativeCompilation{}, buildFailure(stderr, err)
	}
	return compiled, ExitSuccess
}

func (plan nativeBuildPlan) build() (nativeCompilation, error) {
	artifact, err := plan.toolchain.Build(plan.options)
	if err != nil {
		return nativeCompilation{}, err
	}
	return nativeCompilation{artifact: artifact, toolchain: plan.toolchain, target: plan.target}, nil
}

func emitNativeBuildUnit(program mir.Program, entry string, profile cbackend.Profile, sdkStorage bool) (cbackend.BuildUnit, error) {
	return emitNativeBuildUnitContext(context.Background(), program, entry, profile, sdkStorage)
}

func emitNativeBuildUnitContext(ctx context.Context, program mir.Program, entry string, profile cbackend.Profile, sdkStorage bool) (cbackend.BuildUnit, error) {
	if profile.Target == target.X8664LinuxGNU || profile.Target == target.AArch64LinuxGNU {
		return cbackend.EmitBuildContext(ctx, program, entry, profile, sdkStorage, cbackend.DefaultPartitionBytes)
	}
	emit := cbackend.EmitContext
	if sdkStorage {
		emit = cbackend.EmitStorageTransfersContext
	}
	unit, err := emit(ctx, program, entry, profile)
	return cbackend.BuildUnit{Unit: unit}, err
}

func nativeBuildOptions(build cbackend.BuildUnit, profile cdriver.Profile, support string, trap bool) cdriver.NativeBuildOptions {
	options := cdriver.NativeBuildOptions{Profile: profile, UnitSource: build.Unit.Source, RuntimeSource: support, TrapControl: trap}
	if build.Header != "" {
		options.Partitions = &cdriver.CPartitions{Header: build.Header, Sources: build.Sources}
	}
	return options
}
