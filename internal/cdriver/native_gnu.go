package cdriver

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/target"
)

// This file intentionally has no GOOS build constraint: target admission and
// unsupported-host errors must work on every compiler host.
type linuxNativeToolchain struct{ toolchain Toolchain }

func resolveLinuxNative(name string) (result NativeToolchain, err error) {
	defer func() { err = driverError(ErrorToolchain, "resolveLinuxNative", err) }()
	toolchain, err := selectLinuxToolchain(name, func(candidate string) (Toolchain, error) {
		return Resolve(target.X8664LinuxGNU, candidate)
	})
	if err != nil {
		return nil, err
	}
	return linuxNativeToolchain{toolchain: toolchain}, nil
}

func (toolchain linuxNativeToolchain) Build(options NativeBuildOptions) (result NativeArtifact, err error) {
	defer func() { err = driverError(ErrorBuild, "Build", err) }()
	if err := options.Control.validate(); err != nil {
		return NativeArtifact{}, err
	}
	if options.Profile != LowProfile && options.Profile != OptimizedProfile {
		return NativeArtifact{}, fmt.Errorf("unsupported C profile")
	}
	if options.Partitions != nil {
		if options.UnitSource != "" {
			return NativeArtifact{}, fmt.Errorf("ambiguous single-unit and partitioned C inputs")
		}
		artifact, err := buildLinuxPartitionsControlled(toolchain.toolchain, options.Profile, *options.Partitions, options.RuntimeSource, options.Linux, options.Control)
		return NativeArtifact{Artifact: artifact, TrapControl: options.TrapControl}, err
	}
	if options.Linux != nil {
		return NativeArtifact{}, fmt.Errorf("Linux application requires a generated C header and partitions")
	}
	if options.Control.explicitLimits() {
		observeNativeObject(options.Control.context(), "runtime", "ineligible")
		observeNativeObject(options.Control.context(), "unit", "ineligible")
		artifact, err := buildWithControl(toolchain.toolchain, options.Profile, nil, options.UnitSource, options.RuntimeSource, options.Control)
		return NativeArtifact{Artifact: artifact, TrapControl: options.TrapControl}, err
	}
	artifact, err := buildLinuxRuntimeCachedControlled(toolchain.toolchain, options.Profile, options.UnitSource, options.RuntimeSource,
		openRuntimeObjectStore, openUnitObjectStore, options.Control)
	return NativeArtifact{Artifact: artifact, TrapControl: options.TrapControl}, err
}

func (toolchain linuxNativeToolchain) Execute(artifact NativeArtifact, options NativeExecutionOptions) (result NativeOutcome, err error) {
	defer func() { err = driverError(ErrorExecution, "Execute", err) }()
	if err := validateNativeArtifact(artifact, toolchain.toolchain.Target); err != nil {
		return NativeOutcome{}, err
	}
	if options.Timeout == 0 {
		options.Timeout = commandTimeout
	}
	if options.Input == nil {
		options.Input = strings.NewReader("")
	}
	outcome, err := ExecuteLinuxTargetWithOptions(artifact.Artifact, LinuxExecutionOptions{
		Input: options.Input, Arguments: options.Arguments, WorkingDirectory: options.WorkingDirectory, Timeout: options.Timeout,
	})
	if err != nil {
		return NativeOutcome{}, err
	}
	return finishNativeOutcome("Linux workspace", outcome.ExitCode, outcome.Stdout, outcome.Stderr, outcome.TrapControl, options)
}
