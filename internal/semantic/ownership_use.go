package semantic

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
)

type OwnerEdge struct {
	Symbol      hir.SymbolID
	Name        string
	Declaration hir.Span
}

func (u OwnershipUse) SameEvent(v OwnershipUse) bool {
	a, b := u.Owners, v.Owners
	u.Owners = nil
	v.Owners = nil
	if u != v {
		return false
	}
	if a == nil || b == nil {
		return a == b
	}
	return slices.Equal(*a, *b)
}

// OwnershipUse describes a single token before its operation, without
// retaining snapshots of unrelated locals in the editor.
type OwnershipUse struct {
	Branch               string
	Owners               *[]OwnerEdge
	At, Declaration      hir.Span
	Name, Parent, Action string
	State                ResourceState
	Unchecked            bool
}

type ownershipKey struct{}

func WithOwnershipUses(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownershipKey{}, true)
}

func (a *analyzer) recordUse(at hir.Span, value *symbol, state resourceValueState, mode resourceUse) {
	if !a.observeOwnership {
		return
	}
	fact := OwnershipUse{At: at, Branch: a.ownerBranch, Declaration: state.declaration, Name: value.name, State: state.state}
	if state.parents != nil {
		var names []string
		var edges []OwnerEdge
		for _, p := range *state.parents {
			names = append(names, p.name)
			edges = append(edges, OwnerEdge{p.id, p.name, span(p.source, p.declaration)})
		}
		fact.Owners = &edges
		fact.Parent = strings.Join(names, ", ")
	}
	if mode == resourceReassign {
		fact.Action = "reacquire"
		if state.state == ResourceLive {
			fact.Action = "cleanup and acquire"
		}
	} else if state.state == ResourceLive {
		switch mode {
		case resourceRead:
			if at == state.declaration {
				fact.Action = "acquire"
			}
		case resourceBorrow:
			fact.Action = "borrow"
		case resourceCleanup:
			fact.Action = "cleanup edge"
		case resourceClose:
			fact.Action = "close"
		case resourceMove, resourceUnpack:
			fact.Action = "move"
		case resourceConsumePointer:
			fact.Action = "consume"
		}
	}
	a.ownershipUses = append(a.ownershipUses, fact)
}

func (a *analyzer) recordForeignUse(at hir.Span, fn *symbol) {
	fn = fn.underlyingFFI()
	if fn.foreign == nil {
		return
	}
	var modes []string
	if fn.ownership.Unchecked {
		modes = append(modes, "unchecked")
	}
	for i, mode := range fn.ownership.Slots {
		if mode == "" {
			continue
		}
		name := "return"
		if i < len(fn.foreign.Parameters) {
			name = fn.foreign.Parameters[i].Name
		}
		modes = append(modes, name+"="+string(mode))
	}
	if len(modes) > 0 {
		a.ownershipUses = append(a.ownershipUses, OwnershipUse{At: at, Branch: a.ownerBranch, Unchecked: fn.ownership.Unchecked, Action: "FFI ownership: " + strings.Join(modes, ", ")})
	}
}

// OwnershipTrace lists source sites for one binding, not a runtime execution
// order. Cleanup edges include alternative returns and propagation failures.
func OwnershipTrace(text []byte, uses []OwnershipUse, binding hir.Span, limit int) string {
	if binding.EndByte <= binding.StartByte {
		return ""
	}
	var trace ownershipTrace
	var lines ownershipLineCursor
	for i := range uses {
		u := &uses[i]
		if u.Declaration == binding && !trace.add(text, u, limit, &lines) {
			break
		}
	}
	return trace.out.String()
}

