package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/target"
)

const (
	experimentalWorkspaceCCommand   = "emit-workspace-c"
	experimentalWorkspaceCXXCommand = "emit-workspace-cxx"
)

type experimentalWorkspaceEmitOptions struct {
	targetID target.ID
	locked   bool
}

func runExperimentalWorkspaceEmit(command string, arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	options, err := parseWorkspaceEmitOptions(command, arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	// Demoting generated C changes command stability, not the existing workspace
	// diagnostic and exit-code classification shared with stable build/run.
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: options.targetID}
	subset, dialect := "workspace C transport", cbackend.DialectC11
	if command == experimentalWorkspaceCXXCommand {
		subset, dialect = "workspace C++23 transport", cbackend.DialectCXX23
	}
	lowered, code := lowerWorkspaceExecutable(
		sourceRoot,
		options.locked,
		policy,
		subset,
		stderr,
	)
	if code != ExitSuccess {
		return code
	}
	profile, ok := workspaceEmissionProfile(options.targetID)
	if !ok {
		return internalError(stderr)
	}
	var unit cbackend.Unit
	switch {
	case dialect == cbackend.DialectCXX23:
		unit, err = cbackend.EmitCXX23(lowered.program, lowered.entryName, profile, lowered.sdkStorage)
	case lowered.sdkStorage:
		unit, err = cbackend.EmitStorageTransfers(lowered.program, lowered.entryName, profile)
	default:
		unit, err = cbackend.Emit(lowered.program, lowered.entryName, profile)
	}
	if err != nil {
		targetSubset := fmt.Sprintf("%s %s", options.targetID, subset)
		var cxxError cbackend.CXX23SubsetError
		if errors.As(err, &cxxError) {
			if span := cxxError.Span; span.Source != "" {
				err = fmt.Errorf("%s:%d-%d: %w", span.Source, span.StartByte, span.EndByte, err)
			}
			return workspaceSubsetCapabilityError(policy, stderr, targetSubset, err)
		}
		var capability cbackend.CapabilityError
		if errors.As(err, &capability) {
			return workspaceSubsetCapabilityError(policy, stderr, targetSubset, capability)
		}
		return internalError(stderr)
	}
	if unit.Target != string(options.targetID) || unit.Dialect != dialect ||
		unit.Instrumentation != "" || unit.Source == "" || !strings.HasSuffix(unit.Source, "\n") {
		return internalError(stderr)
	}
	if _, err := io.WriteString(stdout, unit.Source); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func workspaceEmissionProfile(id target.ID) (cbackend.Profile, bool) {
	switch id {
	case target.X8664LinuxGNU:
		return cbackend.Stage0Profile(), true
	case target.AArch64AppleDarwin:
		return cbackend.AppleSiliconPreviewProfile(), true
	case target.RISCV64LinuxGNU:
		return cbackend.RV64PreviewProfile(), true
	case target.AArch64LinuxGNU:
		return cbackend.ARM64PreviewProfile(), true
	case target.X8664WindowsMSVC:
		return cbackend.Stage0WindowsMSVCProfile(), true
	default:
		return cbackend.Profile{}, false
	}
}

func rejectRemovedStableEmit(stderr io.Writer) int {
	return invocationError(
		stderr,
		`command "emit" is not a stable product command; for compiler debugging use "fairyc experimental emit-workspace-c --target <target-id> [--locked]"`,
	)
}

func parseExperimentalWorkspaceEmitOptions(arguments []string) (experimentalWorkspaceEmitOptions, error) {
	return parseWorkspaceEmitOptions(experimentalWorkspaceCCommand, arguments)
}

func parseWorkspaceEmitOptions(command string, arguments []string) (experimentalWorkspaceEmitOptions, error) {
	options := experimentalWorkspaceEmitOptions{}
	_, err := parseCommandFlags(arguments, flagSchema{Command: command, Experimental: true,
		Flags: []flagDefinition{
			{Name: "--locked", Kind: flagSwitch},
			{Name: "--target", Kind: flagScalar},
		}, Required: []string{"--target"},
		Unknown: func(flag string) error {
			return fmt.Errorf(`experimental command %q does not accept argument %q`, command, flag)
		},
		RequiredError: func(string) error {
			return fmt.Errorf(`experimental command %q requires --target <target-id>`, command)
		},
	}, func(flag, value string) error {
		switch flag {
		case "--locked":
			options.locked = true
		case "--target":
			candidate := target.ID(value)
			if command == experimentalWorkspaceCXXCommand && candidate == target.RISCV64LinuxGNU {
				return fmt.Errorf("RV64 preview supports C11 emission")
			}
			if command == experimentalWorkspaceCXXCommand && (candidate == target.AArch64LinuxGNU || candidate == target.AArch64AppleDarwin) {
				return fmt.Errorf("ARM64 preview supports C11 emission")
			}
			if _, ok := workspaceEmissionProfile(candidate); !ok {
				return fmt.Errorf(`experimental command %q does not know target %q`, command, value)
			}
			options.targetID = candidate
		}
		return nil
	})
	if err != nil {
		return experimentalWorkspaceEmitOptions{}, err
	}
	return options, nil
}
