package cli

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func runWorkspaceCheck(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	locked, err := parseOptionalLocked(`experimental command "check-workspace"`, arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	return checkWorkspace(sourceRoot, locked, false, "workspace check ok", workspacecompiler.Check, stdout, stderr)
}

func runStableCheck(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	if slices.Contains(arguments, "--cache") {
		seen, err := parseCommandFlags(arguments, flagSchema{
			Command: "check", Flags: []flagDefinition{{Name: "--locked"}, {Name: "--cache"}},
			Required: []string{"--locked"},
		}, func(string, string) error { return nil })
		if err != nil {
			return invocationError(stderr, err.Error())
		}
		return checkWorkspace(sourceRoot, seen["--locked"], true, "check ok", checkWorkspaceWithCache, stdout, stderr)
	}
	locked, err := parseOptionalLocked(`command "check"`, arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	return checkWorkspace(sourceRoot, locked, true, "check ok", workspacecompiler.Check, stdout, stderr)
}

func checkWorkspace(sourceRoot string, locked, stable bool, successLabel string, check func(workspaceloader.Workspace) (compiler.Result, error), stdout, stderr io.Writer) int {
	workspace, lockState, err := loadWorkspaceWithLock(sourceRoot, locked)
	if err != nil {
		if stable {
			if code, handled := stableWorkspaceLoadFailure(stderr, err); handled {
				return code
			}
		}
		return packageFailure(stderr, err)
	}
	input, err := workspace.SemanticInput()
	if err != nil {
		return packageFailure(stderr, err)
	}
	result, err := check(workspace)
	if err != nil {
		return pipelineFailure(stderr, err)
	}
	if len(result.Semantic.Diagnostics) != 0 {
		if err := writeWorkspaceDiagnostics(stderr, workspace, result.Semantic.Diagnostics); err != nil {
			return ExitInternalFailure
		}
		return ExitSourceDiagnostics
	}
	if len(result.Semantic.Unsupported) != 0 {
		writeUnsupported := writeUnsupportedSemantics
		if stable {
			writeUnsupported = writeStableUnsupportedSemantics
		}
		if err := writeUnsupported(stderr, result.Semantic.Unsupported); err != nil {
			return ExitInternalFailure
		}
		return ExitSourceDiagnostics
	}
	if !result.Verified {
		return internalError(stderr)
	}
	if _, err := fmt.Fprintf(stdout, "%s: %d instance(s), %d source file(s), %d MIR function(s), lock %s\n", successLabel, len(workspace.Graph.Nodes), len(input.Files), len(result.MIR.Functions), lockState); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func stableWorkspaceLoadFailure(stderr io.Writer, err error) (int, bool) {
	var loadError *workspaceloader.LoadError
	if !errors.As(err, &loadError) || loadError.Reason != workspaceloader.ReasonSourceSyntax || len(loadError.Diagnostics) == 0 {
		return 0, false
	}
	if writeErr := writeDiagnostics(stderr, loadError.Path, loadError.Source, loadError.Diagnostics); writeErr != nil {
		return ExitInternalFailure, true
	}
	return ExitSourceDiagnostics, true
}

func checkWorkspaceMIR(workspace workspaceloader.Workspace, policy workspaceCompilePolicy, subset string, stderr io.Writer) (mir.Program, int) {
	checked, pipelineErr := workspacecompiler.Check(workspace)
	if len(checked.Semantic.Diagnostics) != 0 {
		if err := writeWorkspaceDiagnostics(stderr, workspace, checked.Semantic.Diagnostics); err != nil {
			return mir.Program{}, ExitInternalFailure
		}
		return mir.Program{}, ExitSourceDiagnostics
	}
	if len(checked.Semantic.Unsupported) != 0 {
		writeUnsupported := writeUnsupportedSemantics
		if policy.stableDiagnostics {
			writeUnsupported = writeStableUnsupportedSemantics
		}
		if err := writeUnsupported(stderr, checked.Semantic.Unsupported); err != nil {
			return mir.Program{}, ExitInternalFailure
		}
		return mir.Program{}, ExitSourceDiagnostics
	}
	if pipelineErr != nil {
		var failure *compiler.Error
		if errors.As(pipelineErr, &failure) && failure.Stage == compiler.StageMIRLower {
			return mir.Program{}, workspaceSubsetCapabilityError(policy, stderr, subset, failure.Cause)
		}
		return mir.Program{}, pipelineFailure(stderr, pipelineErr)
	}
	if !checked.Verified {
		return mir.Program{}, internalError(stderr)
	}
	return checked.MIR, ExitSuccess
}

func parseOptionalLocked(command string, arguments []string) (bool, error) {
	switch {
	case len(arguments) == 0:
		return false, nil
	case len(arguments) == 1 && arguments[0] == "--locked":
		return true, nil
	default:
		return false, fmt.Errorf("%s accepts only optional --locked", command)
	}
}

func loadWorkspaceWithLock(sourceRoot string, locked bool) (workspaceloader.Workspace, string, error) {
	return loadWorkspaceWithLockDigest(sourceRoot, locked, nil)
}

func loadWorkspaceWithLockDigest(sourceRoot string, locked bool, verifiedLock *[sha256.Size]byte) (workspaceloader.Workspace, string, error) {
	lockPath := filepath.Join(sourceRoot, lockfile.FileName)
	if locked {
		var existing lockfile.Document
		var contents []byte
		workspace, err := workspaceloader.LoadWithSDKPin(sourceRoot, func() (*sdkstdlib.Pin, error) {
			var err error
			existing, contents, err = lockfile.Read(lockPath)
			if err != nil {
				return nil, fmt.Errorf("locked workspace requires a valid %s: %w", lockfile.FileName, err)
			}
			return existing.SDKPin()
		})
		if err != nil {
			return workspaceloader.Workspace{}, "", err
		}
		if err := lockfile.MatchesWorkspace(existing, workspace); err != nil {
			return workspaceloader.Workspace{}, "", err
		}
		if verifiedLock != nil {
			*verifiedLock = sha256.Sum256(contents)
		}
		return workspace, "verified", nil
	}

	workspace, err := workspaceloader.Load(sourceRoot)
	if err != nil {
		return workspaceloader.Workspace{}, "", err
	}
	document, err := lockfile.FromWorkspace(workspace)
	if err != nil {
		return workspaceloader.Workspace{}, "", err
	}
	canonical, err := lockfile.Marshal(document)
	if err != nil {
		return workspaceloader.Workspace{}, "", err
	}
	_, existingBytes, readErr := lockfile.Read(lockPath)
	if readErr == nil && bytes.Equal(existingBytes, canonical) {
		return workspace, "unchanged", nil
	}
	if err := lockfile.WriteAtomic(lockPath, canonical); err != nil {
		return workspaceloader.Workspace{}, "", err
	}
	return workspace, "updated", nil
}

func writeWorkspaceDiagnostics(writer io.Writer, workspace workspaceloader.Workspace, diagnostics []semantic.Diagnostic) error {
	type sourceKey struct {
		packageID hir.PackageID
		path      string
	}
	type sourcePositions struct {
		display string
		index   diagnosticPositionIndex
	}
	sources := make(map[sourceKey]*sourcePositions)
	resolve := func(span hir.Span) (*sourcePositions, bool) {
		key := sourceKey{span.Package, span.Source}
		if positions := sources[key]; positions != nil {
			return positions, true
		}
		display, contents, found := workspace.DiagnosticSource(span.Package, span.Source)
		if !found {
			return nil, false
		}
		positions := &sourcePositions{display: display, index: diagnosticPositionIndex{source: contents}}
		sources[key] = positions
		return positions, true
	}
	for _, value := range diagnostics {
		primary, found := resolve(value.Primary)
		if !found {
			return fmt.Errorf("resolve workspace diagnostic source")
		}
		line, column := primary.index.position(value.Primary.StartByte)
		if _, err := fmt.Fprintf(writer, "%s:%d:%d: %s: %s [bytes %d..%d]\n", safeDisplayPath(primary.display), line, column, value.Code, semanticDiagnosticMessage(value), value.Primary.StartByte, value.Primary.EndByte); err != nil {
			return err
		}
		for _, related := range value.Related {
			relatedSource, found := resolve(related.Span)
			if !found {
				return fmt.Errorf("resolve related workspace diagnostic source")
			}
			relatedLine, relatedColumn := relatedSource.index.position(related.Span.StartByte)
			if _, err := fmt.Fprintf(writer, "  %s: %s:%d:%d [bytes %d..%d]\n", related.Role, safeDisplayPath(relatedSource.display), relatedLine, relatedColumn, related.Span.StartByte, related.Span.EndByte); err != nil {
				return err
			}
		}
	}
	return nil
}

func packageFailure(stderr io.Writer, err error) int {
	detail := "package workspace failure"
	if err != nil {
		detail += ": " + err.Error()
	}
	if _, writeErr := fmt.Fprintf(stderr, "fairyc: %s\n", detail); writeErr != nil {
		return ExitInternalFailure
	}
	return ExitPackageFailure
}
