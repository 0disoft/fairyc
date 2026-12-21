package interfacereview

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/target"
)

const (
	Compatible   = "compatible"
	Manual       = "manual"
	Incompatible = "incompatible"
)

type Verdict struct {
	Status string `json:"status"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}
type Decision struct {
	CallSite
	Verdict
}
type CallerReport struct {
	Schema    string     `json:"schema"`
	Provider  string     `json:"provider"`
	Status    string     `json:"status"`
	Reason    string     `json:"reason,omitempty"`
	Decisions []Decision `json:"decisions"`
}

func review(path, why string) Verdict             { return Verdict{Status: Manual, Path: path, Reason: why} }
func conflict(path, why, old, new string) Verdict { return Verdict{Incompatible, path, why, old, new} }
func passed() Verdict {
	return Verdict{Status: Compatible, Path: "call", Reason: "input, result and cleanup obligations preserved"}
}

type evidenceIndex struct {
	items     map[Endpoint]moduleinterface.Item
	relations map[Endpoint][]hir.ResultRelation
	foreign   map[Endpoint]hir.BoundaryContract
	edges     map[Endpoint][]Endpoint
	layouts   map[string][]moduleinterface.Item
	target    string
}

func index(s CallerEvidence, uid string) (*evidenceIndex, string) {
	if s.Schema != CallerSchema || s.Encoding != moduleinterface.BoundaryEncoding || s.Root == "" || s.Packages[s.Root].ID == "" || s.Calls == nil || s.Digest == "" || s.Digest != s.checksum() {
		return nil, "missing or inconsistent caller evidence"
	}
	p, ok := s.Packages[uid]
	if !ok {
		return nil, "provider identity or feature selection differs"
	}
	id, err := moduleinterface.BoundaryID(p.Descriptor)
	if err != nil || id != p.ID {
		return nil, "missing or inconsistent v7 descriptor"
	}
	x := &evidenceIndex{items: map[Endpoint]moduleinterface.Item{}, relations: map[Endpoint][]hir.ResultRelation{}, foreign: map[Endpoint]hir.BoundaryContract{}, edges: map[Endpoint][]Endpoint{}, layouts: map[string][]moduleinterface.Item{}}
	for _, m := range p.Descriptor.Modules {
		var b hir.BoundaryEvidence
		if json.Unmarshal([]byte(m.Boundary), &b) != nil || b.Contracts == nil || b.Relations == nil {
			return nil, "missing module evidence"
		}
		if _, ok := target.LookupForCheck(target.ID(b.Target)); !ok || (x.target != "" && x.target != b.Target) {
			return nil, "unknown or mixed targets"
		}
		x.target = b.Target
		for _, item := range m.Items {
			if item.Kind != "function" && item.Kind != "foreign-function" {
				x.layouts[m.Path] = append(x.layouts[m.Path], item)
				continue
			}
			key := Endpoint{uid, m.Path, item.Name, item.Kind == "foreign-function"}
			if _, ok := x.items[key]; ok {
				return nil, "ambiguous provider function"
			}
			x.items[key] = item
		}
		for _, r := range b.Relations {
			k := Endpoint{uid, m.Path, r.Function, false}
			x.relations[k] = append(x.relations[k], r)
		}
		for _, c := range b.Contracts {
			k := Endpoint{uid, m.Path, c.Symbol, true}
			if _, ok := x.foreign[k]; ok {
				return nil, "ambiguous foreign symbol"
			}
			x.foreign[k] = c
		}
	}
	for _, site := range s.Calls {
		x.edges[site.Caller] = append(x.edges[site.Caller], site.Callee)
	}
	return x, ""
}

func CompareCallers(before, after CallerEvidence) CallerReport {
	return compareProvider(before, after, after.Root, before.Calls)
}

func compareProvider(before, after CallerEvidence, uid string, sites []CallSite) CallerReport {
	r := CallerReport{Schema: "fairyc.caller-compatibility/v1", Provider: uid, Status: Manual, Decisions: []Decision{}}
	a, why := index(before, uid)
	if why != "" {
		r.Reason = why
		return r
	}
	b, why := index(after, uid)
	if why != "" {
		r.Reason = why
		return r
	}
	switch {
	case a.target != b.target:
		r.Reason = "provider target differs"
	case before.SDK != after.SDK:
		r.Reason = "SDK evidence differs"
	case !reflect.DeepEqual(a.layouts, b.layouts) || !reflect.DeepEqual(before.Packages[uid].Descriptor.StateLayouts, after.Packages[uid].Descriptor.StateLayouts):
		r.Reason = "public layout evidence differs"
	}
	cache := map[Endpoint]Verdict{}
	for _, site := range sites {
		k := site.Callee
		if k.Package != uid || (!k.Foreign && site.Caller.Package == uid) {
			continue
		}
		v, ok := cache[k]
		if !ok || len(site.OwnerSlots) > 0 {
			if r.Reason != "" {
				v = review("provider", r.Reason)
			} else {
				v = compareEndpoint(a, b, k, site.OwnerSlots)
			}
			if len(site.OwnerSlots) == 0 {
				cache[k] = v
			}
		}
		if len(r.Decisions) == 0 || v.Status == Incompatible || v.Status == Manual && r.Status == Compatible {
			r.Status = v.Status
		}
		r.Decisions = append(r.Decisions, Decision{site, v})
	}
	if len(r.Decisions) == 0 && r.Reason == "" {
		r.Reason = "no recorded calls to this provider"
	}
	return r
}

func compareEndpoint(a, b *evidenceIndex, k Endpoint, owners []int) Verdict {
	if !k.Foreign {
		old, ok := a.items[k]
		next, found := b.items[k]
		if !ok || !found {
			return review("function", "missing public function evidence")
		}
		if old.Unsafe || next.Unsafe {
			return review("function", "unsafe boundary requires review")
		}
		if strings.HasPrefix(old.BorrowOrigin, "DependsOn(") {
			old.BorrowOrigin = ""
		}
		if strings.HasPrefix(next.BorrowOrigin, "DependsOn(") {
			next.BorrowOrigin = ""
		}
		if old.BorrowOrigin != next.BorrowOrigin {
			return review("result", "borrow origin differs")
		}
		for _, effect := range next.Effects {
			if !slices.Contains(old.Effects, effect) {
				return conflict("effects", "additional caller effect required", fmt.Sprint(old.Effects), fmt.Sprint(next.Effects))
			}
		}
		old.Effects, next.Effects = nil, nil
		if !reflect.DeepEqual(old, next) {
			return review("signature", "signature, effects or call requirements differ")
		}
		prior := map[string]hir.ResultRelation{}
		for _, r := range a.relations[k] {
			prior[r.Path] = r
		}
		for _, r := range b.relations[k] {
			previous := prior[r.Path]
			if previous.Origin != r.Origin {
				return review(r.Path, "borrow evidence differs")
			}
			for _, slot := range r.Parents {
				if !slices.ContainsFunc(previous.Parents, func(old int) bool {
					return slot == old || old >= 0 && slot >= 0 && old < len(owners) && slot < len(owners) && owners[old] == owners[slot]
				}) {
					return conflict(r.Path, "additional live parent required", fmt.Sprint(previous.Parents), fmt.Sprint(r.Parents))
				}
			}
			delete(prior, r.Path)
		}
		if len(prior) > 0 {
			return review("result", "previous result path has no replacement evidence")
		}
	}
	left, ok := a.reachable(k)
	right, found := b.reachable(k)
	if !ok || !found {
		return review("calls", "unresolved, external or indirect call path")
	}
	pending := Verdict{}
	if !slices.Equal(left, right) {
		pending = review("calls", "reachable foreign declarations differ")
	}
	for _, f := range left {
		v := compareContract(a.foreign[f], b.foreign[f])
		if v.Status == Incompatible {
			return v
		}
		if v.Status == Manual && pending.Status == "" {
			pending = v
		}
	}
	if pending.Status != "" {
		return pending
	}
	return passed()
}

// Traverse private helpers once per requested entry, including recursive cycles
// and cleanup links that do not appear as calls in the acquiring function.
func (x *evidenceIndex) reachable(start Endpoint) ([]Endpoint, bool) {
	seen := map[Endpoint]bool{}
	todo := []Endpoint{start}
	var result []Endpoint
	for len(todo) > 0 {
		k := todo[0]
		todo = todo[1:]
		if seen[k] {
			continue
		}
		seen[k] = true
		if k.Package != start.Package {
			return nil, false
		}
		if !k.Foreign {
			todo = append(todo, x.edges[k]...)
			continue
		}
		c, ok := x.foreign[k]
		if !ok {
			return nil, false
		}
		result = append(result, k)
		for _, r := range c.Rules {
			if r.Release == "" {
				continue
			}
			matches := 0
			for key, other := range x.foreign {
				if other.Link == r.Release {
					todo = append(todo, key)
					matches++
				}
			}
			if matches != 1 {
				return nil, false
			}
		}
	}
	slices.SortFunc(result, func(a, b Endpoint) int { return strings.Compare(a.Module+"::"+a.Name, b.Module+"::"+b.Name) })
	return result, true
}

func compareContract(a, b hir.BoundaryContract) Verdict {
	if a.Link == "" || a.Link != b.Link || a.Result != b.Result || !slices.Equal(a.Parameters, b.Parameters) {
		return review(a.Symbol, "C link or ABI signature differs")
	}
	if a.Source != "declaration" || b.Source != a.Source || a.Reason != "" || b.Reason != "" || a.Rules == nil || b.Rules == nil {
		return review(a.Link, "incomplete or unverified C ownership evidence")
	}
	// Expand unconditional rules on both edges so a changed failure obligation
	// is reported at the failing status, even if the success behavior agrees.
	edges := []string{"always"}
	conditional := func(r hir.BoundaryRule) bool { return r.Condition != "always" }
	if slices.ContainsFunc(a.Rules, conditional) || slices.ContainsFunc(b.Rules, conditional) {
		edges = []string{"status-zero", "status-nonzero"}
	}
	for _, edge := range edges {
		project := func(c hir.BoundaryContract) map[int]string {
			slots := map[int]string{}
			for _, r := range c.Rules {
				if r.Condition == "always" || r.Condition == edge {
					slots[r.Slot] = r.Obligation
					if r.Release != "" {
						slots[r.Slot] += " via " + r.Release
					}
				}
			}
			return slots
		}
		left, right := project(a), project(b)
		for i := 0; i <= len(a.Parameters); i++ {
			if left[i] == right[i] {
				continue
			}
			path := fmt.Sprintf("%s.parameter[%d].%s", a.Link, i, edge)
			if i == len(a.Parameters) {
				path = a.Link + ".result." + edge
			}
			if left[i] == "" || right[i] == "" {
				return review(path, "missing ownership rule")
			}
			return conflict(path, "ownership or cleanup changed", left[i], right[i])
		}
	}
	return passed()
}
