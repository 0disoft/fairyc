package llvmbackend

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// Walk the same value and ABI types that typ, boundary and call lower.
// Size/alignment constants have already been folded into the verified MIR.
// Unknown types retain every layout. Verified inline callees only admit
// scalar i32 operations and carry a body digest in the call key.
func (g *generator) dependencies(f *mir.Function, locals map[mir.LocalID]hir.Type) []hir.Type {
	seen := map[hir.Type]bool{}
	all := false
	var visit func(hir.Type)
	visit = func(t hir.Type) {
		if t == (hir.Type{}) || t == hir.TypeInvalid || seen[t] {
			return
		}
		if elem, _, ok := hir.BorrowElement(t); ok {
			visit(elem)
			return
		}
		if r, ok := g.resources[t]; ok {
			seen[t] = true
			for _, field := range r.Fields {
				visit(field.Type)
			}
			return
		}
		if variants := g.variants(t); len(variants) > 0 {
			seen[t] = true
			for _, v := range variants {
				for _, field := range v.fields {
					visit(field.Type)
				}
			}
			return
		}
		if r := g.records[t]; r != nil {
			seen[t] = true
			for _, field := range r.def.Fields {
				visit(field.Type)
			}
			return
		}
		if elem, _, ok := hir.FixedArrayParts(t); ok {
			visit(elem)
			return
		}
		if elem, _, ok := hir.RawPointerElement(t); ok {
			visit(elem)
			return
		}
		b := builder{generator: g}
		b.typ(t)
		if b.err != nil {
			all = true
		}
	}
	signature := func(fn *mir.Function) {
		if fn == nil {
			all = true
			return
		}

		visit(fn.ResultType)
		for _, t := range fn.ParameterTypes {
			visit(t)
		}
	}
	signature(f)
	for _, t := range locals {
		visit(t)
	}
	for _, block := range f.Blocks {
		for _, op := range block.Operations {
			visit(op.Type)
			visit(op.OwnerType)
			visit(op.IndexType)
			for _, v := range op.Operands {
				visit(v.Type)
			}
		}
		t := block.Terminator
		if t.Kind == mir.TerminatorCall {
			signature(g.funcs[t.Callee])
		}
		visit(t.SwitchType)
		visit(t.ReturnValue.Type)
		for _, v := range t.Arguments {
			visit(v.Type)
		}
		for _, v := range t.SwitchOperands {
			visit(v.Type)
		}
	}
	cmp := func(x, y hir.Type) int { return strings.Compare(x.String(), y.String()) }
	if all {
		for t := range g.records {
			seen[t] = true
		}
		for t := range g.resources {
			seen[t] = true
		}
		for t := range g.enums {
			seen[t] = true
		}
	}
	return slices.SortedFunc(maps.Keys(seen), cmp)
}

// Source positions and verifier-only facts cannot affect standalone IR.
// Keep the verified program immutable, including during cache lookups.
func (g *generator) unitKey(f *mir.Function, locals map[mir.LocalID]hir.Type, deps []hir.Type) ([32]byte, error) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	var err error
	put := func(v any) {
		if err == nil {
			err = enc.Encode(v)
		}
	}
	// MIR numbering can shift when an unrelated declaration gains fields.
	// Locals are private to the complete cached definition.
	ids := map[mir.LocalID]mir.LocalID{mir.NoLocal: mir.NoLocal}
	ordered := slices.Sorted(maps.Keys(locals))
	types := make([]hir.Type, len(ordered))
	for i, id := range ordered {
		ids[id] = mir.LocalID(i)
		types[i] = locals[id]
	}
	local := func(id mir.LocalID) mir.LocalID {
		if n, ok := ids[id]; ok {
			return n
		}
		return id
	}
	operands := func(v []mir.Operand) []mir.Operand {
		values := slices.Clone(v)
		for i := range values {
			if values[i].Kind == mir.OperandLocal {
				values[i].Local = local(values[i].Local)
			}
		}
		return values
	}
	params := slices.Clone(f.Parameters)
	for i, id := range params {
		params[i] = local(id)
	}
	if f.CPU == "auto" {
		put(DispatchPlan(g.Target, f, g.dispatchMin, g.dispatchFloors))
	}
	put([]any{"llvm-unit-v20", g.dispatchMin, g.access[f.Symbol], hardware.Revision, f.DropGlueFor, f.DropFlags, g.Target, g.names[f.Symbol], f.Name, f.CPU, f.InlineBody, params, f.ParameterTypes, f.ResultType, f.Entry, f.Effects, types})
	if proof, ok := g.readProofs[f.Symbol]; ok {
		put([]any{ReadReuseVersion, proof.contract, local(proof.parameter)})
	}
	for _, r := range f.Resources {
		put([]any{local(mir.LocalID(r.Symbol)), r.Type, r.Parameter})
	}
	for _, name := range deps {
		if r, ok := g.resources[name]; ok {
			put([]any{name, r.DropKind, g.names[r.DropSymbol]})
			for _, field := range r.Fields {
				put([]any{field.Name, field.Type})
			}
			continue
		}
		if variants := g.variants(name); len(variants) > 0 {
			put([]any{name, g.enums[name].CBase})
			for _, v := range variants {
				put(v.name)
				for _, field := range v.fields {
					put([]any{field.Name, field.Type})
				}
			}
			continue
		}
		d := g.records[name].def
		put([]any{name, d.Alignment, d.Packed, d.ReprC})
		for _, field := range d.Fields {
			put([]any{field.Name, field.Type})
		}
	}
	for _, block := range f.Blocks {
		put(block.ID)
		for _, op := range block.Operations {
			switch op.Kind {
			case mir.OperationDrop, mir.OperationMove, mir.OperationBurn, mir.OperationInitialize, mir.OperationDropFlagClear, mir.OperationDropFlagInit:
				put([]any{local(mir.LocalID(op.Symbol)), op.DropFlagEntity})
			}
			op.Span, op.UnsafeScope = hir.Span{}, hir.Span{}
			op.Entity, op.ProjectionEntity, op.DropFlagEntity = "", "", ""
			op.Destination, op.Symbol = "", 0
			op.DestinationLocal = local(op.DestinationLocal)
			op.Operands = operands(op.Operands)
			put(op)
		}
		t := block.Terminator
		if t.Kind == mir.TerminatorCall {
			c := g.funcs[t.Callee]
			if c == nil {
				return [32]byte{}, fmt.Errorf("unknown native callee")
			}
			put([]any{g.names[t.Callee], c.ParameterTypes, c.ResultType, c.Effects, c.ReturnOrigins, c.InlineBody, c.CPU, g.access[t.Callee]})
			t.Callee = 0
		}
		t.Span, t.UnsafeScope, t.Entity = hir.Span{}, hir.Span{}, ""
		t.DestinationLocal = local(t.DestinationLocal)
		t.Arguments = operands(t.Arguments)
		t.SwitchOperands = operands(t.SwitchOperands)
		if t.ReturnValue.Kind == mir.OperandLocal {
			t.ReturnValue.Local = local(t.ReturnValue.Local)
		}
		put(t)
	}
	return [32]byte(h.Sum(nil)), err
}
