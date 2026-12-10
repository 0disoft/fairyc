package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/0disoft/fairyc/internal/packagesource"
)

func runPackageFetch(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	offline := false
	if len(arguments) == 1 && arguments[0] == "--offline" {
		offline = true
	} else if len(arguments) != 0 {
		return invocationError(stderr, "experimental fetch-packages accepts only optional --offline")
	}
	return runSourceFetch(sourceRoot, offline, false, stdout, stderr)
}

func runLockedOfflineFetch(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	_, err := parseCommandFlags(arguments, flagSchema{
		Command: "fetch", Flags: []flagDefinition{{Name: "--locked"}, {Name: "--offline"}},
		Required: []string{"--locked", "--offline"},
	}, func(string, string) error { return nil })
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	return runSourceFetch(sourceRoot, true, true, stdout, stderr)
}

func runSourceFetch(sourceRoot string, offline, locked bool, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var fetcher packagesource.Fetcher
	var result packagesource.Result
	var err error
	if locked {
		result, err = fetcher.FetchLockedOffline(ctx, sourceRoot)
	} else {
		result, err = fetcher.Fetch(ctx, sourceRoot, offline)
	}
	if err != nil {
		message := safeDisplayText(err.Error())
		if result.Installed > 0 {
			message += fmt.Sprintf("; %d package(s) installed before failure and retained", result.Installed)
		}
		if _, writeErr := fmt.Fprintf(stderr, "package fetch failed: %s\n", message); writeErr != nil {
			return ExitInternalFailure
		}
		return ExitPackageFailure
	}
	if _, err := fmt.Fprintf(stdout, "packages fetched: %d package(s), %d downloaded, %d cache hit(s), %d installed, %d reused\n", result.Packages, result.Downloaded, result.CacheHits, result.Installed, result.Reused); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
