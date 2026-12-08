package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/0disoft/fairyc/internal/formatter"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func runFormatCheck(args []string, sourceRoot string, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "--check" && args[1] == "--workspace" {
		return runWorkspaceFormatCheck(sourceRoot, stderr)
	}
	if len(args) != 2 || args[0] != "--check" || filepath.Ext(args[1]) != ".fy" {
		return invocationError(stderr, `command "fmt" expects --check and one relative .fy file`)
	}
	limits := source.DefaultLimits()
	loaded, err := loadSource(sourceRoot, args[1], limits.MaxBytes)
	if err != nil {
		var tooLarge sourceTooLargeError
		if errors.As(err, &tooLarge) {
			err = fmt.Errorf("input exceeds the %d-byte formatting limit", tooLarge.limit)
		}
		return inputError(stderr, err)
	}
	file := loaded.file
	return checkSourceFormat(file.RelativePath, file.Bytes, limits, stderr)
}

func runWorkspaceFormatCheck(root string, stderr io.Writer) int {
	limits := source.DefaultLimits()
	status := ExitSuccess
	stopped := errors.New("format check did not complete")
	err := workspaceloader.VisitFormatSources(root, formatRemoteMembers, func(path string, contents []byte) error {
		result := checkSourceFormat(path, contents, limits, stderr)
		if result == ExitInternalFailure {
			return stopped
		}
		// Syntax diagnostics take precedence over ordinary formatting differences.
		status = max(status, result)
		return nil
	})
	if err == stopped {
		return ExitInternalFailure
	}
	if err != nil {
		return inputError(stderr, fmt.Errorf("format workspace: %s", formatDisplayPath(err.Error())))
	}
	return status
}

func formatDisplayPath(path string) string {
	if strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return strconv.Quote(path)
	}
	return path
}

func checkSourceFormat(path string, contents []byte, limits source.Limits, stderr io.Writer) int {
	displayPath := formatDisplayPath(path)
	formatted, err := formatter.FormatDetached(path, contents, limits)
	if errors.Is(err, formatter.ErrMalformedSource) {
		if err := writeDiagnostics(stderr, displayPath, contents, formatted.Diagnostics); err != nil {
			return ExitInternalFailure
		}
		return ExitSourceDiagnostics
	}
	if err != nil {
		return internalError(stderr)
	}
	if bytes.Equal(formatted.Bytes, contents) {
		return ExitSuccess
	}
	if _, err := fmt.Fprintf(stderr, "fairyc: %s: formatting differs\n", displayPath); err != nil {
		return ExitInternalFailure
	}
	return ExitFormattingDifference
}

func formatRemoteMembers(root *os.Root, manifest projectmanifest.Manifest) (map[string]bool, error) {
	data, err := readPackageReview(root, packagesource.FileName, packagesource.MaxPlanBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", packagesource.FileName, err)
	}
	plan, err := packagesource.Parse(data)
	if err == nil {
		err = packagesource.Bind(plan, manifest)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", packagesource.FileName, err)
	}
	members := make(map[string]bool, len(plan.Packages))
	for _, pin := range plan.Packages {
		members[pin.Path] = true
	}
	return members, nil
}
