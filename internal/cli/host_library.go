package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/0disoft/fairyc/internal/hostlibrary"
	"github.com/0disoft/fairyc/internal/lockfile"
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
	if err = p.Emit(w); err != nil {
		return err
	}
	profiles := []bool{req.release}
	if req.all {
		profiles = append(profiles, true)
	}
	for _, release := range profiles {
		_, sum, err := p.Build(ctx, release)
		if err != nil {
			return err
		}
		report.Native = append(report.Native, recordNativeEntry(doc, hostlibrary.Key(release), sum))
	}
	return checkHostInputs(ctx, root, p, *doc)
}

func buildHostLibrary(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	var output string
	flags, err := parseCommandFlags(args, flagSchema{Command: "build-lib", Flags: []flagDefinition{{Name: "--host-library"}, {Name: "--locked"}, {Name: "--release"}, {Name: "--output", Kind: flagScalar}}, Required: []string{"--host-library", "--locked", "--output"}}, func(flag, value string) error {
		if flag != "--output" {
			return nil
		}
		if _, err := validateBuildOutput(value); err != nil || !(strings.HasSuffix(value, ".so") || filepath.Base(value) == "libbrownie.so.5") {
			return fmt.Errorf("expected a build/ path ending in .so or named libbrownie.so.5")
		}
		output = value
		return nil
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	path := filepath.Join(root, lockfile.FileName)
	doc, observed, err := lockfile.Read(path)
	if err != nil {
		return packageFailure(stderr, err)
	}
	release := flags["--release"]
	expected := doc.Native[hostlibrary.Key(release)]
	if expected == "" {
		return buildFailure(stderr, fmt.Errorf("missing host lock; run fairyc prepare --host-library --all"))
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
	if err = p.Emit(w); err != nil {
		return buildFailure(stderr, err)
	}
	image, sum, err := p.Build(ctx, release)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if sum != expected {
		return buildFailure(stderr, fmt.Errorf("host lock mismatch; review inputs and rerun fairyc prepare --host-library --all"))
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
	if _, err = fmt.Fprintln(out, output); err != nil {
		return publishedOutputError(stderr, output, err)
	}
	return ExitSuccess
}
