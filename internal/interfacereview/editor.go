package interfacereview

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const MaxCallerBytes = 32 << 20

// DecodeCallerEvidence accepts the CLI's canonical field order. Missing,
// duplicated or unknown fields must never establish compatibility.
func DecodeCallerEvidence(data []byte) (CallerEvidence, error) {
	var s CallerEvidence
	if len(data) > MaxCallerBytes || json.Unmarshal(data, &s) != nil {
		return CallerEvidence{}, fmt.Errorf("expected a caller snapshot up to 32 MiB")
	}
	var compact bytes.Buffer
	encoded, err := json.Marshal(s)
	if err != nil || json.Compact(&compact, data) != nil || !bytes.Equal(compact.Bytes(), encoded) {
		return CallerEvidence{}, nil
	}
	return s, nil
}

// ReviewCurrent uses the baseline for provider contracts only. Locations and
// alias slots belong to the current verified overlay, never the old call list.
func ReviewCurrent(ctx context.Context, baseline CallerEvidence, w workspaceloader.Workspace, checked compiler.Result) map[hir.Span]Verdict {
	type group struct {
		sites []CallSite
		spans []hir.Span
	}
	groups := map[string]*group{}
	out := map[hir.Span]Verdict{}
	record := func(span hir.Span, v Verdict) {
		if prev, ok := out[span]; ok && prev != v {
			v = review("call", "ambiguous call at this location")
		}
		out[span] = v
	}
	current, err := checkedCallers(w, checked, map[hir.SymbolID]Endpoint{}, func(site CallSite, span hir.Span) {
		uid := site.Callee.Package
		if uid == "" {
			record(span, review("calls", "unresolved, external or indirect call path"))
			return
		}
		if uid == site.Caller.Package && !site.Callee.Foreign {
			return
		}
		g := groups[uid]
		if g == nil {
			g = &group{}
			groups[uid] = g
		}
		g.sites = append(g.sites, site)
		g.spans = append(g.spans, span)
	})
	if err != nil || baseline.Root != current.Root {
		return nil
	}
	for uid, g := range groups {
		if ctx.Err() != nil {
			return nil
		}
		r := compareProvider(baseline, current, uid, g.sites)
		for i, span := range g.spans {
			if len(r.Decisions) != len(g.sites) {
				record(span, review("provider", r.Reason))
				continue
			}
			record(span, r.Decisions[i].Verdict)
		}
	}
	return out
}
