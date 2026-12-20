package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type nativeHealth struct {
	Status     string             `json:"status"`
	Profiles   []preparationEntry `json:"profiles"`
	Suggestion string             `json:"suggestion,omitempty"`
}

type workspaceHealth struct {
	ToolchainIssue  *cdriver.FinalCacheIssue `json:"toolchainIssue,omitempty"`
	Native          *nativeHealth            `json:"native,omitempty"`
	Schema          string                   `json:"schema"`
	Source          string                   `json:"source"`
	SDK             string                   `json:"sdk"`
	Packages        int                      `json:"packages"`
	Lock            string                   `json:"lock"`
	SourceSHA256    string                   `json:"sourceSha256,omitempty"`
	Compiler        string                   `json:"compiler"`
	CompilerVersion string                   `json:"compilerVersion"`
	Target          target.ID                `json:"target"`
	NativeKeys      []string                 `json:"nativeKeys"`
	CheckCache      string                   `json:"checkCache"`
	Offline         string                   `json:"offline"`
	Review          string                   `json:"review"`
	Diagnostics     []string                 `json:"diagnostics"`
}

func runWorkspaceDoctor(ctx context.Context, root string, args []string, out, stderr io.Writer) int {
	flags, err := parseCommandFlags(args, flagSchema{Command: "doctor --workspace", Flags: []flagDefinition{{Name: "--json"}, {Name: "--deep"}}}, func(string, string) error { return nil })
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	report, code := inspectWorkspace(ctx, root, flags["--deep"])
	if flags["--json"] {
		if err := json.NewEncoder(out).Encode(report); err != nil {
			return outputError(stderr)
		}
	} else {
		var text strings.Builder
		fmt.Fprintf(&text, "source: %s (%d packages)\nsdk: %s\nlock: %s\n", report.Source, report.Packages, report.SDK, report.Lock)
		if report.SourceSHA256 != "" {
			fmt.Fprintf(&text, "source SHA-256: %s\n", report.SourceSHA256)
		}
		label := " (not probed)"
		if report.Native != nil {
			label = ""
		}
		fmt.Fprintf(&text, "target: %s\ncompiler: %s %q\nnative keys%s: %s\ncheck cache: %s\noffline sources: %s\nreview receipt: %s\n", report.Target, report.Compiler, report.CompilerVersion, label, strings.Join(report.NativeKeys, ", "), report.CheckCache, report.Offline, report.Review)
		if issue := report.ToolchainIssue; issue != nil {
			fmt.Fprintf(&text, "final cache: %s (%s)\n", issue.Code, issue.Suggestion)
		}
		if native := report.Native; native != nil {
			fmt.Fprintf(&text, "native probe: %s\n", native.Status)
			for _, entry := range native.Profiles {
				fmt.Fprintf(&text, "%s: %s\n", entry.Key, entry.Reason)
			}
			if native.Suggestion != "" {
				fmt.Fprintf(&text, "suggested command: %s\n", native.Suggestion)
			}
		}
		for _, msg := range report.Diagnostics {
			fmt.Fprintf(&text, "diagnostic: %s\n", msg)
		}
		if _, err := io.WriteString(out, text.String()); err != nil {
			return outputError(stderr)
		}
	}
	return code
}

