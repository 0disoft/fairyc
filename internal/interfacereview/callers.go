package interfacereview

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const CallerSchema = "fairyc.caller-evidence/v1"

type CallerEvidence struct {
	Schema   string              `json:"schema"`
	Encoding string              `json:"encoding"`
	Root     string              `json:"root"`
	SDK      string              `json:"sdk,omitempty"`
	Packages map[string]Provider `json:"packages"`
	Calls    []CallSite          `json:"calls"`
	Digest   string              `json:"digest"`
}
type Provider struct {
	ID         string                     `json:"id"`
	Descriptor moduleinterface.Descriptor `json:"descriptor"`
}
type Endpoint struct {
	Package string `json:"package"`
	Module  string `json:"module"`
	Name    string `json:"name"`
	Foreign bool   `json:"foreign,omitempty"`
}
type CallSite struct {
	Caller     Endpoint `json:"caller"`
	Source     string   `json:"source"`
	Offset     int      `json:"offset"`
	Callee     Endpoint `json:"callee"`
	OwnerSlots []int    `json:"ownerSlots,omitempty"`
}

// Bind the call inventory to the descriptors, including private helper edges.
// This detects damaged snapshots, not forged input.
func (s CallerEvidence) checksum() string {
	s.Digest = ""
	data, err := json.Marshal(s)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("sha256-%x", sha256.Sum256(data))
}

func CaptureCallers(ctx context.Context, root string) (CallerEvidence, error) {
	s := CallerEvidence{Schema: CallerSchema, Encoding: moduleinterface.BoundaryEncoding, Packages: map[string]Provider{}, Calls: []CallSite{}}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return s, err
	}
	checked, err := workspacecompiler.CheckContext(semantic.WithOwnershipUses(ctx), w)
	if err != nil {
		return s, err
	}
	if !checked.Verified {
		return s, fmt.Errorf("caller evidence requires a verified language 23 workspace")
	}
	coords, err := w.PackageCoordinates()
	if err != nil {
		return s, err
	}
	pkgs, err := w.SemanticPackages()
	if err != nil {
		return s, err
	}
	rootID, err := w.RootPackageID()
	if err != nil {
		return s, err
	}
	names := map[hir.PackageID]string{}
	for _, p := range pkgs {
		if p.SourceKind == workspaceloader.SourceKindSDK {
			s.SDK = p.Source.String()
			continue
		}
		if p.SourceKind != workspaceloader.SourceKindLocal {
			continue
		}
		uid := p.PackageUID
		if len(p.Features) > 0 {
			uid += "[" + strings.Join(p.Features, ",") + "]"
		}
		if _, ok := s.Packages[uid]; ok {
			return s, fmt.Errorf("ambiguous package %s", uid)
		}
		if p.ID == rootID {
			s.Root = uid
		}
		names[p.ID] = uid
		d, err := moduleinterface.Extract(checked.Semantic.HIR, p.ID, coords)
		if err != nil {
			return s, err
		}
		id, err := moduleinterface.BoundaryID(d)
		if err != nil {
			return s, err
		}
		s.Packages[uid] = Provider{id, d}
	}
	if s.Root == "" {
		return s, fmt.Errorf("missing local root")
	}
	symbols := map[hir.SymbolID]Endpoint{}
	for _, m := range checked.Semantic.HIR.Modules {
		uid := names[m.Package]
		if uid == "" {
			continue
		}
		for _, f := range m.ForeignFunctions {
			symbols[f.Symbol] = Endpoint{uid, m.Path, f.Name, true}
		}
		for _, f := range m.Functions {
			symbols[f.Symbol] = Endpoint{uid, m.Path, f.Name, false}
		}
	}
	for _, f := range checked.MIR.Functions {
		caller, ok := symbols[f.Symbol]
		if !ok {
			continue
		}
		for _, b := range f.Blocks {
			t := b.Terminator
			if t.Kind != mir.TerminatorCall && t.Kind != mir.TerminatorClosureCall {
				continue
			}
			// Unresolved, indirect and SDK calls remain explicit gaps in the graph.
			to := symbols[t.Callee]
			if t.Kind == mir.TerminatorClosureCall {
				to = Endpoint{}
			}
			slots := checked.Semantic.ParentCalls[semantic.ParentCall{Caller: f.Symbol, Callee: t.Callee, Start: t.Span.StartByte, End: t.Span.EndByte}]
			s.Calls = append(s.Calls, CallSite{caller, t.Span.Source, t.Span.StartByte, to, slots})
		}
	}
	slices.SortStableFunc(s.Calls, func(a, b CallSite) int {
		if a.Caller.Package != b.Caller.Package {
			return strings.Compare(a.Caller.Package, b.Caller.Package)
		}
		if a.Source != b.Source {
			return strings.Compare(a.Source, b.Source)
		}
		return a.Offset - b.Offset
	})
	s.Digest = s.checksum()
	return s, nil
}
