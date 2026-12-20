package cdriver

import (
	"context"
	"fmt"
)

type ContractDecision struct {
	HandleImpact
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
}

// ReviewHandleUpgrade checks the approved plan first. Matching signatures
// still require the candidate's own C assertions. Never infer ownership.
func ReviewHandleUpgrade(ctx context.Context, baseline, candidate, path, target string, functions map[string]bool) ([]HandleImpact, []ContractDecision, error) {
	plan, err := loadHandlePlan(path)
	if err != nil {
		return nil, nil, err
	}
	old, err := readHeaderTarget(ctx, baseline, target)
	if err != nil {
		return nil, nil, err
	}
	if _, err = renderHandleUnit(ctx, baseline, target, plan, old); err != nil {
		return nil, nil, fmt.Errorf("baseline contract: %w", err)
	}
	next, err := readHeaderTarget(ctx, candidate, target)
	if err != nil {
		return nil, nil, fmt.Errorf("candidate contract: %w", err)
	}
	before, after := cSignatures(old), cSignatures(next)
	declared := map[string]bool{}
	for _, d := range next.Inner {
		if d.Kind == "FunctionDecl" {
			declared[d.Name] = true
		}
	}
	matched := handlePlan{Schema: plan.Schema}
	states := map[string]string{}
	decisions := make([]ContractDecision, 0, len(plan.Resources))
	for _, r := range plan.Resources {
		row := ContractDecision{HandleImpact: HandleImpact{r.Type, r.Factory, r.Acquire, r.Output, r.Release, r.Consume, r.Parent}, Status: "compatible", Reasons: []string{}}
		for _, name := range []string{r.Acquire, r.Release} {
			switch {
			case !declared[name]:
				row.Status = "change_required"
				row.Reasons = append(row.Reasons, name+": declaration removed")
			case after[name] == "":
				if row.Status == "compatible" {
					row.Status = "unknown"
				}
				row.Reasons = append(row.Reasons, name+": unsupported or external declaration")
			case before[name] != after[name]:
				row.Status = "change_required"
				row.Reasons = append(row.Reasons, fmt.Sprintf("%s: %s -> %s", name, before[name], after[name]))
			}
		}
		if r.Parent != "" && states[r.Parent] != "compatible" {
			if row.Status == "compatible" {
				row.Status = "unknown"
			}
			row.Reasons = append(row.Reasons, "parent requires review: "+r.Parent)
		}
		if row.Status == "compatible" {
			matched.Resources = append(matched.Resources, r)
		}
		states[r.Type] = row.Status
		decisions = append(decisions, row)
	}
	if len(matched.Resources) > 0 {
		_, probeErr := renderHandleUnit(ctx, candidate, target, matched, next)
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		for i := range decisions {
			d := &decisions[i]
			if d.Status != "compatible" {
				continue
			}
			if probeErr != nil {
				d.Status = "unknown"
				d.Reasons = []string{"candidate contract probe failed: " + probeErr.Error()}
			} else {
				d.Reasons = []string{"acquire and release signatures match, candidate C assertions passed"}
			}
		}
	}
	return affectedHandles(plan, functions), decisions, nil
}
