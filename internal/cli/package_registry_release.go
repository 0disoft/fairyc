package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/packagesource"
)

type registryReleaseReceipt struct {
	Schema        string                    `json:"schema"`
	Path          string                    `json:"path"`
	SHA256        string                    `json:"sha256"`
	Snapshot      packagesource.GitSnapshot `json:"snapshot"`
	SourceArchive string                    `json:"sourceArchive"`
	CatalogSHA256 string                    `json:"catalogSha256"`
}

func runRegistryPrepareRelease(ctx context.Context, args []string, sourceRoot string, stdout, stderr io.Writer) int {
	const command = "registry-prepare-release"
	if len(args) < 3 || strings.HasPrefix(args[0], "--") || strings.HasPrefix(args[1], "--") {
		return invocationError(stderr, command+" requires a local repository, full commit and .zip output under build/")
	}
	output, err := validateBuildOutput(args[2])
	if err != nil || path.Ext(output) != ".zip" {
		return invocationError(stderr, command+" requires a portable .zip output under build/")
	}
	var url, expiry string
	var sequence uint64
	_, err = parseCommandFlags(args[3:], flagSchema{
		Command: command, Experimental: true,
		Flags:    []flagDefinition{{Name: "--url", Kind: flagScalar}, {Name: "--sequence", Kind: flagScalar}, {Name: "--expires", Kind: flagScalar}},
		Required: []string{"--url", "--sequence", "--expires"},
	}, func(flag, value string) error {
		switch flag {
		case "--url":
			url = value
		case "--expires":
			expiry = value
		case "--sequence":
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil || n == 0 || strconv.FormatUint(n, 10) != value {
				return fmt.Errorf("--sequence requires a canonical positive integer")
			}
			sequence = n
		}
		return nil
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	repository := args[0]
	if !filepath.IsAbs(repository) {
		repository = filepath.Join(sourceRoot, repository)
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	kit, err := packagesource.PrepareRegistryRelease(ctx, repository, args[1], url, sequence, expiry, time.Now().UTC())
	if err != nil {
		return packageFailure(stderr, err)
	}
	if err := publishBuildArtifactWithOptions(sourceRoot, output, kit.Data, false, buildPublicationOptions{Context: ctx, Mode: 0o600}); err != nil {
		return packageFailure(stderr, err)
	}
	receipt := registryReleaseReceipt{Schema: "fairyc.registry-release-kit/v1", Path: output,
		SHA256: fmt.Sprintf("%x", sha256.Sum256(kit.Data)), Snapshot: kit.Snapshot, SourceArchive: kit.SourceArchive, CatalogSHA256: kit.CatalogSHA256}
	if err := json.NewEncoder(stdout).Encode(receipt); err != nil {
		return publishedOutputError(stderr, output, err)
	}
	return ExitSuccess
}
