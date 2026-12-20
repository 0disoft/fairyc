package cli

import (
	"encoding/json"
	"io"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

type cacheExplanation struct {
	ToolchainIssue *cdriver.FinalCacheIssue  `json:"toolchainIssue,omitempty"`
	Invalidation   *inputImpact              `json:"invalidation,omitempty"`
	Comparison     *inputComparison          `json:"comparison,omitempty"`
	Schema         string                    `json:"schema"`
	Image          string                    `json:"image"`
	Reason         string                    `json:"reason"`
	MIR            string                    `json:"mir"`
	Packages       *packageDecisions         `json:"packages,omitempty"`
	Objects        map[string]map[string]int `json:"objects"`
	Calls          map[string]int            `json:"calls"`
	FailedStage    string                    `json:"failed_stage,omitempty"`
}

type packageDecisions struct {
	ModuleReuse            *workspacecompiler.ModuleReuse `json:"module_reuse,omitempty"`
	Specializations        map[string]string              `json:"specializations,omitempty"`
	SpecializationsReused  int                            `json:"specializations_reused,omitempty"`
	SpecializationsLowered int                            `json:"specializations_lowered,omitempty"`
	ModulesReused          int                            `json:"modules_reused,omitempty"`
	Total                  int                            `json:"total"`
	Hits                   int                            `json:"hits"`
	Misses                 int                            `json:"misses"`
	Rejected               int                            `json:"rejected"`
	Uninspected            int                            `json:"uninspected"`
	Stored                 int                            `json:"stored"`
	Lowered                bool                           `json:"lowered"`
	ReassemblyFallback     bool                           `json:"reassembly_fallback"`
}

// Report observations only. A key miss does not identify which input changed.
func (s *stableBuildState) explain(out io.Writer, metrics *cdriver.NativeBuildMetrics, failed string) error {
	observed := metrics.Observations()
	r := cacheExplanation{ToolchainIssue: s.toolchainIssue, Schema: "fairyc.cache-explanation/v1", Image: s.phases.Artifact, Reason: s.bypass, MIR: "disabled", Objects: observed.Objects, Calls: map[string]int{}, FailedStage: failed}
	for step, work := range observed.Steps {
		r.Calls[step] = work.Calls
	}
	switch {
	case s.hit:
		r.Reason = "verified_image"
		r.MIR = "skipped_image_hit"
	case s.bypass == "before_lookup":
		r.MIR = "not_reached"
	case s.packages != nil:
		p := s.packages
		r.MIR = p.Outcome
		r.Packages = &packageDecisions{
			Specializations: p.Specializations, SpecializationsReused: p.SpecializationsReused, SpecializationsLowered: p.SpecializationsLowered,
			ModulesReused: p.ModulesReused, Total: p.Packages, Hits: p.Hits, Misses: p.Misses, Rejected: p.Rejected,
			Uninspected: p.Uninspected, Stored: p.Stored, Lowered: p.Lowered, ReassemblyFallback: p.ReassemblyFallback,
		}
	case s.phases.MIRPolicy == "persistent":
		r.MIR = "cache_unavailable"
	case s.phases.MIRPolicy != "":
		r.MIR = s.phases.MIRPolicy
	}
	if s.detailed {
		r.Schema = "fairyc.cache-explanation/v2"
		if r.Packages != nil {
			r.Packages.ModuleReuse = s.packages.ModuleReuse
		}
		if names := s.cache.ChangedHeaders(); len(names) > 0 {
			r.Invalidation = &inputImpact{Kind: "headers", Stage: "native", ReuseCandidates: []string{"checked_mir"}}
			r.Invalidation.setFiles(names)
		}
		r.Comparison = s.comparison
		if r.Comparison == nil {
			r.Comparison = &inputComparison{Status: "unknown", Changed: []string{}}
		}
	}
	return json.NewEncoder(out).Encode(r)
}
