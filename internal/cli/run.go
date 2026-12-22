// Package cli owns the Stage 0 command-line boundary.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/clihelp"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

const (
	ExitSuccess              = 0
	ExitFormattingDifference = 1
	ExitInvalidInvocation    = 2
	ExitSourceDiagnostics    = 3
	ExitInternalFailure      = 4
	ExitProgramTrap          = 5
	ExitBuildFailure         = 6
	ExitPackageFailure       = 7
	maxExplicitInputFiles    = 64
)

var usage = clihelp.GoUsage()

// Run executes one bounded command with an already-closed input stream. Commands that explicitly
// own stdin should use RunWithInput.
func Run(args []string, sourceRoot string, stdout, stderr io.Writer) int {
	return RunWithInput(args, sourceRoot, strings.NewReader(""), stdout, stderr)
}

// RunWithInput executes one bounded command without reading global process arguments or exiting
// the process. Only commands whose contract explicitly owns stdin consume it.
func RunWithInput(args []string, sourceRoot string, stdin io.Reader, stdout, stderr io.Writer) int {
	return RunWithContext(context.Background(), args, sourceRoot, stdin, stdout, stderr)
}

// RunWithContext supplies caller cancellation to native builds, Atlas edits, package transfers and project creation.
func RunWithContext(ctx context.Context, args []string, sourceRoot string, stdin io.Reader, stdout, stderr io.Writer) int {
	if stdin == nil || stdout == nil || stderr == nil {
		return ExitInternalFailure
	}
	if len(args) == 1 && isHelp(args[0]) {
		return writeHelp(stdout, stderr)
	}
	if len(args) == 0 {
		return invocationError(stderr, "a command is required")
	}
	if reason := targetRestriction(args); reason != "" {
		return invocationError(stderr, reason)
	}
	if slices.Equal(args, []string{"effects", "--json"}) || slices.Equal(args, []string{"effects", "--json", "--trace"}) {
		return executionReport(ctx, sourceRoot, stdout, stderr, len(args) == 3)
	}
	if args[0] == "language" || args[0] == "examples" {
		return languageReference(args, stdout, stderr)
	}
	if args[0] == "capabilities" || args[0] == "fix" {
		return runAssistance(ctx, args, sourceRoot, stdout, stderr)
	}
	if args[0] == "--version" {
		if len(args) != 1 {
			return invocationError(stderr, "--version does not accept arguments")
		}
		return runVersion(stdout, stderr)
	}
	if args[0] == "--release-version" {
		if len(args) != 1 {
			return invocationError(stderr, "--release-version does not accept arguments")
		}
		return runReleaseVersion(stdout, stderr)
	}
	if args[0] == "ownership-diff" || args[0] == "ffi-wrap" || args[0] == "ffi-check" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		if args[0] == "ffi-check" {
			return runFFICheck(ctx, args[1:], sourceRoot, stdout, stderr)
		}
		if args[0] == "ffi-wrap" {
			return runFFIWrap(ctx, args[1:], sourceRoot, stdout, stderr)
		}
		return runOwnershipDiff(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "package-bundle" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runPackageBundle(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "lock" || args[0] == "prepare" || args[0] == "migrate" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		if args[0] == "prepare" {
			return runPrepare(ctx, args[1:], sourceRoot, stdout, stderr)
		}
		if args[0] == "lock" {
			return runLock(ctx, args[1:], sourceRoot, stdout, stderr)
		}
		if len(args) >= 7 && slices.Equal(args[:5], []string{"migrate", "--from", "3", "--to", "4"}) {
			if len(args) == 7 && args[5] == "--plan-effects" && args[6] == "--json" {
				return migrateLanguage(ctx, sourceRoot, false, 3, stdout, stderr, nil, &effectMigration{})
			}
			if len(args) == 8 && args[5] == "--write" && args[6] == "--accept-effects" {
				return migrateLanguage(ctx, sourceRoot, true, 3, stdout, stderr, nil, &effectMigration{accepted: args[7]})
			}
		}
		chainArgs := []string{"migrate", "--from", "1", "--to", "4", "--check", "--json"}
		if slices.Equal(args, chainArgs) || len(args) == 8 && slices.Equal(args[:7], chainArgs) && args[7] == "--trace" {
			return migrationChainJSON(ctx, sourceRoot, stdout, stderr, len(args) == 8)
		}
		if (len(args) == 6 || len(args) == 7) && args[1] == "--from" && args[3] == "--to" && ((args[2] == "1" && args[4] == "2") || (args[2] == "2" && args[4] == "3") || (args[2] == "3" && args[4] == "4")) {
			from := int(args[2][0] - '0')
			if len(args) == 7 && args[5] == "--check" && args[6] == "--json" {
				return migrationJSON(ctx, sourceRoot, from, stdout, stderr)
			}
			if len(args) == 6 && (args[5] == "--check" || args[5] == "--write") {
				return migrateLanguage(ctx, sourceRoot, args[5] == "--write", from, stdout, stderr, nil, nil)
			}
		}
		return runMigrate(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "new" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableNew(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "explain" {
		if len(args) == 2 && (args[1] == "-h" || args[1] == "--help") {
			return writeHelp(stdout, stderr)
		}
		if len(args) >= 3 && args[1] == "ownership" {
			return runExplainOwnership(ctx, args[2:], sourceRoot, stdout, stderr)
		}
		return runExplain(args[1:], stdout, stderr)
	}
	if args[0] == "targets" {
		if len(args) == 2 && (args[1] == "-h" || args[1] == "--help") {
			return writeHelp(stdout, stderr)
		}
		return runTargets(args[1:], stdout, stderr)
	}
	if args[0] == "sdk" {
		return runSDK(args[1:], stdout, stderr)
	}
	if args[0] == "doctor" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		if len(args) > 1 && args[1] == "--workspace" {
			return runWorkspaceDoctor(ctx, sourceRoot, args[2:], stdout, stderr)
		}
		return runDoctor(args[1:], stdout, stderr)
	}
	if args[0] == "check" {
		if browserSourceCheck(args) {
			return runBrowserSourceCheck(sourceRoot, stdout, stderr)
		}
		if slices.Contains(args[1:], "--backend") {
			return checkBackend(ctx, args[1:], sourceRoot, stdout, stderr)
		}
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableCheck(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "fmt" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runFormatCheck(args[1:], sourceRoot, stderr)
	}
	if args[0] == "fetch" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runLockedOfflineFetch(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "source-bundle" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runSourceBundle(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "review-bundle" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableReviewBundle(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "profile" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runProfile(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "bind" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runBind(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "layout" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runLayout(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "emit" && len(args) > 1 && args[1] == "c" {
		return rejectRemovedStableEmit(stderr)
	}
	if args[0] == "emit" || args[0] == "inspect" || args[0] == "build" && (slices.Contains(args, "--plan") || slices.Contains(args, "--dispatch-map") || slices.Contains(args, "--dispatch-min") || slices.Contains(args, "--lto") || slices.Contains(args, "--pgo-use") || slices.Contains(args, "--pgo-generate") || slices.Contains(args, "--backend") || slices.Contains(args, "--cpu") || slices.Contains(args, string(target.RISCV64NoneELF)) || slices.Contains(args, string(target.X8664NoneELF))) {
		return runCodegen(ctx, args, sourceRoot, stdout, stderr)
	}
	if args[0] == "build" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		if len(args) >= 3 && args[1] == "--target" && args[2] == "riscv64-linux-gnu" {
			return buildRV64(ctx, args[3:], sourceRoot, stdout, stderr)
		}
		_, code := runStableBuild(ctx, args[1:], sourceRoot, stdout, stderr)
		return code
	}
	if args[0] == "build-lib" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runBuildLibrary(ctx, args[1:], sourceRoot, stdout, stderr, false)
	}
	if args[0] == "abi-diff" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runABILibraryDiff(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "verify-library" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runVerifyLibrary(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "run" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableRun(ctx, args[1:], sourceRoot, stdin, stdout, stderr)
	}
	if args[0] == "package" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStablePackage(ctx, args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "test" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableTest(ctx, args[1:], sourceRoot, stdin, stdout, stderr)
	}
	if args[0] != "experimental" {
		return invocationError(stderr, fmt.Sprintf("unknown command %q", args[0]))
	}
	return runExperimental(ctx, args[1:], sourceRoot, stdin, stdout, stderr)
}

func runExplain(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return invocationError(stderr, `command "explain" expects exactly one diagnostic code`)
	}
	code := args[0]
	if !validDiagnosticCode(code) {
		return invocationError(stderr, fmt.Sprintf("diagnostic code %q is not in canonical E0001, A2001, or V1001 form", code))
	}
	entry, found := diagnostic.Lookup(code)
	if !found {
		return invocationError(stderr, fmt.Sprintf("unknown diagnostic code %q", code))
	}
	if _, err := fmt.Fprintf(
		stdout,
		"%s: %s\nCategory: %s\nCatalog: %s (provisional Stage 0)\n",
		entry.Code,
		entry.Meaning,
		entry.Category,
		diagnostic.CatalogVersion,
	); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func validDiagnosticCode(code string) bool {
	if len(code) != 5 || (code[0] != 'E' && code[0] != 'A' && code[0] != 'V') {
		return false
	}
	for _, value := range code[1:] {
		if value < '0' || value > '9' {
			return false
		}
	}
	return true
}

func runExperimental(ctx context.Context, args []string, sourceRoot string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && isHelp(args[0]) {
		return writeHelp(stdout, stderr)
	}
	if len(args) == 0 {
		return invocationError(stderr, "an experimental command is required")
	}
	command := args[0]
	if len(args) == 2 && isHelp(args[1]) {
		return writeHelp(stdout, stderr)
	}
	switch command {
	case "emit-webgpu":
		return emitWebGPU(ctx, args[1:], sourceRoot, stdout, stderr)
	case "emit-batch":
		return emitBatch(ctx, args[1:], sourceRoot, stdout, stderr)
	case "build-kernel":
		return buildKernel(ctx, args[1:], sourceRoot, stdout, stderr)
	case "atlas-edit":
		return runAtlasEditContext(ctx, args[1:], sourceRoot, stdout, stderr)
	case "atlas-mcp":
		return runAtlasMCP(args[1:], sourceRoot, stdin, stdout, stderr)
	case "atlas-diff":
		return runAtlasDiff(args[1:], sourceRoot, stdout, stderr)
	case "atlas-impact":
		return runAtlasImpact(args[1:], sourceRoot, stdout, stderr)
	case "atlas-ownership":
		return runAtlasOwnership(ctx, args[1:], sourceRoot, stdout, stderr)
	case "atlas-effects":
		return runAtlasEffects(args[1:], sourceRoot, stdout, stderr)
	case "sdk-contract":
		return runSDKContract(args[1:], stdout, stderr)
	case "sdk-pin":
		return runSDKPin(args[1:], sourceRoot, stdout, stderr)
	case "test-plan":
		return runTestPlan(args[1:], sourceRoot, stdout, stderr)
	case "fetch-packages":
		return runPackageFetch(ctx, args[1:], sourceRoot, stdout, stderr)
	case "registry-resolve", "registry-update", "registry-update-review":
		return runPackageRegistry(ctx, command, args[1:], sourceRoot, stdout, stderr)
	case "registry-update-review-export", "registry-update-review-replay":
		return runRegistryReviewTransfer(ctx, command, args[1:], sourceRoot, stdout, stderr, false)
	case "git-snapshot":
		return runPackageGitSnapshot(ctx, args[1:], sourceRoot, stdout, stderr)
	case "registry-prepare-release":
		return runRegistryPrepareRelease(ctx, args[1:], sourceRoot, stdout, stderr)
	case "parse":
		if len(args) != 2 {
			return invocationError(stderr, fmt.Sprintf("experimental command %q expects exactly one source file", command))
		}
		return runParse(args[1], sourceRoot, stdout, stderr)
	case "check-syntax":
		if len(args) != 2 {
			return invocationError(stderr, fmt.Sprintf("experimental command %q expects exactly one source file", command))
		}
		return runCheckSyntax(args[1], sourceRoot, stdout, stderr)
	case "check-semantics":
		if len(args) < 2 {
			return invocationError(stderr, "experimental command \"check-semantics\" expects one or more source files")
		}
		return runCheckSemantics(args[1:], sourceRoot, stdout, stderr)
	case "check":
		return runCheck(args[1:], sourceRoot, stdout, stderr)
	case "check-workspace":
		return runWorkspaceCheck(args[1:], sourceRoot, stdout, stderr)
	case "atlas-pack":
		return runAtlasPack(args[1:], sourceRoot, stdout, stderr)
	case "atlas-symbols":
		return runAtlasSymbols(args[1:], sourceRoot, stdout, stderr)
	case "atlas-calls":
		return runAtlasCalls(args[1:], sourceRoot, stdout, stderr)
	case "atlas-text":
		return runAtlasText(args[1:], sourceRoot, stdout, stderr)
	case "atlas-evidence":
		return runAtlasEvidence(args[1:], sourceRoot, stdout, stderr)
	case "check-workspace-cache":
		return runWorkspaceCacheCheck(args[1:], sourceRoot, stdout, stderr)
	case "check-workspace-session":
		return runWorkspaceCheckSession(args[1:], sourceRoot, stdin, stdout, stderr)
	case "build-workspace":
		return runWorkspaceBuild(args[1:], sourceRoot, stdout, stderr)
	case "build-lib":
		return runBuildLibrary(ctx, args[1:], sourceRoot, stdout, stderr, true)
	case "run-workspace":
		return runWorkspaceTarget(args[1:], sourceRoot, stdout, stderr)
	case experimentalWorkspaceCCommand, experimentalWorkspaceCXXCommand:
		return runExperimentalWorkspaceEmit(args[0], args[1:], sourceRoot, stdout, stderr)
	case "run":
		return runInterpreter(args[1:], sourceRoot, stdout, stderr)
	case "target-spec":
		return runTargetSpec(args[1:], stdout, stderr)
	case "doctor-target":
		return runDoctorTarget(args[1:], stdout, stderr)
	case "emit-c":
		return runEmitC(args[1:], sourceRoot, stdout, stderr)
	case "why-emitted":
		return runWhyEmitted(args[1:], sourceRoot, stdout, stderr)
	case "scip":
		return runSCIP(args[1:], sourceRoot, stdout, stderr)
	case "build":
		return runBuild(args[1:], sourceRoot, stdout, stderr)
	case "build-target":
		return runTargetBuild(args[1:], sourceRoot, stdout, stderr)
	case "run-target":
		return runTarget(args[1:], sourceRoot, stdout, stderr)
	case "exec-target":
		return execTarget(args[1:], sourceRoot, stdout, stderr)
	case "build-host":
		return runHostBuild(args[1:], sourceRoot, stdout, stderr)
	case "run-host":
		return runHost(args[1:], sourceRoot, stdout, stderr)
	case "run-state":
		return runState(args[1:], sourceRoot, stdout, stderr)
	default:
		return invocationError(stderr, fmt.Sprintf("unknown experimental command %q", command))
	}
}

func runInterpreter(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	sources, err := parseRunSources(arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	lowered, code := lowerProgramSources(sources, sourceRoot, stderr, "interpreter")
	if code != ExitSuccess {
		return code
	}
	outcome, err := interpreter.Execute(lowered.program, lowered.entryName)
	if err != nil {
		var capability interpreter.CapabilityError
		if errors.As(err, &capability) {
			return subsetCapabilityError(stderr, "interpreter", capability)
		}
		return internalError(stderr)
	}
	if outcome.Kind == interpreter.OutcomeTrap {
		if _, err := fmt.Fprintf(stderr, "trap: %s\n", outcome.TrapCategory); err != nil {
			return ExitInternalFailure
		}
		return ExitProgramTrap
	}
	if outcome.Kind != interpreter.OutcomeReturn {
		return internalError(stderr)
	}
	if _, err := fmt.Fprintf(stdout, "result: %d\n", outcome.Value); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func parseRunSources(arguments []string) ([]string, error) {
	return parseExplicitSources("run", arguments)
}

func parseExplicitSources(command string, arguments []string) ([]string, error) {
	return parseExplicitSourceSet(command, "entry", arguments)
}

func parseCheckSources(arguments []string) ([]string, error) {
	return parseExplicitSourceSet("check", "primary", arguments)
}

func parseExplicitSourceSet(command, firstRole string, arguments []string) ([]string, error) {
	if len(arguments) == 0 {
		return nil, fmt.Errorf("experimental command %q expects one %s source file", command, firstRole)
	}
	if arguments[0] == "" || strings.HasPrefix(arguments[0], "-") {
		return nil, fmt.Errorf("experimental command %q expects the %s source file before its flags", command, firstRole)
	}
	additional := make([]string, 0, (len(arguments)-1)/2)
	_, err := parseCommandFlags(arguments[1:], flagSchema{Command: command, Experimental: true, Flags: []flagDefinition{{Name: "--source", Kind: flagSlice}}}, func(_, value string) error {
		return appendProgramSource(command, &additional, value)
	})
	if err != nil {
		return nil, err
	}
	return programSourceSet(arguments[0], additional), nil
}

func runCheck(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	sources, err := parseCheckSources(arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	lowered, code := lowerCheckedSources(sources, sourceRoot, stderr, "verified-MIR check")
	if code != ExitSuccess {
		return code
	}
	if _, err := fmt.Fprintf(
		stdout,
		"check ok: %d file(s) (verified MIR: %d function(s), %d foreign declaration(s))\n",
		len(sources),
		len(lowered.program.Functions),
		len(lowered.program.ForeignFunctions),
	); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func appendProgramSource(command string, additional *[]string, value string) error {
	*additional = append(*additional, value)
	if len(*additional)+1 > maxExplicitInputFiles {
		return fmt.Errorf("experimental command %q accepts at most %d source files", command, maxExplicitInputFiles)
	}
	return nil
}

func programSourceSet(entry string, additional []string) []string {
	result := make([]string, 0, 1+len(additional))
	result = append(result, entry)
	return append(result, additional...)
}

func runEmitC(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	sources, err := parseExplicitSources("emit-c", arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	lowered, code := lowerProgramSources(sources, sourceRoot, stderr, "C-emission")
	if code != ExitSuccess {
		return code
	}
	unit, err := cbackend.Emit(lowered.program, lowered.entryName, cbackend.Stage0Profile())
	if err != nil {
		var capability cbackend.CapabilityError
		if errors.As(err, &capability) {
			return subsetCapabilityError(stderr, "C-emission", capability)
		}
		return internalError(stderr)
	}
	if _, err := io.WriteString(stdout, unit.Source); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

type loweredProgram struct {
	program   mir.Program
	entryName string
}

func lowerSingleProgram(argument, sourceRoot string, stderr io.Writer, subset string) (loweredProgram, int) {
	return lowerProgramSources([]string{argument}, sourceRoot, stderr, subset)
}

func lowerProgramSources(arguments []string, sourceRoot string, stderr io.Writer, subset string) (loweredProgram, int) {
	return lowerProgramSourcesInternal(arguments, sourceRoot, stderr, subset, true)
}

func lowerCheckedSources(arguments []string, sourceRoot string, stderr io.Writer, subset string) (loweredProgram, int) {
	return lowerProgramSourcesInternal(arguments, sourceRoot, stderr, subset, false)
}

func lowerProgramSourcesInternal(arguments []string, sourceRoot string, stderr io.Writer, subset string, requireEntry bool) (loweredProgram, int) {
	limits := source.DefaultLimits()
	if len(arguments) == 0 {
		return loweredProgram{}, invocationError(stderr, "a program source entry is required")
	}
	if len(arguments) > maxExplicitInputFiles {
		return loweredProgram{}, invocationError(stderr, fmt.Sprintf("program source set accepts at most %d files", maxExplicitInputFiles))
	}
	aggregateLimit := limits.MaxBytes * 4
	aggregateBytes := 0
	seen := make(map[string]struct{}, len(arguments))
	semanticFiles := make([]semantic.File, 0, len(arguments))
	sources := make(map[string][]byte, len(arguments))
	entryModule := ""
	syntaxFailed := false
	for index, argument := range arguments {
		loaded, err := loadSource(sourceRoot, argument, limits.MaxBytes)
		if err != nil {
			var tooLarge sourceTooLargeError
			if errors.As(err, &tooLarge) {
				value := source.ExhaustionDiagnostic(0)
				if writeErr := writeDiagnostics(stderr, tooLarge.relativePath, nil, []diagnostic.Diagnostic{value}); writeErr != nil {
					return loweredProgram{}, ExitInternalFailure
				}
				return loweredProgram{}, ExitSourceDiagnostics
			}
			return loweredProgram{}, inputError(stderr, err)
		}
		if _, duplicate := seen[loaded.file.RelativePath]; duplicate {
			return loweredProgram{}, invocationError(stderr, fmt.Sprintf("program source %q is listed more than once", loaded.file.RelativePath))
		}
		seen[loaded.file.RelativePath] = struct{}{}
		aggregateBytes += len(loaded.file.Bytes)
		if aggregateBytes > aggregateLimit {
			return loweredProgram{}, invocationError(stderr, "program source set exceeds the experimental aggregate byte limit")
		}
		frontendResult, err := frontend.AnalyzeSyntax(loaded.file, limits)
		if err != nil {
			return loweredProgram{}, internalError(stderr)
		}
		sources[loaded.file.RelativePath] = frontendResult.Tree.Source
		if len(frontendResult.Tree.Diagnostics) > 0 {
			syntaxFailed = true
			if err := writeDiagnostics(stderr, loaded.file.RelativePath, frontendResult.Tree.Source, frontendResult.Tree.Diagnostics); err != nil {
				return loweredProgram{}, ExitInternalFailure
			}
			continue
		}
		if index == 0 {
			entryModule = frontendResult.AST.Path
		}
		semanticFiles = append(semanticFiles, semantic.File{Path: loaded.file.RelativePath, Module: frontendResult.AST})
	}
	if syntaxFailed {
		return loweredProgram{}, ExitSourceDiagnostics
	}
	checked, pipelineErr := compiler.CheckExplicitFiles(semanticFiles)
	semanticResult := checked.Semantic
	if len(semanticResult.Diagnostics) > 0 {
		if err := writeSemanticDiagnostics(stderr, sources, semanticResult.Diagnostics); err != nil {
			return loweredProgram{}, ExitInternalFailure
		}
		return loweredProgram{}, ExitSourceDiagnostics
	}
	if len(semanticResult.Unsupported) > 0 {
		if err := writeUnsupportedSemantics(stderr, semanticResult.Unsupported); err != nil {
			return loweredProgram{}, ExitInternalFailure
		}
		return loweredProgram{}, ExitInvalidInvocation
	}
	if pipelineErr != nil {
		var failure *compiler.Error
		if errors.As(pipelineErr, &failure) && failure.Stage == compiler.StageMIRLower {
			return loweredProgram{}, subsetCapabilityError(stderr, subset, failure.Cause)
		}
		return loweredProgram{}, internalError(stderr)
	}
	if !checked.Verified {
		return loweredProgram{}, internalError(stderr)
	}
	program := checked.MIR
	if !requireEntry {
		return loweredProgram{program: program}, ExitSuccess
	}
	entryName := entryModule + "::main"
	entry, found := programEntry(program, entryName)
	if !found || len(entry.Parameters) != 0 || entry.ResultType != hir.TypeI32 {
		return loweredProgram{}, subsetCapabilityError(stderr, subset, fmt.Errorf("entry %s must have type fn() -> i32", entryName))
	}
	return loweredProgram{program: program, entryName: entryName}, ExitSuccess
}

func programEntry(program mir.Program, name string) (mir.Function, bool) {
	for _, function := range program.Functions {
		if function.Name == name {
			return function, true
		}
	}
	return mir.Function{}, false
}

func subsetCapabilityError(stderr io.Writer, subset string, err error) int {
	message := fmt.Sprintf("requested program is outside the experimental %s subset", subset)
	if err != nil {
		message += ": " + strings.TrimSpace(err.Error())
	}
	if _, writeErr := fmt.Fprintf(stderr, "fairyc: %s\n", message); writeErr != nil {
		return ExitInternalFailure
	}
	return ExitInvalidInvocation
}

func runCheckSemantics(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	limits := source.DefaultLimits()
	if len(arguments) > maxExplicitInputFiles {
		return invocationError(stderr, fmt.Sprintf("experimental command \"check-semantics\" accepts at most %d source files", maxExplicitInputFiles))
	}
	aggregateLimit := limits.MaxBytes * 4
	aggregateBytes := 0
	loadedFiles := make([]loadedSource, 0, len(arguments))
	seen := make(map[string]struct{}, len(arguments))
	for _, argument := range arguments {
		loaded, err := loadSource(sourceRoot, argument, limits.MaxBytes)
		if err != nil {
			var tooLarge sourceTooLargeError
			if errors.As(err, &tooLarge) {
				value := source.ExhaustionDiagnostic(0)
				if writeErr := writeDiagnostics(stderr, tooLarge.relativePath, nil, []diagnostic.Diagnostic{value}); writeErr != nil {
					return ExitInternalFailure
				}
				return ExitSourceDiagnostics
			}
			return inputError(stderr, err)
		}
		if _, duplicate := seen[loaded.file.RelativePath]; duplicate {
			return invocationError(stderr, fmt.Sprintf("semantic input %q is listed more than once", loaded.file.RelativePath))
		}
		seen[loaded.file.RelativePath] = struct{}{}
		aggregateBytes += len(loaded.file.Bytes)
		if aggregateBytes > aggregateLimit {
			return invocationError(stderr, "semantic input set exceeds the experimental aggregate byte limit")
		}
		loadedFiles = append(loadedFiles, loaded)
	}

	semanticFiles := make([]semantic.File, 0, len(loadedFiles))
	sources := make(map[string][]byte, len(loadedFiles))
	syntaxFailed := false
	for _, loaded := range loadedFiles {
		frontendResult, err := frontend.AnalyzeSyntax(loaded.file, limits)
		if err != nil {
			return internalError(stderr)
		}
		sources[loaded.file.RelativePath] = frontendResult.Tree.Source
		if len(frontendResult.Tree.Diagnostics) > 0 {
			syntaxFailed = true
			if err := writeDiagnostics(stderr, loaded.file.RelativePath, frontendResult.Tree.Source, frontendResult.Tree.Diagnostics); err != nil {
				return ExitInternalFailure
			}
			continue
		}
		semanticFiles = append(semanticFiles, semantic.File{Path: loaded.file.RelativePath, Module: frontendResult.AST})
	}
	if syntaxFailed {
		return ExitSourceDiagnostics
	}
	analysis, err := compiler.AnalyzeExplicitFiles(semanticFiles)
	if err != nil {
		return internalError(stderr)
	}
	result := analysis.Semantic
	if len(result.Diagnostics) > 0 {
		if err := writeSemanticDiagnostics(stderr, sources, result.Diagnostics); err != nil {
			return ExitInternalFailure
		}
		return ExitSourceDiagnostics
	}
	if len(result.Unsupported) > 0 {
		if err := writeUnsupportedSemantics(stderr, result.Unsupported); err != nil {
			return ExitInternalFailure
		}
		return ExitInvalidInvocation
	}
	functions := 0
	for _, module := range result.HIR.Modules {
		functions += len(module.Functions)
	}
	if len(loadedFiles) == 1 {
		if _, err := fmt.Fprintf(stdout, "semantics ok: %s (typed HIR: %d function(s))\n", safeDisplayText(loadedFiles[0].file.RelativePath), functions); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "semantics ok: %d file(s), %d module(s) (typed HIR: %d function(s))\n", len(loadedFiles), len(result.HIR.Modules), functions); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func runParse(argument, sourceRoot string, stdout, stderr io.Writer) int {
	limits := source.DefaultLimits()
	loaded, err := loadSource(sourceRoot, argument, limits.MaxBytes)
	if err != nil {
		var tooLarge sourceTooLargeError
		if errors.As(err, &tooLarge) {
			if writeErr := writeParseReport(stdout, buildTooLargeReport(tooLarge.relativePath, tooLarge.limit)); writeErr != nil {
				return outputError(stderr)
			}
			return ExitSourceDiagnostics
		}
		return inputError(stderr, err)
	}
	result, err := frontend.AnalyzeSyntax(loaded.file, limits)
	if err != nil {
		return internalError(stderr)
	}
	report := buildParseReport(loaded.file.RelativePath, result.Tree, result.AST != nil)
	if err := writeParseReport(stdout, report); err != nil {
		return outputError(stderr)
	}
	if len(result.Tree.Diagnostics) > 0 {
		return ExitSourceDiagnostics
	}
	return ExitSuccess
}

func runCheckSyntax(argument, sourceRoot string, stdout, stderr io.Writer) int {
	limits := source.DefaultLimits()
	loaded, err := loadSource(sourceRoot, argument, limits.MaxBytes)
	if err != nil {
		var tooLarge sourceTooLargeError
		if errors.As(err, &tooLarge) {
			value := source.ExhaustionDiagnostic(0)
			if writeErr := writeDiagnostics(stderr, tooLarge.relativePath, nil, []diagnostic.Diagnostic{value}); writeErr != nil {
				return ExitInternalFailure
			}
			return ExitSourceDiagnostics
		}
		return inputError(stderr, err)
	}
	result, err := frontend.AnalyzeSyntax(loaded.file, limits)
	if err != nil {
		return internalError(stderr)
	}
	if len(result.Tree.Diagnostics) > 0 {
		if err := writeDiagnostics(stderr, loaded.file.RelativePath, result.Tree.Source, result.Tree.Diagnostics); err != nil {
			return ExitInternalFailure
		}
		return ExitSourceDiagnostics
	}
	if _, err := fmt.Fprintf(stdout, "syntax ok: %s\n", safeDisplayText(loaded.file.RelativePath)); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func isHelp(value string) bool {
	return value == "-h" || value == "--help" || value == "help"
}

func writeHelp(stdout, stderr io.Writer) int {
	if _, err := io.WriteString(stdout, usage); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func invocationError(stderr io.Writer, message string) int {
	if _, err := fmt.Fprintf(stderr, "fairyc: %s\n\n%s", safeDisplayText(message), usage); err != nil {
		return ExitInternalFailure
	}
	return ExitInvalidInvocation
}

func inputError(stderr io.Writer, err error) int {
	message := "cannot load input"
	if err != nil {
		message = strings.TrimSpace(err.Error())
	}
	if _, writeErr := fmt.Fprintf(stderr, "fairyc: %s\n", safeDisplayText(message)); writeErr != nil {
		return ExitInternalFailure
	}
	return ExitInvalidInvocation
}

func internalError(stderr io.Writer) int {
	if _, err := io.WriteString(stderr, "fairyc: internal compiler invariant failed\n"); err != nil {
		return ExitInternalFailure
	}
	return ExitInternalFailure
}

// After exclusive publication a retry cannot replace the retained output.
func publishedOutputError(stderr io.Writer, path string, cause error) int {
	_, _ = fmt.Fprintf(stderr, "fairyc: write output failed (published %q retained): %s\n", path, safeDisplayText(cause.Error()))
	return ExitInternalFailure
}

func outputError(stderr io.Writer) int {
	if stderr != nil {
		_, _ = io.WriteString(stderr, "fairyc: write output failed\n")
	}
	return ExitInternalFailure
}
