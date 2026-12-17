package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/clihelp"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/source"
)

func candidateUsage() string {
	return clihelp.CandidateUsage()
}

// Copy only the actual authored import closure. Whole-compiler rebuilding is a
// separate acceptance gate, not a prerequisite for every small parity probe.
func copyCandidateParityModules(t *testing.T, root string, names ...string) map[string]bool {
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
	return seen
}
