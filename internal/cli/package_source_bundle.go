package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"strings"

	"github.com/0disoft/fairyc/internal/packagesource"
)

func runSourceBundle(ctx context.Context, args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 2 || (args[0] != "export" && args[0] != "import") ||
		!packageReviewPath(args[1]) || len(args[1]) > maxBuildPathBytes || path.Ext(args[1]) != ".zip" {
		return invocationError(stderr, "source-bundle requires export or import and a portable .zip path")
	}
	action, filename := args[0], args[1]
	for _, component := range strings.Split(filename, "/") {
		if err := validatePortablePathComponent("source-bundle", component); err != nil {
			return invocationError(stderr, err.Error())
		}
	}
	if action == "export" {
		if _, err := validateBuildOutput(filename); err != nil {
			return invocationError(stderr, "source-bundle export requires a .zip path under build/")
		}
	}
	root, err := os.OpenRoot(sourceRoot)
	if err != nil {
		return packageFailure(stderr, err)
	}
	defer root.Close()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	var count int
	var verb string
	if action == "export" {
		var contents []byte
		contents, count, err = packagesource.ExportSourceBundle(ctx, root)
		if err == nil {
			err = publishBuildArtifactWithOptions(sourceRoot, filename, contents, false, buildPublicationOptions{Context: ctx, Mode: 0o644})
		}
		verb = "exported"
	} else {
		count, err = packagesource.ImportSourceBundle(ctx, root, filename)
		verb = "imported"
	}
	if err != nil {
		return packageFailure(stderr, err)
	}
	if _, err := fmt.Fprintf(stdout, "source bundle %s: %s (%d archive(s))\n", verb, filename, count); err != nil {
		if action == "export" {
			return publishedOutputError(stderr, filename, err)
		}
		return outputError(stderr)
	}
	return ExitSuccess
}
