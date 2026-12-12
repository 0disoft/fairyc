package semantic

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
)

// OwnershipUse describes a single token before its operation, without
// retaining snapshots of unrelated locals in the editor.
type OwnershipUse struct {
	At, Declaration      hir.Span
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
	fact := OwnershipUse{At: at, Declaration: state.declaration, Name: value.name, State: state.state}
	if state.parent != nil {
		fact.Parent = state.parent.name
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

// OwnershipTrace lists source sites for one binding, not a runtime execution
// order. Cleanup edges include alternative returns and propagation failures.
func OwnershipTrace(text []byte, uses []OwnershipUse, binding hir.Span, limit int) string {
	if binding.EndByte <= binding.StartByte {
		return ""
	}
	var out strings.Builder
	line, offset, count := 1, 0, 0
	for _, u := range uses {
		if u.Declaration != binding || u.Action == "" || u.At.StartByte < offset || u.At.StartByte > len(text) {
			continue
		}
		if limit > 0 && count >= limit {
			out.WriteString("\n…")
			break
		}
		line += bytes.Count(text[offset:u.At.StartByte], []byte{'\n'})
		offset = u.At.StartByte
		fmt.Fprintf(&out, "\n%s %s:%d", u.Action, binding.Source, line)
		count++
	}
	return out.String()
}
