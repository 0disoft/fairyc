package semantic

import (
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
)

// Paths end at a resource. Every remaining argument names a shared parent.
func (a *analyzer) addParentPath(fn *hir.Function, sym *symbol, attr ast.Attribute) bool {
	if len(sym.parentSlots) > 0 && len(sym.parentPaths) == 0 {
		return false
	}
	typ, args := fn.ResultType, attr.Arguments
	path := "result"
	for {
		success, failure, ok := hir.ResultElements(typ)
		if !ok {
			break
		}
		if len(args) == 0 {
			return false
		}
		switch args[0].Raw {
		case resultVariantOK:
			typ = success
		case resultVariantErr:
			typ = failure
		default:
			return false
		}
		path += "." + args[0].Raw
		args = args[1:]
	}
	if path == "result" || a.resourceTypes[typ] == nil || len(args) == 0 {
		return false
	}
	for _, p := range sym.parentPaths {
		if p.Path == path {
			return false
		}
	}
	relation := hir.ResultRelation{Function: fn.Name, Path: path}
	for _, arg := range args {
		found := false
		for i, p := range fn.Parameters {
			elem, mut, borrow := hir.BorrowElement(p.Type)
			if p.Name == arg.Raw && !p.Mutable && borrow && !mut && a.resourceTypes[elem] != nil && !slices.Contains(relation.Parents, i) {
				relation.Parents = append(relation.Parents, i)
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	sym.parentPaths = append(sym.parentPaths, relation)
	slices.SortFunc(sym.parentPaths, func(x, y hir.ResultRelation) int { return strings.Compare(x.Path, y.Path) })
	var labels []string
	sym.parentSlots = nil
	for _, r := range sym.parentPaths {
		var slots []string
		for _, slot := range r.Parents {
			slots = append(slots, strconv.Itoa(slot))
			if !slices.Contains(sym.parentSlots, slot) {
				sym.parentSlots = append(sym.parentSlots, slot)
			}
		}
		labels = append(labels, r.Path+"="+strings.Join(slots, ","))
	}
	fn.BorrowOrigin = "DependsOn(" + strings.Join(labels, "|") + ")"
	return true
}

type resultOwner struct {
	path  string
	owner *symbol
}

func (a *analyzer) attachParents(child *symbol, owners []*symbol) *[]*symbol {
	if len(owners) == 0 {
		return nil
	}
	if a.dependentChildren == nil {
		a.dependentChildren = make(map[*symbol][]*symbol)
	}
	for _, parent := range owners {
		a.dependentChildren[parent] = append(a.dependentChildren[parent], child)
	}
	return &owners
}

// A switch consumes the entire input. Only the selected payload survives,
// and any further nested tags remain unresolved until their own switch.
func (a *analyzer) payloadParents(paths []resultOwner, tag string, child *symbol) *[]*symbol {
	var owners []*symbol
	for _, p := range paths {
		if rest, ok := strings.CutPrefix(p.path, "."+tag); ok {
			if rest != "" {
				child.resultOwners = append(child.resultOwners, resultOwner{rest, p.owner})
			}
			if !slices.Contains(owners, p.owner) {
				owners = append(owners, p.owner)
			}
		}
	}
	return a.attachParents(child, owners)
}

// ParentCall keys an observed argument equivalence by checked function and
// call extent. Only equal, known shared owners can discharge a changed slot.
type ParentCall struct {
	Caller, Callee hir.SymbolID
	Start, End     int
}

func (a *analyzer) observeParentCall(e *ast.Expression, fn *symbol, args []*ast.Expression, env resourceEnvironment) {
	if !a.observeOwnership || a.resourceCaller == nil {
		return
	}
	slots := make([]int, len(args))
	first := map[*symbol]int{}
	repeated := false
	for i, arg := range args {
		slots[i] = i
		if owner := a.sharedOwner(arg, env); owner != nil {
			if prior, ok := first[owner]; ok {
				slots[i] = prior
				repeated = true
			} else {
				first[owner] = i
			}
		}
	}
	if !repeated {
		return
	}
	if a.parentCalls == nil {
		a.parentCalls = map[ParentCall][]int{}
	}
	a.parentCalls[ParentCall{a.resourceCaller.id, fn.id, e.Span.StartByte, e.Span.EndByte}] = slots
}
