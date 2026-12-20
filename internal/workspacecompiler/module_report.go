package workspacecompiler

import "github.com/0disoft/fairyc/internal/hir"

// ModuleReuse counts function-bearing modules only. Whole-package hits
// and individually verified projections are disjoint.
type ModuleReuse struct {
	Total        int            `json:"total"`
	Candidates   int            `json:"candidates"`
	FromPackages int            `json:"from_packages"`
	Reused       int            `json:"reused"`
	Lowered      int            `json:"lowered"`
	Reasons      map[string]int `json:"lowered_reasons"`
}

func (r *Report) recordModules(live hir.Package, whole map[hir.PackageID]bool, keys moduleKeys, reused []ModuleSource) {
	counts := &ModuleReuse{Reasons: map[string]int{}}
	hits := make(map[ModuleSource]bool, len(reused))
	for _, file := range reused {
		hits[file] = true
	}
	for _, m := range live.Modules {
		if len(m.Functions) == 0 {
			continue
		}
		counts.Total++
		if r.Outcome == OutcomeAllHit || r.Outcome == OutcomePartialHit && whole[m.Package] {
			counts.FromPackages++
			continue
		}
		_, candidate := keys[m.Package][m.SourcePath]
		if candidate {
			counts.Candidates++
		}
		if hits[ModuleSource{m.Package, m.SourcePath}] {
			counts.Reused++
			continue
		}
		counts.Lowered++
		switch {
		case r.ReassemblyFallback:
			counts.Reasons["reassembly_fallback"]++
		case r.Rejected != 0:
			counts.Reasons["package_rejected"]++
		case len(live.StateLayouts)+len(live.StateTransactions) != 0:
			counts.Reasons["state"]++
		case candidate:
			counts.Reasons["no_usable_record"]++
		case requiresFreshBodies(m):
			counts.Reasons["fresh_body"]++
		default:
			counts.Reasons["not_eligible"]++
		}
	}
	r.ModuleReuse = counts
}
