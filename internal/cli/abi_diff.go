package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/durablefile"
)

const ExitABIIncompatible = 1

func runABILibraryDiff(args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 2 || args[0] == "" || args[1] == "" ||
		strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
		return invocationError(stderr, "abi-diff requires a baseline and a candidate ABI report")
	}
	before, err := readABILibraryReport(sourceRoot, args[0])
	if err != nil {
		return invocationError(stderr, fmt.Sprintf("read baseline ABI report %q: %s", args[0], err))
	}
	after, err := readABILibraryReport(sourceRoot, args[1])
	if err != nil {
		return invocationError(stderr, fmt.Sprintf("read candidate ABI report %q: %s", args[1], err))
	}
	changes, err := cabi.CompareLibraryInterfaces(before, after)
	if err != nil {
		return invocationError(stderr, err.Error())
	}

	var result strings.Builder
	code := ExitSuccess
	for _, change := range changes {
		if change.Breaking {
			code = ExitABIIncompatible
		}
		fmt.Fprintln(&result, change.Description)
	}
	switch {
	case len(changes) == 0:
		result.WriteString("C ABI unchanged\n")
	case code == ExitABIIncompatible:
		result.WriteString("C ABI incompatible\n")
	default:
		result.WriteString("C ABI compatible (additions only)\n")
	}
	if _, err := io.WriteString(stdout, result.String()); err != nil {
		return outputError(stderr)
	}
	return code
}

func readABILibraryReport(sourceRoot, name string) (cabi.LibraryInterface, error) {
	resolved := name
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(sourceRoot, resolved)
	}
	root, err := os.OpenRoot(filepath.Dir(resolved))
	if err != nil {
		return cabi.LibraryInterface{}, err
	}
	defer root.Close()
	file, err := durablefile.OpenRegular(root, filepath.Base(resolved))
	if err != nil {
		return cabi.LibraryInterface{}, err
	}
	defer file.Close()
	return cabi.ReadLibraryInterface(file)
}
