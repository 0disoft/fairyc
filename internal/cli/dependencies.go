package cli

import (
	"encoding/json"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"io"
	"slices"
	"strings"
)

func inspectDependencies(args []string, root string, out, stderr io.Writer) int {
	locked, j := false, false
	for _, a := range args {
		switch {
		case a == "--locked" && !locked:
			locked = true
		case a == "--json" && !j:
			j = true
		default:
			return invocationError(stderr, "expected inspect --dependencies [--json] [--locked]")
		}
	}
	w, _, _, code := loadForLowering(root, locked, workspaceCompilePolicy{stableDiagnostics: true}, stderr)
	if code != 0 {
		return code
	}
	type row struct {
		Module     string   `json:"module"`
		Direct     bool     `json:"direct"`
		ImportedBy []string `json:"importedBy"`
		Runtime    string   `json:"runtime"`
	}
	edges := map[string][]string{}
	direct := map[string]bool{}
	for _, pkg := range w.Packages {
		for _, m := range pkg.Modules {
			for _, imp := range m.Imports {
				edges[imp] = append(edges[imp], m.Path)
				if pkg.Path == "." {
					direct[imp] = true
				}
			}
		}
	}
	rows := []row{}
	if pkg, ok := w.Package(sdkstdlib.PackagePath); ok {
		for _, m := range pkg.Modules {
			parents := edges[m.Path]
			slices.Sort(parents)
			rows = append(rows, row{m.Path, direct[m.Path], slices.Compact(parents), sdkstdlib.RuntimeRequirement(m.Path)})
		}
	}
	slices.SortFunc(rows, func(a, b row) int { return strings.Compare(a.Module, b.Module) })
	if json.NewEncoder(out).Encode(map[string]any{"schema": "fairyc.dependencies/v1", "sdk": rows}) != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
