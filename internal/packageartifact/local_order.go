package packageartifact

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// Binding positions are independent of the workspace symbol namespace.
// Negative slots encode temporaries relative to the last declared local.
// Reconstructing the source numbering preserves the native lock's C bytes.
func declaredLocals(f *hir.Function) ([]mir.LocalID, mir.LocalID) {
	ids := make([]mir.LocalID, 0, len(f.Parameters)+len(f.Locals))
	var last mir.LocalID
	for _, p := range f.Parameters {
		ids = append(ids, mir.LocalID(p.Symbol))
	}
	for _, p := range f.Locals {
		ids = append(ids, mir.LocalID(p.Symbol))
	}
	for _, id := range ids {
		last = max(last, id)
	}
	return ids, last
}

func sourceOrders(a Artifact, live map[hir.SymbolID]*hir.Function) [][]int {
	orders := make([][]int, len(a.Functions))
	for i, r := range a.Functions {
		f := live[r.Body.Symbol]
		if f == nil {
			return nil
		}
		_, ids, err := functionLocalIDs(r.Body)
		if err != nil {
			return nil
		}
		decl, last := declaredLocals(f)
		index := map[mir.LocalID]int{}
		for j, id := range decl {
			index[id] = j
		}
		for _, id := range ids {
			slot, found := index[id]
			// Zero also occurs in unused operation fields. Reserve a distinct slot.
			if !found && id == 0 {
				slot = len(decl)
				found = true
			}
			if !found {
				if id <= last {
					return nil
				}
				slot = int(last - id)
			}
			orders[i] = append(orders[i], slot)
		}
	}
	return orders
}

func restoreOrder(fn *mir.Function, f *hir.Function, slots []int) error {
	decl, last := declaredLocals(f)
	locals := map[mir.LocalID]mir.LocalID{}
	seen := map[mir.LocalID]bool{}
	for i, slot := range slots {
		var id mir.LocalID
		switch {
		case slot == len(decl):
			id = 0
		case slot < 0 && slot >= -len(slots):
			id = last - mir.LocalID(slot)
		case slot >= 0 && slot < len(decl):
			id = decl[slot]
		default:
			return fmt.Errorf("invalid cached local position")
		}
		if seen[id] {
			return fmt.Errorf("duplicate cached local position")
		}
		seen[id] = true
		locals[mir.LocalID(i+1)] = id
	}
	blocks := map[mir.BlockID]mir.BlockID{}
	for _, b := range fn.Blocks {
		blocks[b.ID] = b.ID
	}
	return rewriteFunctionGraphIDs(fn, locals, blocks)
}
