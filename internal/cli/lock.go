package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func nativeKey(opt workspaceTargetOptions, policy workspaceCompilePolicy) string {
	profile := nativeProfileName(opt.profile == cdriver.OptimizedProfile)
	if policy.debugSources != nil {
		profile = "debug"
	}
	if policy.runTrapReceipt {
		profile += "-run"
	}
	return string(opt.targetID) + "/" + profile
}

func bindNativeLock(root string, opt *workspaceTargetOptions, policy workspaceCompilePolicy, hash *[32]byte) error {
	doc, data, err := lockfile.Read(filepath.Join(root, lockfile.FileName))
	if err != nil {
		return err
	}
	if hash == nil || sha256.Sum256(data) != *hash {
		return fmt.Errorf("lock changed before native build")
	}
	key := nativeKey(*opt, policy)
	expected := doc.Native[key]
	support := cdriver.StableBuildPolicy(opt.targetID, opt.compilerName)
	if !support.NativeLock {
		return fmt.Errorf("missing supported native lock for %s: %s", key, support.NativeLockHint("matched"))
	}
	if expected == "" {
		command := "fairyc lock --native"
		if policy.debugSources != nil {
			command += " --debug"
		} else if opt.profile == cdriver.OptimizedProfile {
			command += " --release"
		}
		if opt.verifyNative {
			command += " --verify-native"
		}
		return fmt.Errorf("missing supported native lock for %s, use %s", key, command)
	}
	opt.control.Lock = &cdriver.NativeLock{Expected: expected}
	return nil
}

func runLock(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	flags, err := parseCommandFlags(args, flagSchema{Command: "lock", Flags: []flagDefinition{{Name: "--native"}, {Name: "--release"}, {Name: "--debug"}, {Name: "--verify-native"}}}, func(string, string) error { return nil })
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	if len(flags) > 0 && !flags["--native"] || flags["--release"] && flags["--debug"] {
		return invocationError(stderr, "lock [--native [--release | --debug] [--verify-native]]")
	}
	return prepareLock(ctx, root, lockRequest{native: flags["--native"], release: flags["--release"], debug: flags["--debug"], verify: flags["--verify-native"]}, out, stderr)
}

type lockRequest struct {
	native, release, debug, verify                         bool
	prepare, all, dryRun, json, host, hostCache, strictABI bool
}

type preparationEntry struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

type preparationReport struct {
	Schema string             `json:"schema"`
	DryRun bool               `json:"dryRun"`
	Status string             `json:"status"`
	Source string             `json:"source"`
	Native []preparationEntry `json:"native"`
}

func preparationSuggestion(entries []preparationEntry) string {
	var development, release bool
	for _, entry := range entries {
		if entry.Reason == "matched" {
			continue
		}
		if strings.HasSuffix(strings.TrimSuffix(entry.Key, "-run"), "/release") {
			release = true
		} else {
			development = true
		}
	}
	switch {
	case development && release:
		return "fairyc prepare --all"
	case release:
		return "fairyc prepare --release"
	case development:
		return "fairyc prepare"
	default:
		return ""
	}
}

func runPrepare(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	if slices.Contains(args, "--review-abi") {
		return reviewHostABI(ctx, args, root, out, stderr)
	}
	flags, err := parseCommandFlags(args, flagSchema{Command: "prepare", Flags: []flagDefinition{{Name: "--release"}, {Name: "--all"}, {Name: "--host-library"}, {Name: "--strict-abi"}, {Name: "--cache"}, {Name: "--dry-run"}, {Name: "--json"}}}, func(string, string) error { return nil })
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	if flags["--release"] && flags["--all"] {
		return invocationError(stderr, "choose either --release or --all")
	}
	if flags["--strict-abi"] && !flags["--host-library"] {
		return invocationError(stderr, "--strict-abi requires --host-library")
	}
	if flags["--cache"] && !flags["--host-library"] {
		return invocationError(stderr, "prepare --cache requires --host-library")
	}
	if flags["--cache"] && runtime.GOOS == "windows" {
		return invocationError(stderr, "Windows host cache is unavailable")
	}
	return prepareLock(ctx, root, lockRequest{native: true, prepare: true, strictABI: flags["--strict-abi"], hostCache: flags["--cache"], host: flags["--host-library"], release: flags["--release"], all: flags["--all"], dryRun: flags["--dry-run"], json: flags["--json"]}, out, stderr)
}

