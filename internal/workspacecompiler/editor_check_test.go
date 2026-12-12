package workspacecompiler

import (
	"context"
	"slices"
	"testing"
)

func TestEditorModuleGraphBindsSnapshotTopology(t *testing.T) {
	workspace := loadCacheWorkspace(t, writeCacheWorkspace(t, testAnswer42))
	input, err := workspace.SemanticInput()
	if err != nil {
		t.Fatal(err)
	}
	graph, err := buildModuleGraph(t.Context(), input)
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

func TestModuleGraphRejectsCyclicOrCanceledFingerprints(t *testing.T) {
	g := ModuleGraph{modules: []string{"a", "b"}, forward: [][]int{{1}, {0}}, reverse: [][]int{{1}, {0}}}
	seeds := [][32]byte{{1}, {2}}
	if got := g.dependencyDigests(t.Context(), seeds); got != nil {
		t.Fatal("cycle yielded usable identities")
	}
	g.forward[1] = nil
	g.reverse[0] = nil
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := g.dependencyDigests(ctx, seeds); got != nil {
		t.Fatal("canceled request yielded usable identities")
	}
}
