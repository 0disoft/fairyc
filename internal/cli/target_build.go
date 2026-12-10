package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/cstdlib"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/pecoff"
	"github.com/0disoft/fairyc/internal/target"
)

func runTargetBuild(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	options, err := parseExplicitTargetOptions("build-target", arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	artifact, code := compileWindowsTarget(programSourceSet(options.source, options.additionalSources), options.targetID, options.profile, sourceRoot, stderr)
	if code != ExitSuccess {
		return code
	}
	if err := writeBuildArtifact(sourceRoot, options.output, artifact.Bytes); err != nil {
		return buildFailure(stderr, err)
	}
	if _, err := fmt.Fprintf(
		stdout,
		"built: %s (%s, msvc %s, %s)\n",
		options.output,
		options.targetID,
		artifact.Toolchain.Version,
		artifact.Profile.Name,
	); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func compileWindowsTarget(sources []string, targetID target.ID, profile cdriver.Profile, sourceRoot string, stderr io.Writer) (cdriver.WindowsHostArtifact, int) {
	if targetID != target.X8664WindowsMSVC {
		return cdriver.WindowsHostArtifact{}, invocationError(stderr, fmt.Sprintf("Windows target compilation requires %s", target.X8664WindowsMSVC))
	}
	lowered, code := lowerProgramSources(sources, sourceRoot, stderr, "Windows target C-emission")
	if code != ExitSuccess {
		return cdriver.WindowsHostArtifact{}, code
	}
	return compileWindowsProgram(lowered.program, lowered.entryName, targetID, profile, stderr)
}

func compileWindowsProgram(program mir.Program, entryName string, targetID target.ID, profile cdriver.Profile, stderr io.Writer) (cdriver.WindowsHostArtifact, int) {
	return compileWindowsProgramWithRunReceipt(program, entryName, targetID, profile, false, stderr)
}

func compileWindowsProgramWithRunReceipt(program mir.Program, entryName string, targetID target.ID, profile cdriver.Profile, runReceipt bool, stderr io.Writer) (cdriver.WindowsHostArtifact, int) {
	return compileWindowsProgramPolicy(program, entryName, targetID, profile, runReceipt, false, stderr)
}

func compileWindowsProgramPolicy(program mir.Program, entryName string, targetID target.ID, profile cdriver.Profile, runReceipt, sdkStorage bool, stderr io.Writer) (cdriver.WindowsHostArtifact, int) {
	if targetID != target.X8664WindowsMSVC {
		return cdriver.WindowsHostArtifact{}, invocationError(stderr, fmt.Sprintf("Windows target compilation requires %s", target.X8664WindowsMSVC))
	}
	emit := cbackend.Emit
	if sdkStorage {
		emit = cbackend.EmitStorageTransfers
	}
	unit, err := emit(program, entryName, cbackend.Stage0WindowsMSVCProfile())
	if err != nil {
		var capability cbackend.CapabilityError
		if errors.As(err, &capability) {
			return cdriver.WindowsHostArtifact{}, subsetCapabilityError(stderr, "Windows target C-emission", capability)
		}
		return cdriver.WindowsHostArtifact{}, internalError(stderr)
	}
	if err := validateWindowsTargetUnit(unit); err != nil {
		return cdriver.WindowsHostArtifact{}, subsetCapabilityError(stderr, "Windows target build", err)
	}
	var supportSource string
	if sdkStorage {
		supportSource, err = windowsVectorSupportSource(unit.ForeignSymbols, runReceipt)
	} else if runReceipt {
		supportSource, err = windowsTargetRunSupportSource(unit.ForeignSymbols)
	} else {
		supportSource, err = windowsTargetSupportSource(unit.ForeignSymbols)
	}
	if err != nil {
		return cdriver.WindowsHostArtifact{}, subsetCapabilityError(stderr, "Windows target support linkage", err)
	}
	toolchain, err := cdriver.ResolveWindowsHostMSVC()
	if err != nil {
		return cdriver.WindowsHostArtifact{}, buildFailure(stderr, err)
	}
	artifact, err := cdriver.BuildWindowsMSVCTargetCached(toolchain, profile, unit.Source, supportSource)
	if err != nil {
		return cdriver.WindowsHostArtifact{}, buildFailure(stderr, err)
	}
	artifact.TrapControl = runReceipt
	if _, err := pecoff.InspectExecutable(artifact.Bytes); err != nil {
		return cdriver.WindowsHostArtifact{}, buildFailure(stderr, fmt.Errorf("inspect Windows target PE: %w", err))
	}
	if _, err := pecoff.InspectAMD64Unwind(artifact.Bytes); err != nil {
		return cdriver.WindowsHostArtifact{}, buildFailure(stderr, fmt.Errorf("inspect Windows target unwind data: %w", err))
	}
	return artifact, ExitSuccess
}

func validateWindowsTargetUnit(unit cbackend.Unit) error {
	if unit.Target != string(target.X8664WindowsMSVC) || unit.Dialect != cbackend.DialectC11 || unit.Instrumentation != "" {
		return fmt.Errorf("emitted unit does not use the closed Windows MSVC C11 profile")
	}
	return nil
}

func windowsTargetSupportSource(foreignSymbols []string) (string, error) {
	standardLibrarySource, err := cstdlib.WindowsMSVCSourceForSymbols(foreignSymbols)
	if err != nil {
		return "", err
	}
	return combineProductSupportSource(standardLibrarySource)
}

func windowsTargetRunSupportSource(foreignSymbols []string) (string, error) {
	standardLibrarySource, err := cstdlib.WindowsMSVCSourceForSymbols(foreignSymbols)
	if err != nil {
		return "", err
	}
	return combineWindowsRunSupportSource(standardLibrarySource)
}
