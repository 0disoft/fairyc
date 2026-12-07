// Package cli owns the Stage 0 command-line boundary.
package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/source"
)

const (
	ExitSuccess           = 0
	ExitInvalidInvocation = 2
	ExitSourceDiagnostics = 3
	ExitInternalFailure   = 4
	ExitProgramTrap       = 5
	ExitBuildFailure      = 6
	ExitPackageFailure    = 7
	maxExplicitInputFiles = 64
)

const usage = `Fairy C Stage 0 compiler prototype

Usage:
  fairyc new <package-name> --uid <package-uid> [--template <console|win32>]
  fairyc check [--locked]
  fairyc check --locked --cache
  fairyc check --json [--locked [--cache]]
  fairyc fetch --locked --offline
  fairyc source-bundle export <build/bundle.zip>
  fairyc source-bundle import <bundle.zip>
  fairyc build [--release] [--locked] [--cache]
  fairyc build-lib --output <build/library.zip> --export <module::function=C_symbol> [--export <module::function=C_symbol>] [--release] [--locked] [--abi-records] [--cmake] [--abi-nested-records]
  fairyc package [--locked] [--json]
  fairyc run [--release] [--locked] [-- <program-args...>]
  fairyc test [--json] [--locations] [--native [--release] [--stdin | --stdin-file <portable-workspace-file>] [--timeout-seconds <1..60>] [--jobs <1|2>] [--capture-output] [-- <program-args>...]] [--workspace | --package <package-uid>] [--dir <portable-test-directory>]... [--file <portable-test-path>]... [--exact <test-identity>]... [--locked]
  fairyc test --list [--json] [--locations] [--workspace | --package <package-uid>] [--dir <portable-test-directory>]... [--file <portable-test-path>]... [--locked]
  fairyc explain <diagnostic-code>
  fairyc targets
  fairyc doctor
  fairyc experimental fetch-packages [--offline]
  fairyc experimental registry-resolve <trust.json> <catalog.json> <signature.json> <requests.json>
  fairyc experimental registry-update <trust.json> <catalog.json> <signature.json> <requests.json> <current-sources.json>
  fairyc experimental registry-update-review [--batch] <trust.json> <catalog.json> <signature.json> <requests.json>
  fairyc experimental registry-update-review-export <trust.json> <catalog.json> <signature.json> <requests.json> <build/review.zip>
  fairyc experimental registry-update-review-replay <trust.json> <review.zip> <sha256>
  fairyc experimental git-snapshot <local-repository> <full-commit> <output.zip>
  fairyc experimental atlas-edit replace-body --package-uid <root-uid> --symbol <symbol-id> --body-file <workspace-file> --expected-source-sha256 <hash> [--apply]
  fairyc experimental atlas-edit preview-batch --package-uid <root-uid> --edit-file <workspace-file>
  fairyc experimental atlas-edit apply-batch --package-uid <root-uid> --edit-file <workspace-file>
  fairyc experimental atlas-mcp --allow-impact --max-packages <n> --max-calls <n> --max-depth <n> --max-symbols <n> --max-output-bytes <n> --max-requests <n>
  fairyc experimental atlas-impact --package-uid <uid> --symbol <symbol-id> --max-packages <n> --max-calls <n> --max-depth <0..64> --max-symbols <n> --max-output-bytes <n> [--locked]
  fairyc experimental atlas-diff --baseline <workspace-directory> --package-uid <uid> --max-declarations <n> --max-output-bytes <n> [--symbol <module::function> --deny-new-effect filesystem]
  fairyc experimental atlas-diff --baseline <workspace-directory> --workspace [--affected] --max-packages <n> --max-declarations <n> --max-output-bytes <n>
  fairyc experimental test-plan --symbol <module::function|module::Resource::cleanup|symbol-id> [--package <package-uid>] [--symbol-package <package-uid>]
  fairyc experimental parse <file.fy>
  fairyc experimental check-syntax <file.fy>
  fairyc experimental check-semantics <file.fy> [<file.fy>...]
  fairyc experimental check <primary.fy> [--source <file.fy>]...
  fairyc experimental check-workspace [--locked]
  fairyc experimental atlas-pack overview --package-uid <uid> --max-records <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1|2|3>] [--locked]
  fairyc experimental atlas-pack show --package-uid <uid> --symbol <symbol-id> --direction <outgoing|incoming|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1|2|3>] [--locked]
  fairyc experimental atlas-pack around --package-uid <uid> --symbol <symbol-id> --direction <outgoing|incoming|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-depth <depth> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1|2|3>] [--locked]
  fairyc experimental atlas-symbols list --package-uid <uid> --kind <kind> [--kind <kind>]... [--module <module>] [--name <identifier>] [--after <full-symbol-id>] --max-symbols <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--catalog-version <1|2|3>] [--locked]
  fairyc experimental atlas-calls list --package-uid <uid> --symbol <symbol-id> --direction <outgoing|incoming|both> --max-packages <count> --max-calls <count> --max-output-bytes <bytes> [--catalog-version <0|1|2>] [--locked]
  fairyc experimental atlas-text source --package-uid <uid> --symbol <symbol-id> --origin workspace-authored --max-fragments <count> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-output-bytes <bytes> [--locked]
  fairyc experimental atlas-text documentation --package-uid <uid> --symbol <symbol-id> --origin workspace-authored --max-fragments <count> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-output-bytes <bytes> [--locked]
  fairyc experimental atlas-evidence show --package-uid <uid> --symbol <symbol-id> --direction <outgoing|incoming|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-selection-bytes <bytes> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-facts-bytes <bytes> --max-text-document-bytes <bytes> --max-output-bytes <bytes> [--bundle-version <0|1|2>] [--locked]
  fairyc experimental check-workspace-cache --target <target-id> --cache-dir <build/path> --cache-max-entries <count> --cache-max-bytes <bytes> --cache-max-record-bytes <bytes> --cache-max-artifact-bytes <bytes> --cache-temp-max-age-seconds <seconds> [--locked]
  fairyc experimental check-workspace-session --target <target-id> --max-requests <count> --cache-max-entries <count> --cache-max-bytes <bytes> --cache-max-artifact-bytes <bytes> [--locked]
  fairyc experimental build-workspace --target x86_64-windows-msvc --profile <low|optimized> --output <build/path.exe> [--locked]
  fairyc experimental build-workspace --target x86_64-linux-gnu --cc <gcc|clang> --profile <low|optimized> --output <build/path> [--locked]
  fairyc experimental run-workspace --target x86_64-windows-msvc --profile <low|optimized> [--locked]
  fairyc experimental run-workspace --target x86_64-linux-gnu --cc <gcc|clang> --profile <low|optimized> [--locked]
  fairyc experimental emit-workspace-c --target <target-id> [--locked]
  fairyc experimental target-spec <target-id>
  fairyc experimental emit-c <entry.fy> [--source <file.fy>]...
  fairyc experimental why-emitted <entry.fy> --symbol <name> [--source <file.fy>]...
  fairyc experimental why-emitted --workspace --target <target-id> --symbol <name> [--locked]
  fairyc experimental scip
  fairyc experimental build <entry.fy> [--source <file.fy>]... --cc <clang|gcc> --profile <low|optimized> --output <build/path>
  fairyc experimental build-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low|optimized> --output <build/path.exe>
  fairyc experimental run-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low|optimized>
  fairyc experimental exec-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low|optimized>
  fairyc experimental build-host <entry.fy> [--source <file.fy>]... --profile <low|optimized> --output <build/path.exe>
  fairyc experimental run-host <entry.fy> [--source <file.fy>]... --profile <low|optimized>
  fairyc experimental run <entry.fy> [--source <file.fy>]...
  fairyc --help
  fairyc --version
  fairyc --release-version

The experimental commands are unstable. "fairyc new" creates one no-overwrite child starter with
an explicit package UID. --template win32 selects the embedded native Windows desktop starter;
the default and --template console preserve the console starter. Generation does not invoke Python,
a native toolchain or a GUI. Win32 builds need Windows x64/MSVC/SDK; configured desktop resources and packaging need Python 3.11+.
"fairyc package" builds a release and validates an unsigned local ZIP under dist (Windows amd64 desktop
projects only). --json selects fairyc.package-report/v1; no signing, upload or version bump occurs.
"fairyc check" verifies the local workspace. "fairyc build"
creates or replaces build/<package-name>.exe on Windows or build/<package-name> on Linux GNU amd64.
Linux builds require GCC or Clang on PATH. "fairyc run" builds and executes a temporary native
image, forwards caller stdin, bounded program output, and any arguments after "--" as the
program's process arguments, preserves ordinary program status, and retains no artifact.
"fairyc test" checks the root package, one explicitly selected root-reachable local package, or every
unambiguous root-reachable local package with --workspace plus their isolated tests/ sources. It lists
canonical test identities or runs all, exact portable test directories, exact portable test files, or exact identities through the semantic interpreter or as
isolated Windows or Linux images with --native; --json selects a stable machine report for listing or execution,
--locations adds exact-current portable source anchors, and native tests receive any process arguments
after "--" in every isolated execution. Explicit --stdin attaches caller input only when exactly one
native test is selected; native tests otherwise receive EOF. Explicit --capture-output requires
native JSON execution and adds exact base64 process streams to each outcome.
Explicit --stdin-file replays one bounded workspace-contained file from byte zero to every native test.
Explicit --timeout-seconds bounds each isolated native test process and defaults to 60 seconds.
Native test --jobs=2 overlaps up to two C builds while preserving execution and report order.
The default is one C build at a time.
"fairyc experimental emit-workspace-c" writes one private, explicitly targeted C11 bootstrap unit
to stdout without invoking a toolchain. Its generated source is compiler-internal transport, not a
cross-release C API or standalone product artifact. Pass --release to build, run, or native test for
optimization. Stable workspace commands read fairy.toml and refresh fairy.lock unless
--locked is supplied.
`

