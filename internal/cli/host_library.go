package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/0disoft/fairyc/internal/hostlibrary"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func checkHostInputs(ctx context.Context, root string, p *hostlibrary.Project, doc lockfile.Document) error {
	if err := p.Recheck(ctx, root); err != nil {
		return err
	}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return err
	}
	return lockfile.MatchesWorkspace(doc, w)
}

func prepareHostLibrary(ctx context.Context, root string, w workspaceloader.Workspace, req lockRequest, doc *lockfile.Document, report *preparationReport) error {
	p, err := hostlibrary.Load(ctx, root)
	if err != nil {
		return err
	}

	p.StrictABI = req.strictABI
	if err = p.Emit(w); err != nil {
		return err
	}
	profiles := []bool{req.release}
	if req.all {
		profiles = append(profiles, true)
	}
	for _, release := range profiles {
		var obs hostlibrary.Observation
		if req.hostCache && !req.dryRun {
			_, obs, err = p.BuildCached(ctx, release, "")
		} else {
			_, obs, err = p.BuildObserved(ctx, release)
		}
		if err != nil {
			return err
		}
		report.Native = append(report.Native, recordNativeEntry(doc, hostlibrary.Key(release), obs.Lock))
	}
	return checkHostInputs(ctx, root, p, *doc)
}

func buildHostLibrary(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	var output, baseline string
	flags, err := parseCommandFlags(args, flagSchema{Command: "build-lib", Flags: []flagDefinition{{Name: "--strict-abi"}, {Name: "--cache"}, {Name: "--explain-build"}, {Name: "--json"}, {Name: "--compare-build", Kind: flagScalar}, {Name: "--host-library"}, {Name: "--locked"}, {Name: "--release"}, {Name: "--output", Kind: flagScalar}}, Required: []string{"--host-library", "--locked", "--output"}}, func(flag, value string) error {
		if flag == "--compare-build" {
			if _, err := validateBuildOutput(value); err != nil || !strings.HasSuffix(value, ".json") {
				return fmt.Errorf("expected a build/ path ending in .json")
			}
			baseline = value
			return nil
		}
		if flag != "--output" {
			return nil
		}
		if runtime.GOOS == "windows" {
			if _, err := validateBuildOutput(value); err != nil || !strings.HasSuffix(value, ".zip") {
				return fmt.Errorf("expected a Windows host build/*.zip path")
			}
		} else if _, err := validateBuildOutput(value); err != nil || !(strings.HasSuffix(value, ".so") || filepath.Base(value) == "libbrownie.so.5") {
			return fmt.Errorf("expected a build/ path ending in .so or named libbrownie.so.5")
		}
		output = value
		return nil
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	if runtime.GOOS == "windows" && flags["--cache"] {
		return invocationError(stderr, "Windows host cache is unavailable")
	}
	explain := flags["--explain-build"]
	if explain != flags["--json"] || baseline != "" && !explain {
		return invocationError(stderr, "host reports require --explain-build --json")
	}
	var prev *hostBuildReport
	if baseline != "" {
		prev, err = readHostBaseline(ctx, root, baseline)
		if err != nil {
			return buildFailure(stderr, err)
		}
	}
	path := filepath.Join(root, lockfile.FileName)
	doc, observed, err := lockfile.Read(path)
	if err != nil {
		return packageFailure(stderr, err)
	}
	release := flags["--release"]
	prepare := "fairyc prepare --host-library"
	if flags["--strict-abi"] {
		prepare += " --strict-abi"
	}
	if release {
		prepare += " --release"
	}
	expected := doc.Native[hostlibrary.Key(release)]
	if expected == "" {
		return buildFailure(stderr, fmt.Errorf("missing host lock; run %s", prepare))
	}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if err = lockfile.MatchesWorkspace(doc, w); err != nil {
		return packageFailure(stderr, err)
	}
	p, err := hostlibrary.Load(ctx, root)
	if err != nil {
		return buildFailure(stderr, err)
	}
	p.StrictABI = flags["--strict-abi"]
	if err = p.Emit(w); err != nil {
		return buildFailure(stderr, err)
	}
	var image []byte
	var obs hostlibrary.Observation
	if flags["--cache"] {
		image, obs, err = p.BuildCached(ctx, release, expected)
	} else {
		image, obs, err = p.BuildObserved(ctx, release)
	}
	if err != nil {
		return buildFailure(stderr, err)
	}
	if obs.Lock != expected {
		if explain {
			if err := json.NewEncoder(out).Encode(hostReport(obs, prev, output, "lock_mismatch")); err != nil {
				return outputError(stderr)
			}
		}
		return buildFailure(stderr, fmt.Errorf("host lock mismatch; review inputs and rerun %s", prepare))
	}
	if err = checkHostInputs(ctx, root, p, doc); err != nil {
		return buildFailure(stderr, err)
	}
	if _, latest, err := lockfile.Read(path); err != nil || !bytes.Equal(observed, latest) {
		return buildFailure(stderr, fmt.Errorf("lock changed during host build"))
	}
	if err = publishBuildArtifactWithOptions(root, output, image, true, buildPublicationOptions{Context: ctx, Mode: 0644}); err != nil {
		return buildFailure(stderr, err)
	}
	if explain {
		if err := json.NewEncoder(out).Encode(hostReport(obs, prev, output, "published")); err != nil {
			return publishedOutputError(stderr, output, err)
		}
		return ExitSuccess
	}
	if _, err = fmt.Fprintln(out, output); err != nil {
		return publishedOutputError(stderr, output, err)
	}
	return ExitSuccess
}

func reviewHostABI(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	var path string
	var expected *string
	_, err := parseCommandFlags(args, flagSchema{Command: "prepare", Flags: []flagDefinition{{Name: "--host-library"}, {Name: "--review-abi"}, {Name: "--json"}, {Name: "--compare-abi", Kind: flagScalar}, {Name: "--plan-sha256", Kind: flagScalar}}, Required: []string{"--host-library", "--review-abi", "--json"}}, func(flag, value string) error {
		switch flag {
		case "--compare-abi":
			if _, err := validateBuildOutput(value); err != nil || !strings.HasSuffix(value, ".json") {
				return fmt.Errorf("expected build/*.json")
			}
			path = value
		case "--plan-sha256":
			expected = &value
		}
		return nil
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	var base *hostlibrary.Review
	if path != "" {
		dir, err := os.OpenRoot(root)
		if err != nil {
			return buildFailure(stderr, err)
		}
		defer dir.Close()
		b, err := nativeinput.Read(dir, path, hostlibrary.MaxReview, (nativeinput.LoadOptions{Context: ctx}).WithDefaults())
		if err != nil {
			return buildFailure(stderr, err)
		}
		base = new(hostlibrary.Review)
		if err = json.Unmarshal(b, base); err != nil {
			return buildFailure(stderr, err)
		}
	}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return packageFailure(stderr, err)
	}
	report, err := hostlibrary.ReviewABI(ctx, root, w, base, expected)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if err = json.NewEncoder(out).Encode(report); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
