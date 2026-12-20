package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/clihelp"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/windowsbuild"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type workspaceTargetOptions struct {
	control      cdriver.NativeBuildControl
	windows      *windowsbuild.Project
	linux        *linuxbuild.Project
	targetID     target.ID
	profile      cdriver.Profile
	output       string
	locked       bool
	json         bool
	compilerName string
	verifyNative bool
}

type stableNativeOptions struct {
	control      cdriver.NativeBuildControl
	locked       bool
	release      bool
	cache        bool
	verifyNative bool
	json         bool
	timings      bool
	explainCache bool
	explainV2    bool
	debug        bool
}

type compiledNativeWorkspace struct {
	nativeCompilation
	lockState       string
	rootPackageName string
	trapSources     map[string]trapSource
	inputs          *workspaceBuildInputs
}

type loweredWorkspace struct {
	readContracts   map[hir.SymbolID]string
	program         mir.Program
	entryName       string
	lockState       string
	rootPackageName string
	sdkStorage      bool
	trapSources     map[string]trapSource
	inputs          *workspaceBuildInputs
}

type workspaceCompilePolicy struct {
	onChecked                   func(compiler.Result)
	selection                   target.ID
	build                       *stableBuildState
	debugSources                *cbackend.DebugSources
	stableDiagnostics           bool
	reuseCheckedMIR             bool
	runTrapReceipt              bool
	packageTrapSources          bool
	overlapRuntimePreprocessing bool
	captureBuildInputs          bool
}

func runStableBuild(ctx context.Context, arguments []string, sourceRoot string, stdout, stderr io.Writer) (string, int) {
	options, err := parseStableNativeOptions("build", arguments)
	if err != nil {
		return "", invocationError(stderr, err.Error())
	}
	return buildStableNative(ctx, options, sourceRoot, stdout, stderr)
}

func buildStableNative(ctx context.Context, options stableNativeOptions, sourceRoot string, stdout, stderr io.Writer) (_ string, exitCode int) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	profileName := nativeProfileName(options.release)
	stage := "prepare"
	var buildErr error
	var metrics *cdriver.NativeBuildMetrics
	var started time.Time
	var report nativeBuildTimingsReport
	state := &stableBuildState{detailed: options.explainV2}
	state.phases.Artifact = "ineligible"
	state.bypass = "before_lookup"
	if options.explainCache {
		ctx, metrics = cdriver.ObserveNativeBuild(ctx)
		defer func() {
			if stage != "" && exitCode != ExitSuccess {
				_ = state.explain(stderr, metrics, stage)
			}
		}()
	}
	if options.timings {
		started = time.Now()
		ctx, metrics = cdriver.ObserveNativeBuild(ctx)
		report = nativeBuildTimingsReport{Schema: "fairyc.native-build-timings/v1", Profile: profileName}
		defer func() {
			if exitCode == ExitSuccess || stage == "" {
				return
			}
			cause := buildErr
			if cause == nil && exitCode == ExitBuildFailure {
				cause = ctx.Err()
			}
			report.Failure = describeBuildTimingFailure(stage, cause)
			// Keep the original build status if writing the additional report fails.
			_ = report.write(stderr, started, metrics)
		}()
	}
	native, buildErr := stableNativeTargetOptions(ctx, options)
	if buildErr != nil {
		return "", buildFailure(stderr, buildErr)
	}
	report.Target = native.targetID
	if buildErr = ctx.Err(); buildErr != nil {
		return "", buildFailure(stderr, buildErr)
	}
	if buildErr = prepareDesktopBuildContext(ctx, sourceRoot); buildErr != nil {
		return "", desktopPackageFailure(stderr, buildErr.Error(), ExitBuildFailure)
	}
	var debugSources *cbackend.DebugSources
	if options.debug {
		debugSources = new(cbackend.DebugSources)
	}
	report.Build = &state.phases
	plan, compiled, code := prepareWorkspaceNativeBuild(sourceRoot, native, workspaceCompilePolicy{
		build:             state,
		debugSources:      debugSources,
		stableDiagnostics: true, reuseCheckedMIR: options.cache, overlapRuntimePreprocessing: true,
		captureBuildInputs: options.json,
	}, stderr)
	if code != ExitSuccess {
		return "", code
	}
	if buildErr = ctx.Err(); buildErr != nil {
		return "", buildFailure(stderr, buildErr)
	}
	output := path.Join("build", compiled.rootPackageName+compiled.target.ExecutableSuffix)
	if !state.hit {
		stage = "native"
		compiled.nativeCompilation, buildErr = plan.build()
		if buildErr != nil {
			return "", buildFailure(stderr, buildErr)
		}
		stage = "publish"
		if buildErr = publishBuildArtifactWithOptions(sourceRoot, output, compiled.artifact.Bytes, true, buildPublicationOptions{Context: ctx}); buildErr != nil {
			return "", buildFailure(stderr, buildErr)
		}
		state.cache.Remember(compiled.artifact)
	}
	report.Compiler = compiled.artifact.Toolchain.Name
	if state.detailed && state.snapshot != nil {
		state.comparison = state.snapshot.compare(sourceRoot, state.cache, compiled.artifact.Toolchain)
	}
	stage = ""
	if options.explainCache {
		if err := state.explain(stderr, metrics, ""); err != nil {
			return "", outputError(stderr)
		}
	} else if options.timings {
		if err := report.write(stderr, started, metrics); err != nil {
			return "", outputError(stderr)
		}
	}
	if options.json {
		if err := writeWorkspaceBuildReceipt(stdout, output, profileName, compiled); err != nil {
			return "", outputError(stderr)
		}
		return output, ExitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "built: %s (%s, %s, lock %s)\n", output, native.targetID, profileName, compiled.lockState); err != nil {
		return "", outputError(stderr)
	}
	return output, ExitSuccess
}