// Run executes one bounded command with an already-closed input stream. Commands that explicitly
// own stdin should use RunWithInput.
func Run(args []string, sourceRoot string, stdout, stderr io.Writer) int {
	return RunWithInput(args, sourceRoot, strings.NewReader(""), stdout, stderr)
}

// RunWithInput executes one bounded command without reading global process arguments or exiting
// the process. Only commands whose contract explicitly owns stdin consume it.
func RunWithInput(args []string, sourceRoot string, stdin io.Reader, stdout, stderr io.Writer) int {
	if stdin == nil || stdout == nil || stderr == nil {
		return ExitInternalFailure
	}
	if len(args) == 1 && isHelp(args[0]) {
		return writeHelp(stdout, stderr)
	}
	if len(args) == 0 {
		return invocationError(stderr, "a command is required")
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
	if args[0] == "new" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableNew(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "explain" {
		if len(args) == 2 && (args[1] == "-h" || args[1] == "--help") {
			return writeHelp(stdout, stderr)
		}
		return runExplain(args[1:], stdout, stderr)
	}
	if args[0] == "targets" {
		if len(args) == 2 && (args[1] == "-h" || args[1] == "--help") {
			return writeHelp(stdout, stderr)
		}
		return runTargets(args[1:], stdout, stderr)
	}
	if args[0] == "doctor" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runDoctor(args[1:], stdout, stderr)
	}
	if args[0] == "check" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableCheck(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "fetch" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runLockedOfflineFetch(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "source-bundle" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runSourceBundle(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "build" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		_, code := runStableBuild(args[1:], sourceRoot, stdout, stderr)
		return code
	}
	if args[0] == "build-lib" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runBuildLib(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "run" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableRun(args[1:], sourceRoot, stdin, stdout, stderr)
	}
	if args[0] == "package" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStablePackage(args[1:], sourceRoot, stdout, stderr)
	}
	if args[0] == "test" {
		if len(args) == 2 && isHelp(args[1]) {
			return writeHelp(stdout, stderr)
		}
		return runStableTest(args[1:], sourceRoot, stdin, stdout, stderr)
	}
	if args[0] == "emit" {
		return rejectRemovedStableEmit(stderr)
	}
	if args[0] != "experimental" {
		return invocationError(stderr, fmt.Sprintf("unknown command %q", args[0]))
	}
	return runExperimental(args[1:], sourceRoot, stdin, stdout, stderr)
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

func runExperimental(args []string, sourceRoot string, stdin io.Reader, stdout, stderr io.Writer) int {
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
	case "atlas-edit":
		return runAtlasEdit(args[1:], sourceRoot, stdout, stderr)
	case "atlas-mcp":
		return runAtlasMCP(args[1:], sourceRoot, stdin, stdout, stderr)
	case "atlas-diff":
		return runAtlasDiff(args[1:], sourceRoot, stdout, stderr)
	case "atlas-impact":
		return runAtlasImpact(args[1:], sourceRoot, stdout, stderr)
	case "test-plan":
		return runTestPlan(args[1:], sourceRoot, stdout, stderr)
	case "fetch-packages":
		return runPackageFetch(args[1:], sourceRoot, stdout, stderr)
	case "registry-resolve", "registry-update", "registry-update-review":
		return runPackageRegistry(command, args[1:], sourceRoot, stdout, stderr)
	case "registry-update-review-export", "registry-update-review-replay":
		return runRegistryReviewTransfer(command, args[1:], sourceRoot, stdout, stderr)
	case "git-snapshot":
		return runPackageGitSnapshot(args[1:], sourceRoot, stdout, stderr)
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
	case "run-workspace":
		return runWorkspaceTarget(args[1:], sourceRoot, stdout, stderr)
	case experimentalWorkspaceCCommand:
		return runExperimentalWorkspaceEmit(args[1:], sourceRoot, stdout, stderr)
	case "run":
		return runInterpreter(args[1:], sourceRoot, stdout, stderr)
	case "target-spec":
		return runTargetSpec(args[1:], stdout, stderr)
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
			return loweredProgram{}, invocationError(stderr, fmt.Sprintf("program source %q is listed more than once", safeDisplayPath(loaded.file.RelativePath)))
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
			return invocationError(stderr, fmt.Sprintf("semantic input %q is listed more than once", safeDisplayPath(loaded.file.RelativePath)))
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
		if _, err := fmt.Fprintf(stdout, "semantics ok: %s (typed HIR: %d function(s))\n", safeDisplayPath(loadedFiles[0].file.RelativePath), functions); err != nil {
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
	if _, err := fmt.Fprintf(stdout, "syntax ok: %s\n", safeDisplayPath(loaded.file.RelativePath)); err != nil {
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
	if _, err := fmt.Fprintf(stderr, "fairyc: %s\n\n%s", message, usage); err != nil {
		return ExitInternalFailure
	}
	return ExitInvalidInvocation
}

func inputError(stderr io.Writer, err error) int {
	message := "cannot load input"
	if err != nil {
		message = strings.TrimSpace(err.Error())
	}
	if _, writeErr := fmt.Fprintf(stderr, "fairyc: %s\n", message); writeErr != nil {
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

func outputError(stderr io.Writer) int {
	if stderr != nil {
		_, _ = io.WriteString(stderr, "fairyc: write output failed\n")
	}
	return ExitInternalFailure
}