// OwnershipTraces collects full histories for the selected declarations in one pass.
func OwnershipTraces(text []byte, uses []OwnershipUse, bindings []hir.Span) map[hir.Span]string {
	pending := make(map[hir.Span]*ownershipTrace, len(bindings))
	for _, binding := range bindings {
		if binding.EndByte > binding.StartByte {
			pending[binding] = &ownershipTrace{}
		}
	}
	// Selected declarations share one file and events are in source order.
	var lines ownershipLineCursor
	for i := range uses {
		u := &uses[i]
		if trace := pending[u.Declaration]; trace != nil {
			trace.add(text, u, 0, &lines)
		}
	}
	result := make(map[hir.Span]string, len(pending))
	for binding, trace := range pending {
		result[binding] = trace.out.String()
	}
	return result
}

type ownershipTrace struct {
	out           strings.Builder
	offset, count int
}

type ownershipLineCursor struct {
	offset, newlines int
}

func (t *ownershipTrace) add(text []byte, u *OwnershipUse, limit int, lines *ownershipLineCursor) bool {
	if u.Action == "" || u.At.StartByte < t.offset || u.At.StartByte > len(text) {
		return true
	}
	if limit > 0 && t.count >= limit {
		t.out.WriteString("\n…")
		return false
	}
	t.offset = u.At.StartByte
	if t.offset < lines.offset {
		*lines = ownershipLineCursor{}
	}
	lines.newlines += bytes.Count(text[lines.offset:t.offset], []byte{'\n'})
	lines.offset = t.offset
	fmt.Fprintf(&t.out, "\n%s %s:%d", u.Action, u.Declaration.Source, lines.newlines+1)
	t.count++
	return true
}

// OwnerLocations formats same-file declarations, not later aliases.
func OwnerLocations(text []byte, u OwnershipUse) string {
	if u.Owners == nil {
		return ""
	}
	var b strings.Builder
	for _, e := range *u.Owners {
		d := e.Declaration
		if d.StartByte < 0 || d.StartByte > len(text) || d.Source != u.At.Source {
			continue
		}
		fmt.Fprintf(&b, "\nowner %s at %s:%d", e.Name, d.Source, bytes.Count(text[:d.StartByte], []byte{'\n'})+1)
	}
	return b.String()
}

// OwnerGraph follows declaration identities, including shadowed bindings.
// Multiple observed owners of a binding are a union across control flow.
type OwnerLink struct {
	Child     string `json:"child"`
	Owner     string `json:"owner"`
	ChildByte int    `json:"childByte"`
	OwnerByte int    `json:"ownerByte"`
}

func OwnerGraph(uses []OwnershipUse, roots []*OwnershipUse) []OwnerLink {
	byDecl := map[hir.Span][]OwnershipUse{}
	for _, u := range uses {
		if u.Owners != nil {
			byDecl[u.Declaration] = append(byDecl[u.Declaration], u)
		}
	}
	queue := []hir.Span{}
	for _, root := range roots {
		queue = append(queue, root.Declaration)
	}
	visited := map[hir.Span]bool{}
	seen := map[[2]hir.Span]bool{}
	edges := []OwnerLink{}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		if visited[d] {
			continue
		}
		visited[d] = true
		for _, u := range byDecl[d] {
			for _, p := range *u.Owners {
				key := [2]hir.Span{d, p.Declaration}
				if seen[key] {
					continue
				}
				seen[key] = true
				edges = append(edges, OwnerLink{u.Name, p.Name, d.StartByte, p.Declaration.StartByte})
				queue = append(queue, p.Declaration)
			}
		}
	}
	return edges
}

// BranchOwnerGraph restricts observations to the lexical branch and its
// ancestors. Outside a branch the conservative union remains visible.
func BranchOwnerGraph(uses []OwnershipUse, roots []*OwnershipUse, branch string) []OwnerLink {
	if branch == "" {
		return OwnerGraph(uses, roots)
	}
	visible := func(b string) bool { return b == "" || b == branch || strings.HasPrefix(branch, b+"/") }
	var selected []*OwnershipUse
	for _, u := range roots {
		if visible(u.Branch) {
			selected = append(selected, u)
		}
	}
	var scoped []OwnershipUse
	for _, u := range uses {
		if visible(u.Branch) {
			scoped = append(scoped, u)
		}
	}
	return OwnerGraph(scoped, selected)
}
