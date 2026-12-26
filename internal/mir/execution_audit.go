package mir

import (
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
)

// ExecutionAudit is descriptive only. It never grants an execution profile.
// Edges retain each external call site, even for repeated unknown effects.
type ExecutionAudit struct {
	Function string       `json:"function"`
	Effects  []hir.Effect `json:"effects"`
	Calls    []AuditCall  `json:"calls"`
}
type AuditCall struct {
	Role     string `json:"role"`
	Target   string `json:"target"`
	External bool   `json:"external"`
	Source   string `json:"source"`
	Start    int    `json:"startByte"`
	End      int    `json:"endByte"`
}

// AuditExecution uses the normal call and cleanup graph, including on
// legacy MIR without profile annotations. Never modify the verified input.
func AuditExecution(p Program, entry string) []ExecutionAudit {
	return AuditExecutionRoots(p, []string{entry})
}

// AuditExecutionRoots shares one effect analysis across public entry points.
func AuditExecutionRoots(p Program, entries []string) []ExecutionAudit {
	p.Functions = slices.Clone(p.Functions)
	names := map[hir.SymbolID]string{}
	imports := map[hir.SymbolID]string{}
	edges := map[string][]AuditCall{}
	for i := range p.Functions {
		f := &p.Functions[i]
		names[f.Symbol] = f.Name
		f.Execution = "private"
	}
	for _, f := range p.ForeignFunctions {
		imports[f.Symbol] = f.LinkName
	}
	reports := executionReports(p, func(f *Function, id hir.SymbolID, s ExecutionSite) {
		target, external := imports[id]
		if !external {
			target = names[id]
		}
		_, path := s.Span.SourceFile()
		edges[f.Name] = append(edges[f.Name], AuditCall{s.Role, target, external, path, s.Span.StartByte, s.Span.EndByte})
	})
	reachable := map[string]bool{}
	queue := slices.Clone(entries)
	for _, name := range entries {
		reachable[name] = true
	}
	for i := 0; i < len(queue); i++ {
		for _, call := range edges[queue[i]] {
			if !call.External && !reachable[call.Target] {
				reachable[call.Target] = true
				queue = append(queue, call.Target)
			}
		}
	}
	var out []ExecutionAudit
	for _, r := range reports {
		if reachable[r.Function] {
			out = append(out, ExecutionAudit{r.Function, r.Effects, edges[r.Function]})
		}
	}
	return out
}
