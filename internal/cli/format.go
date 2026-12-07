package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/0disoft/fairyc/internal/formatter"
	"github.com/0disoft/fairyc/internal/source"
)

func runFormatCheck(args []string, sourceRoot string, stderr io.Writer) int {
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
	displayPath := file.RelativePath
	if strings.IndexFunc(displayPath, unicode.IsControl) >= 0 {
		displayPath = strconv.Quote(displayPath)
	}
	formatted, err := formatter.FormatDetached(file.RelativePath, file.Bytes, limits)
	if errors.Is(err, formatter.ErrMalformedSource) {
		if err := writeDiagnostics(stderr, displayPath, file.Bytes, formatted.Diagnostics); err != nil {
			return ExitInternalFailure
		}
		return ExitSourceDiagnostics
	}
	if err != nil {
		return internalError(stderr)
	}
	if bytes.Equal(formatted.Bytes, file.Bytes) {
		return ExitSuccess
	}
	if _, err := fmt.Fprintf(stderr, "fairyc: %s: formatting differs\n", displayPath); err != nil {
		return ExitInternalFailure
	}
	return ExitFormattingDifference
}
