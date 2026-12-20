package semantic

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// Propagate missing evidence backwards, including recursive private helpers.
// Package IDs are workspace-local and never become public contract keys.
func (a *analyzer) checkPublicContracts(pkg *hir.Package, files []File) {
	sdk := map[hir.PackageID]bool{}
	targets := map[moduleKey]string{}
	for _, f := range files {
		targets[moduleKey{f.Package, f.Module.Path}] = f.Module.TargetID
		if f.BundledSDK {
			sdk[f.Package] = true
		}
	}
	byID := map[hir.SymbolID]*symbol{}
	for _, s := range a.foreignFunctions {
		byID[s.id] = s
	}
	for _, s := range a.functions {
		byID[s.id] = s
	}
	links := map[hir.SymbolID]string{}
	for _, m := range pkg.Modules {
		for _, f := range m.ForeignFunctions {
			links[f.Symbol] = f.LinkName
		}
	}
	reasons := map[hir.SymbolID]string{}
	reverse := map[hir.SymbolID][]hir.SymbolID{}
	var queue []hir.SymbolID
	fail := func(id hir.SymbolID, why string) {
		if reasons[id] == "" {
			reasons[id] = why
			queue = append(queue, id)
		}
	}
	for i := range pkg.Modules {
		m := &pkg.Modules[i]
		evidence := &hir.BoundaryEvidence{Contracts: []hir.BoundaryContract{}, Relations: []hir.ResultRelation{}}
		m.Boundary = evidence
		evidence.Target = targets[moduleKey{m.Package, m.Path}]
		for _, fn := range m.ForeignFunctions {
			s := byID[fn.Symbol]
			if s == nil {
				a.addUnsupportedRecord(Unsupported{Span: fn.Span, Feature: "missing foreign declaration identity"})
				continue
			}
			release := ""
			if r := s.release; r != nil {
				release = links[r.id]
				if !s.ownership.Acquires() || len(r.ownership.Slots) != 2 || !r.ownership.Slots[0].Consumes() || release == "" {
					a.addUnsupportedRecord(Unsupported{Span: fn.Span, Feature: "@ffi_release requires an acquiring declaration and a single-handle C consumer"})
				}
			}
			c := hir.BoundaryContract{Symbol: fn.Name, Link: fn.LinkName, Source: "declaration", Rules: hir.BoundaryRules(s.ownership, release)}
			c.Parameters = []string{}
			for _, param := range fn.Parameters {
				c.Parameters = append(c.Parameters, param.Type.String())
			}
			c.Result = fn.ResultType.String()
			switch {
			case sdk[m.Package]:
				c.Source = "sdk-assumption"
				if fn.Ownership == "unchecked" {
					c.Reason = "trusted SDK runtime"
					switch fn.LinkName {
					case "malloc", "aligned_alloc":
						slots := make([]hir.OwnershipMode, len(fn.Parameters)+1)
						slots[len(fn.Parameters)] = hir.Owned
						c.Rules = hir.BoundaryRules(hir.OwnershipContract{Slots: slots}, "free")
						c.Reason = ""
					case "free":
						c.Rules = hir.BoundaryRules(hir.OwnershipContract{Slots: []hir.OwnershipMode{hir.Consume, ""}}, "")
						c.Reason = ""
					}
				}
			case s.ownership.Unchecked:
				c.Reason = "unchecked"
			case slices.Contains(s.ownership.Slots, hir.Retain):
				c.Reason = "unbounded retention"
			case s.ownership.Acquires() && release == "":
				c.Reason = "missing @ffi_release"
			case len(s.ownership.Slots) > 0 && s.ownership.Slots[len(fn.Parameters)] == hir.Borrow:
				c.Reason = "borrowed C result has no proven origin"
			}
			if c.Reason != "" && !sdk[m.Package] {
				fail(s.id, fn.Name+": "+c.Reason)
			}
			evidence.Contracts = append(evidence.Contracts, c)
		}
		slices.SortFunc(evidence.Contracts, func(a, b hir.BoundaryContract) int { return strings.Compare(a.Symbol, b.Symbol) })
		if sdk[m.Package] {
			continue
		}
		for _, fn := range m.Functions {
			s := byID[fn.Symbol]
			if fn.Public && !fn.Unsafe {
				if _, _, raw := hir.RawPointerElement(fn.ResultType); raw {
					fail(fn.Symbol, "raw result requires an unsafe function or resource wrapper")
				}
				if s != nil && len(s.parentPaths) > 0 {
					evidence.Relations = append(evidence.Relations, s.parentPaths...)
				} else if s != nil && len(s.parentSlots) > 0 {
					path := "result"
					if _, _, ok := hir.ResultElements(fn.ResultType); ok {
						path = "result.ok"
					}
					evidence.Relations = append(evidence.Relations, hir.ResultRelation{Function: fn.Name, Path: path, Parents: slices.Clone(s.parentSlots)})
				} else if fn.BorrowOrigin != "" {
					evidence.Relations = append(evidence.Relations, hir.ResultRelation{Function: fn.Name, Path: "result", Origin: fn.BorrowOrigin})
				}
			}
			if s == nil || s.function == nil {
				continue
			}
			var inv flowInventory
			inv.collectBlock(s.function.Body)
			for _, e := range inv.expressions {
				callee := a.resolved[e]
				if e.Kind == syntax.KindCall {
					callee = a.callableForCall(e)
					if callee != nil && s.forwardedCall != e && s.kind != "resource-drop" && len(e.Children) > 0 {
						for j, arg := range e.Children[1:] {
							if j < len(callee.ownership.Slots) && callee.ownership.Slots[j].Consumes() && !a.reviewedTransfers[arg] {
								fail(s.id, callee.name+": unproven handle transfer")
							}
						}
					}
				}
				if callee != nil && (callee.foreign != nil || callee.function != nil) {
					reverse[callee.id] = append(reverse[callee.id], s.id)
				}
			}
		}
		slices.SortStableFunc(evidence.Relations, func(x, y hir.ResultRelation) int { return strings.Compare(x.Function, y.Function) })
	}
	for _, p := range a.ffiPaths {
		if !sdk[p.Package] && p.Kind == "cleanup" && p.Status != "verified" {
			a.addUnsupportedRecord(Unsupported{Span: p.At, Feature: fmt.Sprintf("incomplete resource cleanup %s: %s", p.Name, p.Status)})
		}
	}
	for i := 0; i < len(queue); i++ {
		id := queue[i]
		for _, caller := range reverse[id] {
			fail(caller, reasons[id])
		}
	}
	for _, m := range pkg.Modules {
		if sdk[m.Package] {
			continue
		}
		for _, fn := range m.Functions {
			if (!fn.Public || fn.Unsafe) && fn.DropGlueFor == hir.ParseType("") {
				continue
			}
			if why := reasons[fn.Symbol]; why != "" {
				a.addUnsupportedRecord(Unsupported{Span: fn.Span, Feature: "language 23 safe boundary " + fn.Name + " reaches " + why})
			}
		}
	}
}