func sourceLockStatus(doc lockfile.Document, readErr error, w workspaceloader.Workspace) (string, error) {
	if errors.Is(readErr, os.ErrNotExist) {
		return "missing", readErr
	}
	if readErr != nil {
		return "invalid", readErr
	}
	if err := lockfile.MatchesWorkspace(doc, w); err != nil {
		return "stale", err
	}
	return "matched", nil
}

func prepareLock(ctx context.Context, root string, req lockRequest, out, stderr io.Writer) int {
	report := preparationReport{Schema: "fairyc.prepare/v1", DryRun: req.dryRun}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return packageFailure(stderr, err)
	}
	doc, err := lockfile.FromWorkspace(w)
	if err != nil {
		return packageFailure(stderr, err)
	}
	path := filepath.Join(root, lockfile.FileName)
	old, observed, readErr := lockfile.Read(path)
	if readErr != nil && observed == nil && !errors.Is(readErr, os.ErrNotExist) {
		return packageFailure(stderr, fmt.Errorf("read %s: %w", lockfile.FileName, readErr))
	}
	report.Source, _ = sourceLockStatus(old, readErr, w)
	if report.Source == "matched" {
		doc.Native = old.Native
	}
	if req.host {
		if err := prepareHostLibrary(ctx, root, w, req, &doc, &report); err != nil {
			return buildFailure(stderr, err)
		}
	} else if req.native {
		if code := prepareNativeLock(ctx, root, w, req, &doc, &report, stderr); code != ExitSuccess {
			return code
		}
	}
	data, err := lockfile.Marshal(doc)
	if err != nil {
		return packageFailure(stderr, err)
	}
	changed := !bytes.Equal(data, observed)
	if err := ctx.Err(); err != nil {
		return packageFailure(stderr, err)
	}
	if !req.dryRun {
		changed, err = lockfile.UpdateObserved(path, data, observed)
		if err != nil {
			return packageFailure(stderr, err)
		}
	}
	report.Status = "unchanged"
	if changed {
		report.Status = "updated"
		if req.dryRun {
			report.Status = "would_update"
		}
	}
	return report.write(req, out, stderr)
}

func (report preparationReport) write(req lockRequest, out, stderr io.Writer) int {
	failed := func(err error) int {
		state := report.Status
		if report.DryRun {
			state = "unchanged, dry run"
		}
		_, _ = fmt.Fprintf(stderr, "fairyc: write output failed (%s %s): %s\n", lockfile.FileName, state, safeDisplayText(err.Error()))
		return ExitInternalFailure
	}
	if req.json {
		if err := json.NewEncoder(out).Encode(report); err != nil {
			return failed(err)
		}
	} else if req.prepare {
		if _, err := fmt.Fprintf(out, "prepare: %s (source: %s)\n", report.Status, report.Source); err != nil {
			return failed(err)
		}
		for _, entry := range report.Native {
			if _, err := fmt.Fprintln(out, entry.Key, entry.Reason); err != nil {
				return failed(err)
			}
		}
	} else if _, err := fmt.Fprintln(out, "lock", report.Status); err != nil {
		return failed(err)
	}
	return ExitSuccess
}

