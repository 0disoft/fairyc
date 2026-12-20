package cli

import (
	"context"
	"strings"

	"github.com/0disoft/fairyc/internal/bindingreport"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type bindingSource struct {
	Navigation *bindingreport.Navigation `json:"navigation,omitempty"`
	Package    string                    `json:"package,omitempty"`
	Module     string                    `json:"module"`
	Verified   bool                      `json:"sourceVerified"`
	Reason     string                    `json:"reason,omitempty"`
	Resources  []resourceSites           `json:"resources"`
}
type resourceSites struct {
	Resource string        `json:"resource"`
	Status   string        `json:"status"`
	Reason   string        `json:"reason,omitempty"`
	Calls    []bindingCall `json:"calls"`
	Paths    []reviewPath  `json:"paths,omitempty"`
	Exits    []reviewExit  `json:"cleanupExits"`
}
type bindingCall struct {
	Role   string         `json:"role"`
	Caller string         `json:"caller"`
	At     reviewLocation `json:"at"`
}

func reviewBindingSource(ctx context.Context, root, module string, decisions []cdriver.ContractDecision, inputs []bindingreport.Input) *bindingSource {
	result := &bindingSource{Module: module, Resources: []resourceSites{}}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		result.Reason = err.Error()
		return result
	}
	id, err := w.RootPackageID()
	if err != nil {
		result.Reason = err.Error()
		return result
	}
	pkg, _ := w.Package(".")
	result.Package = pkg.Manifest.Package.UID
	checked, err := workspacecompiler.CheckContext(semantic.WithOwnershipUses(semantic.WithFFIPaths(ctx)), w)
	if err != nil {
		result.Reason = err.Error()
		return result
	}
	if !checked.Verified {
		result.Reason = "workspace not verified, run fairyc check"
		return result
	}
	for _, m := range checked.Semantic.HIR.Modules {
		if m.Package != id || m.Path != module {
			continue
		}
		if len(inputs) > 0 {
			digest, e := bindingreport.WorkspaceDigest(w)
			if e != nil {
				result.Reason = e.Error()
				return result
			}
			result.Navigation = &bindingreport.Navigation{Workspace: digest, Inputs: inputs}
		}
		result.Verified = true
		for _, d := range decisions {
			result.Resources = append(result.Resources, resolveResourceSites(checked, m, d.HandleImpact))
		}
		return result
	}
	result.Reason = "root module unavailable"
	return result
}

// Only a direct factory-to-acquire and drop-to-release pair establishes
// the source mapping. Report other owners of that exact nominal type too.
func resolveResourceSites(checked compiler.Result, m hir.Module, h cdriver.HandleImpact) resourceSites {
	r := resourceSites{Resource: h.Resource, Status: "unknown", Calls: []bindingCall{}, Exits: []reviewExit{}}
	var owner hir.Resource
	for _, v := range m.Resources {
		if v.Name == h.Resource {
			owner = v
		}
	}
	if owner.Name == "" {
		r.Reason = "resource not found in module"
		return r
	}
	factory, acquire, release := hir.NoSymbol, hir.NoSymbol, hir.NoSymbol
	for _, fn := range m.Functions {
		if fn.Name != h.Factory || fn.OwnerType != (hir.Type{}) {
			continue
		}
		typ := fn.ResultType
		if desc := typ.Descriptor(); desc.Kind == hir.TypeKindResult {
			typ = desc.Element
		}
		if typ == owner.Type {
			factory = fn.Symbol
		}
	}
	for _, fn := range m.ForeignFunctions {
		slots := strings.Split(fn.Ownership, ",")
		switch fn.LinkName {
		case h.Acquire:
			i := len(fn.Parameters)
			if h.Output != "owned" {
				i--
			}
			if i >= 0 && i < len(slots) && slots[i] == h.Output {
				acquire = fn.Symbol
			}
		case h.Release:
			if slots[0] == h.Consume {
				release = fn.Symbol
			}
		}
	}
	if factory == hir.NoSymbol || acquire == hir.NoSymbol || release == hir.NoSymbol {
		r.Reason = "factory result or foreign ownership annotations do not match"
		return r
	}
	acquisitions := map[hir.Span]bool{}
	var opened, closed bool
	for _, fn := range checked.MIR.Functions {
		pkg, _ := fn.Span.SourceFile()
		if pkg != m.Package {
			continue
		}
		for _, block := range fn.Blocks {
			t := block.Terminator
			if t.Kind != mir.TerminatorCall {
				continue
			}
			role := ""
			switch t.Callee {
			case factory:
				role = "factory"
			case acquire:
				role = "acquire"
				if fn.Symbol == factory {
					opened = true
					acquisitions[t.Span] = true
				}
			case release:
				role = "release"
				closed = closed || fn.Symbol == owner.DropSymbol
			default:
				continue
			}
			r.Calls = append(r.Calls, bindingCall{role, fn.Name, reviewAt(t.Span)})
		}
	}
	if !opened || !closed {
		r.Reason = "direct acquisition or cleanup call not established"
		return r
	}
	r.Status = "mapped"
	review := newReview(m.Path, true)
	for _, p := range checked.Semantic.FFIPaths {
		if p.Package != m.Package || p.Module != m.Path {
			continue
		}
		if (p.Kind == "acquisition" && acquisitions[p.At]) || (p.Kind == "cleanup" && strings.HasPrefix(p.Name, h.Resource+".")) {
			review.addPath(p)
		}
	}
	r.Paths = review.Paths
	review.addExits(checked.MIR, checked.Semantic.OwnershipUses, func(fn *mir.Function) bool {
		pkg, _ := fn.Span.SourceFile()
		if pkg != m.Package {
			return false
		}
		for _, local := range fn.Resources {
			if local.Type == owner.Type {
				return true
			}
		}
		return false
	}, nil)
	r.Exits = append(r.Exits, review.CleanupExits...)
	return r
}
