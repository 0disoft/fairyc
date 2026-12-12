package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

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
	if expected == "" || opt.targetID != target.X8664LinuxGNU {
		return fmt.Errorf("missing supported native lock for %s, use fairyc lock --native with matching profile", key)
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
	if readErr == nil && lockfile.MatchesWorkspace(old, w) == nil {
		doc.Native = old.Native
	}
	if flags["--native"] {
		opt, err := stableNativeTargetOptions(ctx, stableNativeOptions{release: flags["--release"], verifyNative: flags["--verify-native"]})
		if err != nil {
			return buildFailure(stderr, err)
		}
		if opt.targetID != target.X8664LinuxGNU {
			return buildFailure(stderr, fmt.Errorf("native lock requires Linux AMD64 GCC"))
		}
		policy := workspaceCompilePolicy{stableDiagnostics: true}
		if flags["--debug"] {
			policy.debugSources = new(cbackend.DebugSources)
		}
		// Both variants share the exact workspace, checked MIR and application snapshot.
		// Re-emit with independent trap settings and validate each link separately.
		lowered, code := lowerLoadedWorkspaceExecutable(w, "unlocked", policy, "linux workspace C-emission", stderr)
		if code != ExitSuccess {
			return code
		}
		opt, err = loadWorkspaceNativeInputs(root, opt)
		if err != nil {
			return buildFailure(stderr, err)
		}
		opt.control.Lock = new(cdriver.NativeLock)
		for _, run := range []bool{false, true} {
			if run && (flags["--debug"] || flags["--verify-native"]) {
				continue
			}
			policy.runTrapReceipt = run
			plan, code := prepareLoweredNative(lowered, opt, policy, stderr)
			if code != ExitSuccess {
				return code
			}
			if _, code := plan.compile(stderr); code != ExitSuccess {
				return code
			}
			if opt.control.Lock.Digest == "" {
				return buildFailure(stderr, fmt.Errorf("missing native dependency evidence"))
			}
			if doc.Native == nil {
				doc.Native = map[string]string{}
			}
			doc.Native[nativeKey(opt, policy)] = opt.control.Lock.Digest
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
		if err := lockfile.MatchesWorkspace(doc, current); err != nil {
			return packageFailure(stderr, err)
		}
	}
	data, err := lockfile.Marshal(doc)
	if err != nil {
		return packageFailure(stderr, err)
	}
	changed, err := lockfile.UpdateObserved(path, data, observed)
	if err != nil {
		return packageFailure(stderr, err)
	}
	state := "unchanged"
	if changed {
		state = "updated"
	}
	if _, err := fmt.Fprintln(out, "lock", state); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
