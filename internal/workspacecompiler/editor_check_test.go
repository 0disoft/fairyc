package workspacecompiler

import (
	"slices"
	"testing"
)

func TestEditorModuleGraphBindsSnapshotTopology(t *testing.T) {
	workspace := loadCacheWorkspace(t, writeCacheWorkspace(t, testAnswer42))
	input, err := workspace.SemanticInput()
	if err != nil {
		t.Fatal(err)
	}
	graph, err := buildEditorModuleGraph(t.Context(), input)
	if err != nil || graph == nil || !graph.matches(input) {
		t.Fatalf("initial graph not reusable: %v", err)
	}
	slices.Reverse(input.Files)
	if graph.matches(input) {
		t.Fatal("accepted reordered files")
	}
	slices.Reverse(input.Files)
	original := input.Imports[0]
	input.Imports[0].ToPackage++
	if graph.matches(input) {
		t.Fatal("accepted changed import provider")
	}
	input.Imports[0] = original
	for _, file := range input.Files {
		if len(file.Module.Imports) > 0 {
			file.Module.Imports[0].Path += ".changed"
			if graph.matches(input) {
				t.Fatal("accepted changed file imports")
			}
			return
		}
	}
	t.Fatal("fixture has no importing module")
}
