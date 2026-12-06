package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/source"
)

// Native candidate help covers shared CLI commands. The exclusions below
// belong to the Go frontend.
func candidateUsage() string {
	lines := strings.Split(strings.Replace(usage, " [--jobs <1|2>]", "", 1), "\n")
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

// Copy only the actual authored import closure. Whole-compiler rebuilding is a
// separate acceptance gate, not a prerequisite for every small parity probe.
func copyCandidateParityModules(t *testing.T, root string, names ...string) {
	t.Helper()
	seen := map[string]bool{}
	for len(names) > 0 {
		name := names[len(names)-1]
		names = names[:len(names)-1]
		if seen[name] || strings.HasPrefix(name, "std::") {
			continue
		}
		seen[name] = true
		if strings.ContainsAny(name, "/\\:") {
			t.Fatalf("unexpected private module %q", name)
		}
		data, err := os.ReadFile(filepath.Join("..", "..", "examples", "lexer_candidate", "src", name+".fy"))
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := frontend.AnalyzeSyntax(source.NewFile(name+".fy", data), source.DefaultLimits())
		if err != nil || parsed.AST == nil || len(parsed.Tree.Diagnostics) != 0 {
			t.Fatalf("parse authored module %s: %v; diagnostics=%+v", name, err, parsed.Tree.Diagnostics)
		}
		for _, imported := range parsed.AST.Imports {
			names = append(names, imported.Path)
		}
		writeTestSource(t, root, "src/"+name+".fy", string(data))
	}
}