func inspectWorkspace(ctx context.Context, root string, deep bool) (workspaceHealth, int) {
	r := workspaceHealth{Schema: "fairyc.doctor-workspace/v1", SDK: sdkstdlib.Version, NativeKeys: []string{}, Diagnostics: []string{}, Lock: "missing", Source: "unavailable", CheckCache: "unknown", Offline: "not_configured", Review: "absent"}
	if deep {
		r.Schema = "fairyc.doctor-workspace/v2"
		r.Native = &nativeHealth{Status: "not_run", Profiles: []preparationEntry{}}
	}
	code := ExitSuccess
	issue := func(msg string) {
		r.Diagnostics = append(r.Diagnostics, safeDisplayText(msg))
		code = ExitPackageFailure
	}
	if id, err := cdriver.HostNativeTarget(); err == nil && cdriver.StableBuildPolicy(id, "").FinalImageCache {
		r.ToolchainIssue = cdriver.InspectFinalCacheToolchain()
	}
	info, err := inspectDoctorHost()
	if err != nil {
		r.Diagnostics = append(r.Diagnostics, safeDisplayText(err.Error()))
		code = ExitBuildFailure
	} else {
		r.Compiler = info.Compiler
		r.CompilerVersion = info.Version
		r.Target = info.Target
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		issue(err.Error())
		return r, code
	}
	defer dir.Close()
	doc, _, lockErr := lockfile.Read(filepath.Join(root, lockfile.FileName))
	if lockErr == nil {
		r.Lock = "unverified"
		for key := range doc.Native {
			r.NativeKeys = append(r.NativeKeys, key)
		}
		slices.Sort(r.NativeKeys)
	} else if !errors.Is(lockErr, os.ErrNotExist) {
		r.Lock = "invalid"
		issue(lockErr.Error())
	}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		issue(err.Error())
	} else {
		r.Source = "loaded"
		r.Packages = len(w.Packages)
		r.CheckCache = workspaceCacheStatus(dir, w)
		source, err := lockfile.FromWorkspace(w)
		if err != nil {
			issue(err.Error())
		} else if data, err := lockfile.Marshal(source); err != nil {
			issue(err.Error())
		} else {
			r.SourceSHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
		}
		status, matchErr := sourceLockStatus(doc, lockErr, w)
		r.Lock = status
		if status == "stale" {
			issue(matchErr.Error())
		}
		probeReady := deep && err == nil && status != "invalid" && r.Compiler != ""
		if support := cdriver.StableBuildPolicy(r.Target, r.Compiler); probeReady && !support.NativeLock {
			r.Native.Status = "failed"
			issue(support.NativeLockHint(status))
			code = ExitBuildFailure
		} else if probeReady {
			if status == "matched" {
				source.Native = doc.Native
			}
			var probe preparationReport
			req := lockRequest{native: true, all: true, dryRun: true, prepare: true}
			result := prepareNativeLock(ctx, root, w, req, &source, &probe, io.Discard)
			if result != ExitSuccess {
				r.Native.Status = "failed"
				issue("native probe failed; run fairyc prepare --all --dry-run for diagnostics")
				code = result
			} else {
				r.Native.Profiles = probe.Native
				r.Native.Status = "matched"
				if next := preparationSuggestion(probe.Native); next != "" {
					r.Native.Status = "needs_prepare"
					r.Native.Suggestion = next
					code = ExitPackageFailure
				}
			}
		}
	}
	if _, err := dir.Lstat(packagesource.FileName); !errors.Is(err, os.ErrNotExist) {
		result, _, err := (packagesource.Fetcher{}).RestoreOffline(ctx, root, true)
		switch {
		case err != nil:
			r.Offline = "unavailable"
			issue(err.Error())
		case result.Installed > 0:
			r.Offline = "restore_needed"
		default:
			r.Offline = "ready"
		}
	}
	if _, err := dir.Lstat(registryReviewBuildPath); !errors.Is(err, os.ErrNotExist) {
		if err := inspectLocalReceipt(dir, r); err != nil {
			r.Review = "inconsistent"
			issue(err.Error())
		} else {
			r.Review = "local_match_untrusted"
		}
	}
	return r, code
}

func workspaceCacheStatus(dir *os.Root, w workspaceloader.Workspace) string {
	if checkCacheOverlapsSources(w) {
		return "source_overlap"
	}
	for _, path := range []string{"build", checkCachePath} {
		info, err := dir.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return "absent"
		}
		if err != nil || !info.IsDir() {
			return "blocked"
		}
	}
	return "present"
}

// This compares local files only. Verification against a trusted receipt
// digest and review ZIP remains a separate, explicit operation.
func inspectLocalReceipt(dir *os.Root, health workspaceHealth) error {
	data, err := readPackageReview(dir, registryReviewBuildPath, maxReviewBuildReceiptBytes)
	if err != nil {
		return err
	}
	receipt, err := decodeReviewedBuildReceipt(data, fmt.Sprintf("%x", sha256.Sum256(data)))
	if err != nil {
		return err
	}
	if _, err := reviewedWorkspaceInputDigest(dir, receipt); err != nil {
		return err
	}
	build := receipt.Build
	if health.Lock != "matched" || build.LockSHA256 != health.SourceSHA256 {
		return fmt.Errorf("source graph differs from review receipt")
	}
	if !reviewHandoffPath(build.Artifact.Path) || !strings.HasPrefix(build.Artifact.Path, "build/") {
		return fmt.Errorf("invalid review artifact path")
	}
	opt, err := loadWorkspaceNativeInputs(dir.Name(), workspaceTargetOptions{targetID: target.ID(build.Target), verifyNative: build.NativeInputs.Scope == "verified-local"})
	if err != nil {
		return err
	}
	if err := compareReviewBuildNativeFiles(describeWorkspaceNativeInputs(opt).Files, build.NativeInputs.Files); err != nil {
		return err
	}
	return verifyReviewedArtifact(dir, build.Artifact)
}
