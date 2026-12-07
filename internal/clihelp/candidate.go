// Package clihelp shares CLI help formatting with the bootstrap metadata generator.
package clihelp

import (
	"slices"
	"strings"
)

// CandidateUsage removes Go-only commands and flags from the shared help text.
func CandidateUsage(usage string) string {
	usage = strings.Replace(usage, " [--jobs <1|2>]", "", 1)
	usage = strings.Replace(usage, "  fairyc build [--release] [--locked] [--cache]\n", "  fairyc build [--release] [--locked]\n", 1)
	lines := strings.Split(usage, "\n")
	lines = slices.DeleteFunc(lines, func(line string) bool {
		return strings.HasPrefix(line, "Native test --jobs=2 ") ||
			line == "The default is one C build at a time." ||
			line == "  fairyc doctor" ||
			line == "  fairyc --release-version" ||
			line == "  fairyc check --locked --cache" ||
			line == "  fairyc check --json [--locked [--cache]]" ||
			strings.HasPrefix(line, "  fairyc build-lib ") ||
			line == "  fairyc fetch --locked --offline" ||
			strings.HasPrefix(line, "  fairyc source-bundle ") ||
			strings.HasPrefix(line, "  fairyc experimental registry-resolve ") ||
			strings.HasPrefix(line, "  fairyc experimental registry-update ") ||
			strings.HasPrefix(line, "  fairyc experimental registry-update-review ") ||
			strings.HasPrefix(line, "  fairyc experimental registry-update-review-export ") ||
			strings.HasPrefix(line, "  fairyc experimental registry-update-review-replay ") ||
			strings.HasPrefix(line, "  fairyc experimental git-snapshot ") ||
			strings.HasPrefix(line, "  fairyc experimental test-plan ") ||
			strings.HasPrefix(line, "  fairyc experimental atlas-diff ") ||
			strings.HasPrefix(line, "  fairyc experimental why-emitted ") ||
			line == "  fairyc experimental scip" ||
			strings.HasPrefix(line, "  fairyc experimental atlas-edit preview-batch ") ||
			strings.HasPrefix(line, "  fairyc experimental atlas-edit apply-batch ")
	})
	return strings.Join(lines, "\n")
}
