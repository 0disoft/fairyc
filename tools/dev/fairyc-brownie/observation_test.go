package main

import (
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func TestObservationBoundaries(t *testing.T) {
	const prefix = "$p1::"
	var graph []mir.ExecutionAudit
	for _, name := range []string{"ir::admission_cost", "ir::destination", "ir::projection_stride"} {
		graph = append(graph, mir.ExecutionAudit{Function: prefix + name})
	}
	for _, name := range []string{"vm::execute", "bulk::fields", "bulk::reduce"} {
		graph = append(graph, mir.ExecutionAudit{Function: prefix + name, Effects: []hir.Effect{"unknown"}, Calls: []mir.AuditCall{
			{Target: "bc5_expired", External: true}, {Target: "bc5_stopped", External: true},
		}})
	}
	if err := checkObservation(graph, prefix); err != nil {
		t.Fatal(err)
	}
	reject := func(g []mir.ExecutionAudit) {
		t.Helper()
		if checkObservation(g, prefix) == nil {
			t.Fatal("accepted changed observation boundary")
		}
	}
	reject(graph[1:])
	graph[0].Effects = []hir.Effect{hir.EffectWait}
	reject(graph)
	graph[0].Effects = nil
	graph[3].Effects = nil
	reject(graph)
	graph[3].Effects = []hir.Effect{"unknown"}
	graph[4].Calls[1].External = false
	reject(graph)
}