func nativeProfileName(release bool) string {
	if release {
		return "release"
	}
	return "development"
}

func stableNativeTargetOptions(ctx context.Context, options stableNativeOptions) (workspaceTargetOptions, error) {
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		return workspaceTargetOptions{}, err
	}
	return options.forNativeTarget(ctx, id, ""), nil
}

func (options stableNativeOptions) forNativeTarget(ctx context.Context, id target.ID, compiler string) workspaceTargetOptions {
	options.control.Context = ctx
	profile := cdriver.LowProfile
	if options.release {
		profile = cdriver.OptimizedProfile
	}
	return workspaceTargetOptions{
		targetID: id, compilerName: compiler, profile: profile, control: options.control,
		locked: options.locked, verifyNative: options.verifyNative,
	}
}

func runStableRun(ctx context.Context, arguments []string, sourceRoot string, stdin io.Reader, stdout, stderr io.Writer) int {
	compilerArguments, programArguments, err := splitStableRunArguments(arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	options, err := parseStableNativeOptions("run", compilerArguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	native, err := stableNativeTargetOptions(ctx, options)
	if err != nil {
		return buildFailure(stderr, err)
	}
	compiled, code := compileWorkspace(sourceRoot, native, workspaceCompilePolicy{stableDiagnostics: true, runTrapReceipt: true}, stderr)
	if code != ExitSuccess {
		return code
	}
	if err := ctx.Err(); err != nil {
		return buildFailure(stderr, err)
	}
	// Program execution keeps its existing process and interrupt contract.
	stop()
	execution := cdriver.NativeExecutionOptions{Input: stdin, Arguments: programArguments}
	if compiled.target.RunInWorkspace {
		execution.WorkingDirectory = sourceRoot
	}
	outcome, err := compiled.toolchain.Execute(compiled.artifact, execution)
	if err != nil {
		return buildFailure(stderr, err)
	}
	programStderr := outcome.Stderr
	if outcome.TrapCategory != "" {
		programStderr += formatNativeTrap(outcome, compiled.trapSources)
	}
	if code := forwardProgramOutput(outcome.Stdout, programStderr, stdout, stderr); code != ExitSuccess {
		return code
	}
	if outcome.TrapCategory != "" {
		return ExitProgramTrap
	}
	return int(uint32(outcome.ExitCode))
}

// splitStableRunArguments separates the first "--" and everything after it as program arguments.
// The delimiter itself is not passed to the program. Program arguments are part of the stable run
// command line, so an embedded NUL byte is rejected before compilation.
func splitStableRunArguments(arguments []string) (compilerArguments, programArguments []string, err error) {
	compilerArguments, programArguments, _, err = splitStableProgramArguments("run", arguments)
	return compilerArguments, programArguments, err
}

func splitStableProgramArguments(command string, arguments []string) (compilerArguments, programArguments []string, found bool, err error) {
	for index, argument := range arguments {
		if argument != "--" {
			continue
		}
		programArguments = arguments[index+1:]
		for _, programArgument := range programArguments {
			if strings.ContainsRune(programArgument, '\x00') {
				return nil, nil, false, fmt.Errorf(`command %q rejects program arguments containing a NUL byte`, command)
			}
		}
		return arguments[:index], programArguments, true, nil
	}
	return arguments, nil, false, nil
}

func parseStableNativeOptions(command string, arguments []string) (stableNativeOptions, error) {
	options := stableNativeOptions{}
	names := clihelp.NativeFlags(command)
	flags := make([]flagDefinition, 0, len(names))
	for _, name := range names {
		flags = append(flags, flagDefinition{Name: name, Kind: flagSwitch})
	}
	_, err := parseCommandFlags(arguments, flagSchema{Command: command,
		Flags: append(flags, nativeDeadlineFlags...),
		Unknown: func(string) error {
			return errors.New(clihelp.NativeFlagDiagnostic(command))
		},
	}, func(flag, value string) error {
		switch flag {
		case "--locked":
			options.locked = true
		case "--release":
			options.release = true
		case "--cache":
			options.cache = true
		case "--verify-native":
			options.verifyNative = true
		case "--json":
			options.json = true
		case "--debug":
			options.debug = true
		case "--explain-cache", "--explain-cache=v2":
			if options.explainCache {
				return errors.New("choose only one cache explanation format")
			}
			options.explainCache = true
			options.explainV2 = flag == "--explain-cache=v2"
		case "--timings":
			options.timings = true
		case clihelp.CompileTimeoutFlag, clihelp.LinkTimeoutFlag:
			return applyNativeDeadline(command, &options.control, flag, value)
		}
		return nil
	})
	if err != nil {
		return stableNativeOptions{}, err
	}
	if options.timings && options.explainCache {
		return stableNativeOptions{}, fmt.Errorf("build --explain-cache and --timings require separate invocations")
	}
	if options.debug && (options.release || runtime.GOOS != "linux" || runtime.GOARCH != "amd64") {
		return stableNativeOptions{}, fmt.Errorf("build --debug requires a Linux AMD64 development build without --release")
	}
	if options.cache && !options.locked {
		return stableNativeOptions{}, fmt.Errorf(`command %q requires --locked with --cache`, command)
	}
	if options.verifyNative && !options.locked {
		return stableNativeOptions{}, fmt.Errorf("command %q requires --locked with --verify-native", command)
	}
	if options.json && !options.locked {
		return stableNativeOptions{}, fmt.Errorf("command %q requires --locked with --json", command)
	}
	return options, nil
}

var nativeDeadlineFlags = []flagDefinition{
	{Name: clihelp.CompileTimeoutFlag, Kind: flagScalar},
	{Name: clihelp.LinkTimeoutFlag, Kind: flagScalar},
}

func applyNativeDeadline(command string, control *cdriver.NativeBuildControl, flag, value string) error {
	seconds, err := strconv.Atoi(value)
	maximum := int(cdriver.MaxNativeBuildTimeout / time.Second)
	if err != nil || seconds < 1 || seconds > maximum || strconv.Itoa(seconds) != value {
		return fmt.Errorf("command %q requires %s as a canonical decimal from 1 through %d", command, flag, maximum)
	}
	if flag == clihelp.CompileTimeoutFlag {
		control.CompileTimeout = time.Duration(seconds) * time.Second
	} else {
		control.LinkTimeout = time.Duration(seconds) * time.Second
	}
	return nil
}

func runWorkspaceBuild(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	options, err := parseWorkspaceTargetOptions("build-workspace", arguments, true)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	compiled, code := compileWorkspace(sourceRoot, options, workspaceCompilePolicy{captureBuildInputs: options.json}, stderr)
	if code != ExitSuccess {
		return code
	}
	if err := writeBuildArtifact(sourceRoot, options.output, compiled.artifact.Bytes); err != nil {
		return buildFailure(stderr, err)
	}
	if options.json {
		profile := nativeProfileName(options.profile == cdriver.OptimizedProfile)
		if err := writeWorkspaceBuildReceipt(stdout, options.output, profile, compiled); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "built workspace: %s (%s, %s %s, %s, lock %s)\n",
		options.output, options.targetID, compiled.artifact.Toolchain.Name, compiled.artifact.Toolchain.Version,
		compiled.artifact.Profile.Name, compiled.lockState); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func runWorkspaceTarget(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	options, err := parseWorkspaceTargetOptions("run-workspace", arguments, false)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	support, _ := target.LookupNativeSupport(options.targetID)
	if support.OptIn && !support.CanRunOn(target.Host{OS: runtime.GOOS, Arch: runtime.GOARCH}) {
		return buildFailure(stderr, fmt.Errorf("ARM64 preview execution requires %s/%s", support.Host.OS, support.Host.Arch))
	}
	compiled, code := compileWorkspace(sourceRoot, options, workspaceCompilePolicy{runTrapReceipt: true}, stderr)
	if code != ExitSuccess {
		return code
	}
	outcome, err := compiled.toolchain.Execute(compiled.artifact, cdriver.NativeExecutionOptions{RejectOutput: true})
	if err != nil {
		return buildFailure(stderr, err)
	}
	if outcome.TrapCategory != "" {
		if _, err := io.WriteString(stderr, formatNativeTrap(outcome, compiled.trapSources)); err != nil {
			return ExitInternalFailure
		}
		return ExitProgramTrap
	}
	if _, err := fmt.Fprintf(stdout, "native workspace %s: %d (%s, %s %s, %s, lock %s)\n",
		compiled.target.ResultLabel, outcome.ExitCode, options.targetID, compiled.artifact.Toolchain.Name,
		compiled.artifact.Toolchain.Version, compiled.artifact.Profile.Name, compiled.lockState); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func parseWorkspaceTargetOptions(command string, arguments []string, requireOutput bool) (workspaceTargetOptions, error) {
	options := workspaceTargetOptions{}
	flags := []flagDefinition{
		{Name: "--locked", Kind: flagSwitch},
		{Name: "--target", Kind: flagScalar},
		{Name: "--profile", Kind: flagScalar},
	}
	required := []string{"--target", "--profile"}
	if requireOutput {
		flags = append(flags, flagDefinition{Name: "--output", Kind: flagScalar}, flagDefinition{Name: "--json"})
		required = append(required, "--output")
	}
	if requireOutput || command == "run-workspace" {
		flags = append(flags, flagDefinition{Name: "--cc", Kind: flagScalar})
	}
	seen, err := parseCommandFlags(arguments, flagSchema{Command: command, Experimental: true, Flags: flags, Required: required}, func(flag, value string) error {
		switch flag {
		case "--locked":
			options.locked = true
		case "--json":
			options.json = true
		case "--target":
			if _, found := cdriver.LookupNativeTarget(target.ID(value)); !found {
				return fmt.Errorf("experimental %s currently requires --target %s", command, target.X8664WindowsMSVC)
			}
			options.targetID = target.ID(value)
		case "--profile":
			switch value {
			case cdriver.LowProfile.Name:
				options.profile = cdriver.LowProfile
			case cdriver.OptimizedProfile.Name:
				options.profile = cdriver.OptimizedProfile
			default:
				return fmt.Errorf("experimental command %q requires --profile low or --profile optimized", command)
			}
		case "--output":
			normalized, err := validateBuildOutput(value)
			if err != nil {
				return err
			}
			options.output = normalized
		case "--cc":
			if !cdriver.NativeCompilerSupported(value) {
				return fmt.Errorf("experimental %s requires --cc gcc or --cc clang", command)
			}
			options.compilerName = value
		}
		return nil
	})
	if err != nil {
		return workspaceTargetOptions{}, err
	}

	native, _ := cdriver.LookupNativeTarget(options.targetID)
	selectCompiler := len(native.Compilers) != 0
	compilerFlags := "--cc " + strings.Join(native.Compilers, " or --cc ")
	output := strings.ToLower(options.output)
	if err := validateFlagRules(
		flagRule{Invalid: selectCompiler && !seen["--cc"], Message: fmt.Sprintf("experimental %s with %s target requires %s", command, native.Platform, compilerFlags)},
		flagRule{Invalid: options.targetID == target.AArch64LinuxGNU && options.compilerName != "gcc", Message: "ARM64 preview requires --cc gcc"},
		flagRule{Invalid: options.targetID == target.AArch64AppleDarwin && options.compilerName != "clang", Message: "Apple Silicon preview requires --cc clang"},
		flagRule{Invalid: options.json && (!options.locked || (options.targetID != target.AArch64LinuxGNU && options.targetID != target.AArch64AppleDarwin)), Message: "experimental build-workspace --json requires the ARM64 preview target and --locked"},
		flagRule{Invalid: native.ForbiddenExecutableSuffix != "" && strings.HasSuffix(output, native.ForbiddenExecutableSuffix), Message: fmt.Sprintf("experimental build-workspace %s output must not end with %s", native.Platform, native.ForbiddenExecutableSuffix)},
		flagRule{Invalid: !selectCompiler && seen["--cc"], Message: fmt.Sprintf("experimental %s %s target does not accept --cc", command, native.Platform)},
		flagRule{Invalid: requireOutput && native.ExecutableSuffix != "" && !strings.HasSuffix(output, native.ExecutableSuffix), Message: fmt.Sprintf("experimental build-workspace %s output must end with %s", native.Platform, native.ExecutableSuffix)},
	); err != nil {
		return workspaceTargetOptions{}, err
	}

	return options, nil
}

func compileWorkspace(sourceRoot string, options workspaceTargetOptions, policy workspaceCompilePolicy, stderr io.Writer) (compiledNativeWorkspace, int) {
	plan, workspace, code := prepareWorkspaceNativeBuild(sourceRoot, options, policy, stderr)
	if code != ExitSuccess {
		return compiledNativeWorkspace{}, code
	}
	workspace.nativeCompilation, code = plan.compile(stderr)
	return workspace, code
}

// Return from the frontend frame before starting C compilation. In particular,
// keeping loweredWorkspace around to read lock/trap metadata after Build would
// also keep its MIR backing allocations live during worker admission.
func prepareWorkspaceNativeBuild(sourceRoot string, options workspaceTargetOptions, policy workspaceCompilePolicy, stderr io.Writer) (nativeBuildPlan, compiledNativeWorkspace, int) {
	if options.control.Context != nil {
		if err := options.control.Context.Err(); err != nil {
			return nativeBuildPlan{}, compiledNativeWorkspace{}, buildFailure(stderr, err)
		}
	}
	native, found := cdriver.LookupNativeTarget(options.targetID)
	if !found {
		return nativeBuildPlan{}, compiledNativeWorkspace{}, invocationError(stderr, fmt.Sprintf("unsupported native target %q", options.targetID))
	}
	started := time.Now()
	workspace, lockState, lockHash, code := loadForLowering(sourceRoot, options.locked, policy, stderr)
	if code != ExitSuccess {
		return nativeBuildPlan{}, compiledNativeWorkspace{}, code
	}
	if options.locked && policy.stableDiagnostics {
		if err := bindNativeLock(sourceRoot, &options, policy, lockHash); err != nil {
			return nativeBuildPlan{}, compiledNativeWorkspace{}, packageFailure(stderr, err)
		}
	}
	preloaded := policy.build != nil && options.control.Lock != nil
	if preloaded {
		var loadErr error
		options, loadErr = loadWorkspaceNativeInputs(sourceRoot, options)
		if loadErr != nil {
			return nativeBuildPlan{}, compiledNativeWorkspace{}, buildFailure(stderr, loadErr)
		}
	}
	if state := policy.build; state != nil {
		state.phases.Workspace = time.Since(started).Nanoseconds()
		started = time.Now()
		hit := state.lookup(workspace, lockState, lockHash, native, options, policy)
		state.phases.Verify = time.Since(started).Nanoseconds()
		if state.hit {
			return nativeBuildPlan{}, hit, ExitSuccess
		}
		if policy.reuseCheckedMIR {
			state.phases.MIRPolicy = "persistent"
			if state.cache != nil && preferDirectCheck(workspace) {
				policy.reuseCheckedMIR = false
				state.phases.MIRPolicy = "direct_small_workspace"
			}
		}
		started = time.Now()
	}
	lowered, code := lowerFromSnapshot(workspace, lockState, lockHash, policy, native.Platform+" workspace C-emission", stderr)
	if code != ExitSuccess {
		return nativeBuildPlan{}, compiledNativeWorkspace{}, code
	}
	if policy.build != nil {
		policy.build.phases.Frontend = time.Since(started).Nanoseconds()
	}
	if !preloaded {
		var loadErr error
		options, loadErr = loadWorkspaceNativeInputs(sourceRoot, options)
		if loadErr != nil {
			return nativeBuildPlan{}, compiledNativeWorkspace{}, buildFailure(stderr, loadErr)
		}
	}
	if options.targetID == target.X8664WindowsMSVC && policy.overlapRuntimePreprocessing &&
		options.windows == nil && options.profile == cdriver.LowProfile {
		output := filepath.Join(sourceRoot, "build", lowered.rootPackageName+native.ExecutableSuffix)
		_, err := os.Lstat(output)
		policy.overlapRuntimePreprocessing = os.IsNotExist(err)
	}
	if lowered.inputs != nil {
		lowered.inputs.NativeInputs = describeWorkspaceNativeInputs(options)
		if options.control.Lock != nil {
			lowered.inputs.NativeSHA256 = options.control.Lock.Expected
		}
	}
	started = time.Now()
	plan, code := prepareLoweredNative(lowered, options, policy, stderr)
	if state := policy.build; state != nil {
		state.phases.Emission = time.Since(started).Nanoseconds()
		state.attachRecorder(&plan, options)
	}
	return plan, compiledNativeWorkspace{
		nativeCompilation: nativeCompilation{target: native},
		lockState:         lowered.lockState, rootPackageName: lowered.rootPackageName, trapSources: lowered.trapSources, inputs: lowered.inputs,
	}, code
}

func nativeLockInputs(options workspaceTargetOptions, policy workspaceCompilePolicy) string {
	return fmt.Sprintf("%q %q", nativeKey(options, policy), describeWorkspaceNativeInputs(options))
}

func prepareLoweredNative(lowered loweredWorkspace, options workspaceTargetOptions, policy workspaceCompilePolicy, stderr io.Writer) (nativeBuildPlan, int) {
	if lock := options.control.Lock; lock != nil {
		lock.Digest = ""
		lock.Inputs = nativeLockInputs(options, policy)
	}
	policy.packageTrapSources = policy.runTrapReceipt
	return prepareNativeProgram(lowered.program, lowered.entryName, options, policy, lowered.sdkStorage, stderr)
}

func loadWorkspaceNativeInputs(sourceRoot string, options workspaceTargetOptions) (workspaceTargetOptions, error) {
	loadOptions := nativeinput.LoadOptions{Context: options.control.Context}
	var verifiedRoot *os.Root
	var closure *nativeinput.Closure
	if options.verifyNative {
		absolute, err := filepath.Abs(sourceRoot)
		if err != nil {
			return workspaceTargetOptions{}, err
		}
		verifiedRoot, err = os.OpenRoot(absolute)
		if err != nil {
			return workspaceTargetOptions{}, err
		}
		defer verifiedRoot.Close()
		closure, err = nativeinput.LoadClosure(verifiedRoot, loadOptions)
		if err != nil {
			return workspaceTargetOptions{}, err
		}
	}
	switch options.targetID {
	case target.X8664WindowsMSVC:
		var application *windowsbuild.Project
		var err error
		if verifiedRoot == nil {
			application, err = windowsbuild.LoadWithOptions(sourceRoot, loadOptions)
		} else if application, err = windowsbuild.LoadRoot(verifiedRoot, loadOptions); err == nil {
			if application == nil {
				err = fmt.Errorf("verified native build requires %s", windowsbuild.FileName)
			} else if err = closure.ValidateResources(application.RCInputs); err == nil {
				application.Verified = closure
			}
		}
		if err != nil {
			return workspaceTargetOptions{}, err
		}
		options.windows = application
	case target.X8664LinuxGNU:
		var application *linuxbuild.Project
		var err error
		if verifiedRoot == nil {
			application, err = linuxbuild.Load(sourceRoot)
		} else if application, err = linuxbuild.LoadRoot(verifiedRoot, loadOptions); err == nil {
			if application == nil {
				err = fmt.Errorf("verified native build requires %s", linuxbuild.FileName)
			} else {
				application.Verified = closure
			}
		}
		if err != nil {
			return workspaceTargetOptions{}, err
		}
		options.linux = application
	case target.AArch64AppleDarwin:
		for _, config := range []string{linuxbuild.FileName, windowsbuild.FileName} {
			if _, err := os.Lstat(filepath.Join(sourceRoot, config)); !os.IsNotExist(err) {
				return workspaceTargetOptions{}, fmt.Errorf("Apple Silicon preview supports generated C inputs only and cannot use %s", config)
			}
		}
	case target.AArch64LinuxGNU:
		if _, err := os.Lstat(filepath.Join(sourceRoot, linuxbuild.FileName)); err == nil || !os.IsNotExist(err) {
			return workspaceTargetOptions{}, fmt.Errorf("ARM64 preview supports generated C inputs only and cannot use %s", linuxbuild.FileName)
		}
	}
	return options, nil
}

func lowerWorkspaceExecutable(sourceRoot string, locked bool, policy workspaceCompilePolicy, subset string, stderr io.Writer) (loweredWorkspace, int) {
	workspace, state, digest, code := loadForLowering(sourceRoot, locked, policy, stderr)
	if code != ExitSuccess {
		return loweredWorkspace{}, code
	}
	return lowerFromSnapshot(workspace, state, digest, policy, subset, stderr)
}

func loadForLowering(sourceRoot string, locked bool, policy workspaceCompilePolicy, stderr io.Writer) (workspaceloader.Workspace, string, *[sha256.Size]byte, int) {
	var lockHash *[sha256.Size]byte
	if policy.captureBuildInputs || policy.build != nil || locked {
		lockHash = new([sha256.Size]byte)
	}
	workspace, lockState, err := loadWorkspaceWithLockDigest(sourceRoot, locked, lockHash)
	if err != nil {
		if policy.stableDiagnostics {
			if code, handled := stableWorkspaceLoadFailure(stderr, err); handled {
				return workspaceloader.Workspace{}, "", nil, code
			}
		}
		return workspaceloader.Workspace{}, "", nil, packageFailure(stderr, err)
	}
	return workspace, lockState, lockHash, ExitSuccess
}

func lowerFromSnapshot(workspace workspaceloader.Workspace, lockState string, lockHash *[sha256.Size]byte, policy workspaceCompilePolicy, subset string, stderr io.Writer) (loweredWorkspace, int) {
	lowered, code := lowerLoadedWorkspaceExecutable(workspace, lockState, policy, subset, stderr)
	if code == ExitSuccess && policy.captureBuildInputs {
		lowered.inputs = verifiedWorkspaceBuildInputs(workspace, *lockHash)
	}
	return lowered, code
}

func lowerLoadedWorkspaceExecutable(workspace workspaceloader.Workspace, lockState string, policy workspaceCompilePolicy, subset string, stderr io.Writer) (loweredWorkspace, int) {
	// Reject a consumer declaration of an SDK runtime symbol before MIR linkage.
	sdkStorage, err := workspaceSDKStorage(workspace)
	if err != nil {
		return loweredWorkspace{}, workspaceSubsetCapabilityError(policy, stderr, subset, err)
	}
	program, code := checkWorkspaceMIR(workspace, policy, subset, stderr)
	if code != ExitSuccess {
		return loweredWorkspace{}, code
	}
	return lowerExecutableWithStorage(workspace, lockState, policy, subset, program, sdkStorage, stderr)
}

func lowerVerifiedExecutable(workspace workspaceloader.Workspace, lockState string, policy workspaceCompilePolicy, subset string, program mir.Program, stderr io.Writer) (loweredWorkspace, int) {
	sdkStorage, err := workspaceSDKStorage(workspace)
	if err != nil {
		return loweredWorkspace{}, workspaceSubsetCapabilityError(policy, stderr, subset, err)
	}
	return lowerExecutableWithStorage(workspace, lockState, policy, subset, program, sdkStorage, stderr)
}

func lowerExecutableWithStorage(workspace workspaceloader.Workspace, lockState string, policy workspaceCompilePolicy, subset string, program mir.Program, sdkStorage bool, stderr io.Writer) (loweredWorkspace, int) {
	entryName, err := workspaceEntryName(workspace)
	if err != nil {
		return loweredWorkspace{}, packageFailure(stderr, err)
	}
	entry, found := programEntry(program, entryName)
	if !found || len(entry.Parameters) != 0 || entry.ResultType != hir.TypeI32 {
		return loweredWorkspace{}, workspaceSubsetCapabilityError(policy, stderr, subset, fmt.Errorf("root entry %s must have type fn() -> i32", entryName))
	}
	rootPackage, found := workspace.Package(".")
	if !found {
		return loweredWorkspace{}, packageFailure(stderr, fmt.Errorf("workspace root package is missing"))
	}
	var trapSources map[string]trapSource
	if policy.runTrapReceipt || policy.debugSources != nil {
		sources := workspaceTrapSources(workspace)
		if policy.runTrapReceipt {
			trapSources = sources
		}
		if policy.debugSources != nil {
			for key, file := range sources {
				if file.local {
					policy.debugSources.Add(key, file.display, file.bytes)
				}
			}
		}
	}
	return loweredWorkspace{
		program: program, entryName: entryName, lockState: lockState,
		rootPackageName: rootPackage.Manifest.Package.Name,
		sdkStorage:      sdkStorage,
		trapSources:     trapSources,
	}, ExitSuccess
}

func workspaceSubsetCapabilityError(policy workspaceCompilePolicy, stderr io.Writer, subset string, err error) int {
	if !policy.stableDiagnostics {
		return subsetCapabilityError(stderr, subset, err)
	}
	message := fmt.Sprintf("requested workspace is outside the %s subset", subset)
	if err != nil {
		message += ": " + strings.TrimSpace(err.Error())
	}
	if _, writeErr := fmt.Fprintf(stderr, "fairyc: %s\n", message); writeErr != nil {
		return ExitInternalFailure
	}
	return ExitInvalidInvocation
}

func workspaceEntryName(workspace workspaceloader.Workspace) (string, error) {
	rootPackage, err := workspace.RootPackageID()
	if err != nil {
		return "", err
	}
	return hir.QualifiedModulePath(rootPackage, "main") + "::main", nil
}
