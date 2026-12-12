package semantic

import (
	"context"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
)

// OwnershipUse describes a single token before its operation, without
// retaining snapshots of unrelated locals in the editor.
type OwnershipUse struct {
	At                   hir.Span
	Name, Parent, Action string
	State                ResourceState
}

type ownershipKey struct{}

func WithOwnershipUses(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownershipKey{}, true)
}

func (a *analyzer) recordUse(at hir.Span, value *symbol, state resourceValueState, mode resourceUse) {
	if !a.observeOwnership {
		return
	}
	fact := OwnershipUse{At: at, Name: value.name, State: state.state}
	if state.parent != nil {
		fact.Parent = state.parent.name
	}
	if state.state == ResourceLive {
		switch mode {
		case resourceClose:
			fact.Action = "close"
		case resourceMove:
			fact.Action = "move"
		case resourceConsumePointer:
			fact.Action = "consume"
		}
	}
	a.ownershipUses = append(a.ownershipUses, fact)
}

func (a *analyzer) recordForeignUse(at hir.Span, fn *symbol) {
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
		a.ownershipUses = append(a.ownershipUses, OwnershipUse{At: at, Action: "FFI ownership: " + strings.Join(modes, ", ")})
	}
}
