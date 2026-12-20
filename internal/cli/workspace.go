package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func runWorkspaceCheck(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	locked, err := parseOptionalLocked(`experimental command "check-workspace"`, arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	return checkWorkspace(sourceRoot, workspaceCheckOptions{locked: locked}, stdout, stderr)
}

type workspaceCheckOptions struct {
	migration bool
	locked    bool
	cache     bool
	stable    bool
	json      bool
}

func runStableCheck(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	options := workspaceCheckOptions{stable: true, cache: slices.Contains(arguments, "--cache"), json: slices.Contains(arguments, "--json")}
	if options.cache || options.json {
		schema := flagSchema{Command: "check", Flags: []flagDefinition{{Name: "--locked"}, {Name: "--cache"}, {Name: "--json"}}}
		if options.cache {
			schema.Required = []string{"--locked"}
		}
		seen, err := parseCommandFlags(arguments, schema, func(string, string) error { return nil })
		if err != nil {
			return invocationError(stderr, err.Error())
		}
		options.locked = seen["--locked"]
	} else {
		locked, err := parseOptionalLocked(`command "check"`, arguments)
		if err != nil {
			return invocationError(stderr, err.Error())
		}
		options.locked = locked
	}
	return checkWorkspace(sourceRoot, options, stdout, stderr)
}

func checkWorkspace(sourceRoot string, options workspaceCheckOptions, stdout, stderr io.Writer) int {
	workspace, lockState, err := loadWorkspaceWithLock(sourceRoot, options.locked)
	if err != nil {
		if options.json {
			if failed := workspaceSyntaxError(err); failed != nil {
				return writeCheckJSONSyntax(stdout, stderr, sourceRoot, "", failed)
			}
			return writeCheckJSONPackageFailure(stdout, stderr, "", err)
		}
		if options.stable {
			if code, handled := stableWorkspaceLoadFailure(stderr, err); handled {
				return code
			}
		}
		return packageFailure(stderr, err)
	}
	return checkLoadedWorkspace(workspace, lockState, options, stdout, stderr)
}

func checkLoadedWorkspace(workspace workspaceloader.Workspace, lockState string, options workspaceCheckOptions, stdout, stderr io.Writer) int {
	prepared, err := workspacecompiler.Prepare(workspace)
	if err != nil {
		if options.json {
			return writeCheckJSONPackageFailure(stdout, stderr, lockState, err)
		}
		return packageFailure(stderr, err)
	}
	check := workspacecompiler.PreparedWorkspace.Check
	if options.cache {
		check = checkPreparedWorkspaceWithCache
	}
	result, err := check(prepared)
	if err != nil {
		if options.json {
			switch pipelineFailureCode(err) {
			case ExitSourceDiagnostics:
				return writeCheckJSONSyntax(stdout, stderr, workspace.Root, lockState, workspaceSyntaxError(err))
			case ExitPackageFailure:
				return writeCheckJSONPackageFailure(stdout, stderr, lockState, err)
			}
		}
		return pipelineFailure(stderr, err)
	}
	if options.json {
		return writeCheckJSONResult(stdout, stderr, workspace, lockState, prepared.SourceFileCount(), result)
	}
	if len(result.Semantic.Diagnostics) != 0 {
		if err := writeWorkspaceDiagnostics(stderr, workspace, result.Semantic.Diagnostics); err != nil {
			return ExitInternalFailure
		}
		return ExitSourceDiagnostics
	}
	if len(result.Semantic.Unsupported) != 0 {
		if options.migration {
			return reportMigrationIssues(stderr, workspace, result.Semantic.Unsupported)
		}
		writeUnsupported := writeUnsupportedSemantics
		if options.stable {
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
	successLabel := "workspace check ok"
	if options.stable {
		successLabel = "check ok"
	}
	if _, err := fmt.Fprintf(stdout, "%s: %d instance(s), %d source file(s), %d MIR function(s), lock %s\n", successLabel, len(workspace.Graph.Nodes), prepared.SourceFileCount(), len(result.MIR.Functions), lockState); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func stableWorkspaceLoadFailure(stderr io.Writer, err error) (int, bool) {
	loadError := workspaceSyntaxError(err)
	if loadError == nil {
		return 0, false
	}
	if writeErr := writeDiagnostics(stderr, loadError.Path, loadError.Source, loadError.Diagnostics); writeErr != nil {
		return ExitInternalFailure, true
	}
	return ExitSourceDiagnostics, true
}

func workspaceSyntaxError(err error) *workspaceloader.LoadError {
	var loadError *workspaceloader.LoadError
	if errors.As(err, &loadError) && loadError.Reason == workspaceloader.ReasonSourceSyntax && len(loadError.Diagnostics) != 0 {
		return loadError
	}
	return nil
}

func checkWorkspaceMIR(workspace workspaceloader.Workspace, policy workspaceCompilePolicy, subset string, stderr io.Writer) (mir.Program, int) {
	check := workspacecompiler.Check
	if policy.selection != "" {
		check = func(w workspaceloader.Workspace) (compiler.Result, error) {
			return workspacecompiler.CheckForTarget(w, policy.selection)
		}
	} else if policy.reuseCheckedMIR {
		check = func(w workspaceloader.Workspace) (compiler.Result, error) {
			return checkWorkspaceWithCache(w, policy.build)
		}
	}
	checked, pipelineErr := check(workspace)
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
	if policy.onChecked != nil {
		policy.onChecked(checked)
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

type workspaceLockError struct{ error }

func (err workspaceLockError) Unwrap() error { return err.error }

func loadWorkspaceWithLockDigest(sourceRoot string, locked bool, verifiedLock *[sha256.Size]byte) (workspaceloader.Workspace, string, error) {
	lockPath := filepath.Join(sourceRoot, lockfile.FileName)
	if locked {
		var existing lockfile.Document
		var contents []byte
		workspace, err := workspaceloader.LoadWithSDKPin(sourceRoot, func() (*sdkstdlib.Pin, error) {
			var err error
			existing, contents, err = lockfile.Read(lockPath)
			if err != nil {
				return nil, workspaceLockError{fmt.Errorf("locked workspace requires a valid %s: %w", lockfile.FileName, err)}
			}
			pin, err := existing.SDKPin()
			if err != nil {
				return nil, workspaceLockError{err}
			}
			return pin, nil
		})
		if err != nil {
			var loadError *workspaceloader.LoadError
			if errors.As(err, &loadError) && loadError.Reason == workspaceloader.ReasonStandardLibrary {
				err = workspaceLockError{err}
			}
			return workspaceloader.Workspace{}, "", err
		}
		if _, err := sourceLockStatus(existing, nil, workspace); err != nil {
			return workspaceloader.Workspace{}, "", workspaceLockError{err}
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
	if verifiedLock == nil {
		return workspace, "unlocked", nil
	}
	document, err := lockfile.FromWorkspace(workspace)
	if err != nil {
		return workspaceloader.Workspace{}, "", err
	}
	canonical, err := lockfile.Marshal(document)
	if err != nil {
		return workspaceloader.Workspace{}, "", err
	}
	*verifiedLock = sha256.Sum256(canonical)
	return workspace, "unlocked", nil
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
		report := value.SourceReport()
		if report.Code == "E1101" && len(workspace.Packages) > 0 && source.NameFirst(workspace.Packages[0].Manifest.Package.Language) {
			report.Message = strings.Replace(report.Message, "borrow with ref", "borrow with view", 1)
		}
		if _, err := fmt.Fprintf(writer, "%s:%d:%d: %s: %s [bytes %d..%d]\n", safeDisplayText(primary.display), line, column, report.Code, report.Message, report.Span.StartByte, report.Span.EndByte); err != nil {
			return err
		}
		for _, related := range value.Related {
			relatedSource, found := resolve(related.Span)
			if !found {
				return fmt.Errorf("resolve related workspace diagnostic source")
			}
			relatedLine, relatedColumn := relatedSource.index.position(related.Span.StartByte)
			if _, err := fmt.Fprintf(writer, "  %s: %s:%d:%d [bytes %d..%d]\n", related.Role, safeDisplayText(relatedSource.display), relatedLine, relatedColumn, related.Span.StartByte, related.Span.EndByte); err != nil {
				return err
			}
		}
	}
	return nil
}

func packageFailure(stderr io.Writer, err error) int {
	detail := "package workspace failure"
	if err != nil {
		detail += ": " + safeDisplayText(err.Error())
	}
	if _, writeErr := fmt.Fprintf(stderr, "fairyc: %s\n", detail); writeErr != nil {
		return ExitInternalFailure
	}
	return ExitPackageFailure
}
