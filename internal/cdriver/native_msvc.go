package cdriver

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/0disoft/fairyc/internal/pecoff"
	"github.com/0disoft/fairyc/internal/target"
)

type windowsNativeToolchain struct{ toolchain WindowsHostToolchain }

// ClassifyWindowsNativeOutcome validates private receipts from low-level probes
// using the same rules as NativeToolchain.Execute.
func ClassifyWindowsNativeOutcome(outcome WindowsHostOutcome) (NativeOutcome, error) {
	return classifyNativeOutcome("Windows workspace", outcome.ExitCode, outcome.Stdout, outcome.Stderr, outcome.TrapControl)
}

func resolveWindowsNative(name string) (result NativeToolchain, err error) {
	defer func() { err = driverError(ErrorToolchain, "resolveWindowsNative", err) }()
	if name != "" {
		return nil, fmt.Errorf("Windows native target does not accept --cc")
	}
	toolchain, err := ResolveWindowsHostMSVC()
	if err != nil {
		return nil, err
	}
	return windowsNativeToolchain{toolchain: toolchain}, nil
}

func (toolchain windowsNativeToolchain) Build(options NativeBuildOptions) (result NativeArtifact, err error) {
	defer func() { err = driverError(ErrorBuild, "Build", err) }()
	if err := options.Control.validate(); err != nil {
		return NativeArtifact{}, err
	}
	var artifact WindowsHostArtifact
	if options.Partitions != nil {
		if (options.Windows == nil && options.Control.Lock == nil) || options.UnitSource != "" {
			return NativeArtifact{}, fmt.Errorf("Windows C partitions require an application and one generated program")
		}
		const headerInclude = "#include \"fy_bootstrap.h\"\n"
		const projectInclude = "#include \"fy_project.h\"\n"
		units := make([]string, len(options.Partitions.Sources))
		for i, unit := range options.Partitions.Sources {
			body, ok := strings.CutPrefix(unit, headerInclude)
			if !ok {
				return NativeArtifact{}, fmt.Errorf("partition %d is missing the generated header", i)
			}
			units[i] = projectInclude + body
		}
		artifact, err = buildWindowsMSVCTargetParts(toolchain.toolchain, options.Profile,
			options.Partitions.Header, projectInclude, units, options.RuntimeSource, commandTimeout, 0, false, false, options.Windows, options.Control)
	} else if options.Windows != nil || options.Control.Lock != nil {
		artifact, err = buildWindowsMSVCTargetParts(toolchain.toolchain, options.Profile, "/* application */\n", "#include \"fy_project.h\"\ntypedef int fy_application_literals_unit;\n",
			[]string{options.UnitSource}, options.RuntimeSource, commandTimeout, 0, false, false, options.Windows, options.Control)
	} else {
		artifact, err = buildWindowsObjectsControlled(toolchain.toolchain, options.Profile, options.UnitSource, options.RuntimeSource,
			openRuntimeObjectStore, openUnitObjectStore, options.OverlapRuntimePreprocessing, options.Control)
	}
	if err != nil {
		return NativeArtifact{}, err
	}
	if _, err := pecoff.InspectExecutableSubsystem(artifact.Bytes, applicationSubsystem(options.Windows)); err != nil {
		return NativeArtifact{}, fmt.Errorf("inspect Windows target PE: %w", err)
	}
	if _, err := pecoff.InspectAMD64UnwindSubsystem(artifact.Bytes, applicationSubsystem(options.Windows)); err != nil {
		return NativeArtifact{}, fmt.Errorf("inspect Windows target unwind data: %w", err)
	}
	if err := options.Control.context().Err(); err != nil {
		return NativeArtifact{}, buildStep("link", "executable", "", err)
	}
	return NativeArtifact{Artifact: Artifact{
		Bytes: artifact.Bytes, RuntimeCache: artifact.RuntimeCache, Profile: artifact.Profile, ConsumerMode: artifact.ConsumerMode,
		Toolchain:      Toolchain{Target: target.X8664WindowsMSVC, Name: "msvc", Version: artifact.Toolchain.Version, Path: artifact.Toolchain.Path},
		PartitionBuild: artifact.PartitionBuild,
	}, TrapControl: options.TrapControl}, nil
}

func (toolchain windowsNativeToolchain) Execute(artifact NativeArtifact, options NativeExecutionOptions) (result NativeOutcome, err error) {
	defer func() { err = driverError(ErrorExecution, "Execute", err) }()
	if err := validateNativeArtifact(artifact, target.X8664WindowsMSVC); err != nil {
		return NativeOutcome{}, err
	}
	if options.Timeout == 0 {
		options.Timeout = commandTimeout
	}
	if options.Input == nil {
		options.Input = strings.NewReader("")
	}
	if options.Timeout <= 0 || options.Timeout > commandTimeout {
		return NativeOutcome{}, fmt.Errorf("MSVC target execution timeout must be greater than zero and at most %s", commandTimeout)
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return NativeOutcome{}, fmt.Errorf("MSVC target execution requires windows/amd64, got %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	for _, argument := range options.Arguments {
		if strings.ContainsRune(argument, '\x00') {
			return NativeOutcome{}, fmt.Errorf("MSVC target execution rejects NUL arguments")
		}
	}
	outcome, err := executeWindowsMSVCArtifactWithOptions(WindowsHostArtifact{
		Bytes: artifact.Bytes, Profile: artifact.Profile, ConsumerMode: artifact.ConsumerMode, TrapControl: artifact.TrapControl,
	}, "MSVC target", options.Input, options.Arguments, options.Timeout, options.WorkingDirectory)
	if err != nil {
		return NativeOutcome{}, err
	}
	return finishNativeOutcome("Windows workspace", outcome.ExitCode, outcome.Stdout, outcome.Stderr, outcome.TrapControl, options)
}
