package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"github.com/0disoft/fairyc/internal/atlasmap"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type registryEffectDelta struct {
	Schema   string                `json:"schema"`
	Before   atlasmap.EffectReview `json:"before"`
	After    atlasmap.EffectReview `json:"after"`
	Added    []string              `json:"added"`
	Removed  []string              `json:"removed"`
	Decision string                `json:"decision"`
	Reasons  []string              `json:"reasons"`
}

// Inspect the already acquired graphs. Reopening the workspace here could
// compare a different dependency tree from the one bound to the review.
func reviewUpdateEffects(ctx context.Context, before, after workspaceloader.Workspace, uid string, stderr io.Writer) (*registryEffectDelta, int) {
	var reports [2]atlasmap.EffectReview
	for i, workspace := range []workspaceloader.Workspace{before, after} {
		var checked compiler.Result
		prepared, code := prepareLoadedAtlasWorkspace(ctx, workspace, [sha256.Size]byte{}, stderr, atlasmap.LogicalSchemaV3, &checked)
		if code != ExitSuccess {
			return nil, code
		}
		report, err := prepared.effects(checked, uid, "")
		if err != nil {
			return nil, packageFailure(stderr, err)
		}
		reports[i] = report
	}
	delta := compareReviewEffects(reports[0], reports[1])
	data, err := json.Marshal(delta)
	if err != nil {
		return nil, internalError(stderr)
	}
	if len(data) > 4<<20 {
		return nil, packageFailure(stderr, fmt.Errorf("effect comparison exceeds 4 MiB"))
	}
	return &delta, ExitSuccess
}

func compareReviewEffects(before, after atlasmap.EffectReview) registryEffectDelta {
	delta := registryEffectDelta{Schema: "fairyc.registry-effect-delta/v1", Before: before, After: after, Decision: "pass", Reasons: []string{}, Added: []string{}, Removed: []string{}}
	for _, name := range after.ReachableEffects {
		if !slices.Contains(before.ReachableEffects, name) {
			delta.Added = append(delta.Added, name)
			delta.Reasons = append(delta.Reasons, "added:"+name)
		}
	}
	for _, name := range before.ReachableEffects {
		if !slices.Contains(after.ReachableEffects, name) {
			delta.Removed = append(delta.Removed, name)
		}
	}
	if len(delta.Added) > 0 {
		delta.Decision = "deny"
	}
	if before.State != "bounded" || after.State != "bounded" {
		if len(delta.Added) == 0 {
			delta.Decision = "unknown"
		}
		for _, side := range []struct {
			name   string
			report atlasmap.EffectReview
		}{{"before", before}, {"after", after}} {
			if len(side.report.ExternalCalls) != 0 {
				delta.Reasons = append(delta.Reasons, side.name+":external-ffi")
			}
			for _, reason := range side.report.Omissions {
				delta.Reasons = append(delta.Reasons, side.name+":"+reason)
			}
		}
	}
	return delta
}
