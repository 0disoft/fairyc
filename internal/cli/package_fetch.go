package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/0disoft/fairyc/internal/packagesource"
)

func runPackageFetch(ctx context.Context, arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	offline := false
	if len(arguments) == 1 && arguments[0] == "--offline" {
		offline = true
	} else if len(arguments) != 0 {
		return invocationError(stderr, "experimental fetch-packages accepts only optional --offline")
	}
	return runSourceFetch(ctx, sourceRoot, offline, nil, stdout, stderr)
}

func runLockedOfflineFetch(ctx context.Context, arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(arguments, flagSchema{
		Command: "fetch", Flags: []flagDefinition{{Name: "--locked"}, {Name: "--offline"}, {Name: "--dry-run"}, {Name: "--json"}},
		Required: []string{"--locked", "--offline"},
	}, func(string, string) error { return nil })
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	return runSourceFetch(ctx, sourceRoot, true, flags, stdout, stderr)
}

func runSourceFetch(ctx context.Context, sourceRoot string, offline bool, flags map[string]bool, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	var fetcher packagesource.Fetcher
	var result packagesource.Result
	var err error
	var actions []packagesource.FetchAction
	dryRun := flags["--dry-run"]
	if flags["--locked"] {
		result, actions, err = fetcher.RestoreOffline(ctx, sourceRoot, dryRun)
	} else {
		result, err = fetcher.Fetch(ctx, sourceRoot, offline)
	}
	if err != nil {
		message := safeDisplayText(err.Error())
		if !dryRun && result.Installed > 0 {
			message += fmt.Sprintf("; %d package(s) installed before failure and retained", result.Installed)
		}
		if _, writeErr := fmt.Fprintf(stderr, "package fetch failed: %s\n", message); writeErr != nil {
			return ExitInternalFailure
		}
		return ExitPackageFailure
	}
	if flags["--json"] {
		report := struct {
			Schema    string                      `json:"schema"`
			DryRun    bool                        `json:"dryRun"`
			Packages  int                         `json:"packages"`
			CacheHits int                         `json:"cacheHits"`
			Install   int                         `json:"install"`
			Reuse     int                         `json:"reuse"`
			Actions   []packagesource.FetchAction `json:"actions"`
		}{"fairyc.fetch/v1", dryRun, result.Packages, result.CacheHits, result.Installed, result.Reused, actions}
		if err := json.NewEncoder(stdout).Encode(report); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	if dryRun {
		for _, action := range actions {
			if _, err := fmt.Fprintf(stdout, "%s %s (%s %s)\n", action.Action, action.Path, action.PackageUID, action.Version); err != nil {
				return outputError(stderr)
			}
		}
		if _, err := fmt.Fprintf(stdout, "package plan: %d package(s), %d to install, %d to reuse\n", result.Packages, result.Installed, result.Reused); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "packages fetched: %d package(s), %d downloaded, %d cache hit(s), %d installed, %d reused\n", result.Packages, result.Downloaded, result.CacheHits, result.Installed, result.Reused); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