func prepareNativeLock(ctx context.Context, root string, w workspaceloader.Workspace, req lockRequest, doc *lockfile.Document, report *preparationReport, stderr io.Writer) int {
	opt, err := stableNativeTargetOptions(ctx, stableNativeOptions{release: req.release, verifyNative: req.verify})
	if err != nil {
		return buildFailure(stderr, err)
	}
	if support := cdriver.StableBuildPolicy(opt.targetID, opt.compilerName); !support.NativeLock {
		return buildFailure(stderr, errors.New(support.NativeLockHint(report.Source)))
	}
	if req.debug && opt.targetID == target.X8664WindowsMSVC {
		return buildFailure(stderr, errors.New("Windows native locks support development and release profiles only"))
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true}
	if req.debug {
		policy.debugSources = new(cbackend.DebugSources)
	}
	// All profiles share the same workspace, checked MIR and application snapshot.
	// Re-emit with independent trap settings and validate each link separately.
	lowered, code := lowerLoadedWorkspaceExecutable(w, "unlocked", policy, string(opt.targetID)+" workspace C-emission", stderr)
	if code != ExitSuccess {
		return code
	}
	opt, err = loadWorkspaceNativeInputs(root, opt)
	if err != nil {
		return buildFailure(stderr, err)
	}
	profiles := []cdriver.Profile{opt.profile}
	pair := req.all && opt.linux == nil
	if req.all && !pair {
		profiles = append(profiles, cdriver.OptimizedProfile)
	}
	opt.control.Lock = new(cdriver.NativeLock)
	for _, profile := range profiles {
		opt.profile = profile
		if code := prepareNativeEntries(ctx, lowered, opt, policy, pair, doc, report, stderr); code != ExitSuccess {
			return code
		}
	}
	current, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return packageFailure(stderr, err)
	}

	latest, err := loadWorkspaceNativeInputs(root, opt)
	if err != nil {
		return buildFailure(stderr, err)
	}
	before, after := describeWorkspaceNativeInputs(opt), describeWorkspaceNativeInputs(latest)
	if before.Scope != after.Scope || !slices.Equal(before.Files, after.Files) {
		return buildFailure(stderr, fmt.Errorf("native inputs changed while preparing lock"))
	}
	if err := opt.control.Lock.RecheckMSVC(ctx); err != nil {
		return buildFailure(stderr, err)
	}
	if err := lockfile.MatchesWorkspace(*doc, current); err != nil {
		return packageFailure(stderr, err)
	}
	return ExitSuccess
}

func prepareNativeEntries(ctx context.Context, lowered loweredWorkspace, opt workspaceTargetOptions, policy workspaceCompilePolicy, pair bool, doc *lockfile.Document, report *preparationReport, stderr io.Writer) int {
	var releaseEntries []preparationEntry
	for _, run := range []bool{false, true} {
		if run && (policy.debugSources != nil || opt.verifyNative) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return buildFailure(stderr, err)
		}
		policy.runTrapReceipt = run
		plan, code := prepareLoweredNative(lowered, opt, policy, stderr)
		if code != ExitSuccess {
			return code
		}
		var releaseKey, releaseDigest string
		if pair {
			release := opt
			release.profile = cdriver.OptimizedProfile
			releaseKey = nativeKey(release, policy)
			var err error
			releaseDigest, err = cdriver.BuildLockProfiles(plan.toolchain, plan.options, nativeLockInputs(release, policy))
			if err != nil {
				return buildFailure(stderr, err)
			}
		} else if _, code := plan.compile(stderr); code != ExitSuccess {
			return code
		}
		if opt.control.Lock.Digest == "" || pair && releaseDigest == "" {
			return buildFailure(stderr, fmt.Errorf("missing native dependency evidence"))
		}
		report.Native = append(report.Native, recordNativeEntry(doc, nativeKey(opt, policy), opt.control.Lock.Digest))
		if pair {
			releaseEntries = append(releaseEntries, recordNativeEntry(doc, releaseKey, releaseDigest))
		}
	}
	// Preserve the public development, development-run, release, release-run order.
	report.Native = append(report.Native, releaseEntries...)
	return ExitSuccess
}

func recordNativeEntry(doc *lockfile.Document, key, digest string) preparationEntry {
	if doc.Native == nil {
		doc.Native = make(map[string]string)
	}
	reason := "matched"
	switch old := doc.Native[key]; {
	case old == "":
		reason = "missing"
	case old != digest:
		reason = "inputs_or_toolchain_changed"
	}
	doc.Native[key] = digest
	return preparationEntry{key, reason}
}
