package semantic

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// Publish only facts recovered from the checked body. Parameter spelling
// never enters the public identity.
func (a *analyzer) publishOrigins(pkg *hir.Package) {
	if len(a.diagnostics) != 0 || a.canceled() {
		return
	}
	origins := map[hir.SymbolID]string{}
	for _, m := range a.moduleOrder {
		for i := range m.file.Module.Functions {
			f := &m.file.Module.Functions[i]
			sym := a.functions[f]
			if sym == nil {
				continue
			}
			var declared []string
			for _, attr := range f.Attributes {
				if attr.Name != "returns_borrow" {
					continue
				}
				if declared != nil || len(attr.Arguments) == 0 || !containsSafeBorrow(sym.typ) {
					a.addUnsupported(m.file.Path, attr.Span, "expected one @returns_borrow(parameter) on a borrowed result")
					continue
				}
				for _, arg := range attr.Arguments {
					declared = append(declared, arg.Raw)
				}
			}
			if !containsSafeBorrow(sym.typ) || !f.Public && declared == nil {
				continue
			}
			inputs := 0
			for j := range f.Parameters {
				p := a.parameter[&f.Parameters[j]]
				if p != nil && (containsSafeBorrow(p.typ) || p.typ == hir.TypeRegion) {
					inputs++
				}
			}
			sum := a.borrowReturns[sym]
			if !sum.known || inputs > 1 && declared == nil {
				a.addUnsupported(m.file.Path, f.NameSpan, "public borrowed result requires proven origins and @returns_borrow(parameter) for multiple inputs")
				continue
			}
			// Equal static origins at different literal spans describe one
			// interface fact. Distinct return sites may protect different inputs.
			var names, labels []string
			for _, src := range sum.sources {
				if len(labels) > 0 && labels[len(labels)-1] == src.origin.name {
					continue
				}
				labels = append(labels, src.origin.name)
				if src.kind == borrowReturnStatic {
					continue
				}
				if src.parameter < 0 || src.parameter >= len(f.Parameters) {
					a.addUnsupported(m.file.Path, f.NameSpan, "invalid borrow origin")
					continue
				}
				names = append(names, f.Parameters[src.parameter].Name)
			}
			if len(names) == 0 && len(labels) > 0 {
				names = []string{"Static"}
			}
			if declared != nil && !slices.Equal(declared, names) {
				a.addUnsupported(m.file.Path, f.NameSpan, "@returns_borrow does not match the proven return origins in parameter order")
				continue
			}
			origin := strings.Join(labels, "|")
			if origin == "" {
				origin = "none"
			}
			_, mutable, _ := safeBorrowLeaf(sym.typ)
			origins[sym.id] = fmt.Sprintf("%s/mutable=%t/subview=%t", origin, mutable, sum.subview)
		}
	}
	for _, m := range pkg.Modules {
		for i := range m.Functions {
			f := &m.Functions[i]
			if origin, ok := origins[f.Symbol]; ok {
				f.BorrowOrigin = origin
			}
		}
	}
}

func (a *analyzer) foreignOwnership(m *moduleScope, f *ast.ForeignFunction, fn hir.ForeignFunction, types []hir.Type) hir.OwnershipContract {
	slots := make([]hir.OwnershipMode, len(types)+1)
	unchecked, annotated := false, false
	for _, attr := range f.Attributes {
		mode, ok := strings.CutPrefix(attr.Name, "ffi_")
		if ok && m.file.StrictOwnership && mode == "release" {
			var release *symbol
			if len(attr.Arguments) == 1 {
				release = m.functions[attr.Arguments[0].Raw]
			}
			if a.foreignFunctions[f].release != nil || release == nil || release.foreign == nil {
				a.addUnsupported(m.file.Path, attr.Span, "expected @ffi_release(local_foreign_consumer)")
			} else {
				a.foreignFunctions[f].release = release
			}
			continue
		}
		if !ok {
			continue
		}
		if mode == "unchecked" && !unchecked && len(attr.Arguments) == 0 {
			unchecked = true
			continue
		}
		annotated = true
		if mode != "unchecked" && len(attr.Arguments) == 1 {
			name := attr.Arguments[0].Raw
			index := -1
			if name == "Result" {
				index = len(types)
			} else {
				for i, p := range fn.Parameters {
					if p.Name == name {
						index = i
						break
					}
				}
			}
			if index >= 0 && slots[index] == "" && mode != "" {
				slots[index] = hir.OwnershipMode(mode)
				continue
			}
		}
		a.addUnsupported(m.file.Path, attr.Span, "unknown or duplicate FFI ownership slot @"+attr.Name)
	}
	contract := hir.OwnershipContract{Unchecked: unchecked}
	if annotated {
		contract.Slots = slots
	}
	if !contract.Valid(types, fn.ResultType) {
		a.addUnsupported(m.file.Path, f.NameSpan, "declare each raw pointer with @ffi_borrow, @ffi_consume, @ffi_retain, @ffi_out_owned or @ffi_owned(Result), or mark the boundary @ffi_unchecked")
	}
	return contract
}

func rawSlot(value *symbol) bool {
	if value == nil {
		return false
	}
	_, _, raw := hir.RawPointerElement(value.typ)
	return raw
}

type adoptionSite struct {
	current *ast.Binding
	rest    ast.Block
}

func (a *analyzer) indexAdoption(binding *ast.Binding, rest ast.Block) {
	expr := binding.Expression
	for expr != nil {
		switch expr.Kind {
		case syntax.KindUnsafe, syntax.KindGroup:
			if len(expr.Children) != 1 {
				return
			}
			expr = expr.Children[0]
		case syntax.KindBlock:
			if expr.Block == nil || len(expr.Block.Statements) != 0 {
				return
			}
			expr = expr.Block.Tail
		case syntax.KindCall:
			if len(expr.Children) == 0 {
				return
			}
			fn := a.resolved[expr.Children[0]]
			if fn != nil && fn.ownership.Acquires() {
				if a.adoption == nil {
					a.adoption = make(map[*ast.Expression]adoptionSite)
					a.adopted = make(map[*ast.Expression]bool)
				}
				a.adoption[expr] = adoptionSite{binding, rest}
			}
			return
		default:
			return
		}
	}
}

func (a *analyzer) checkAdoption(m *moduleScope, call *ast.Expression, modes []hir.OwnershipMode, release *symbol) {
	outputs := map[*symbol]bool{}
	for i, mode := range modes {
		if !mode.Acquires() {
			continue
		}
		var raw *symbol
		if mode == hir.Owned {
			raw = a.bindingSymbols[a.adoption[call].current]
		} else if i+1 < len(call.Children) {
			e := call.Children[i+1]
			if e.Kind == syntax.KindCast && len(e.Children) == 1 {
				e = e.Children[0]
			}
			if e.Kind == syntax.KindPrefix && e.Text == "&mut" && len(e.Children) == 1 {
				raw = a.resolved[e.Children[0]]
			}
		}
		pair := a.adoption[call]
		if raw != nil && pair.current != nil {
			// A single later transfer cannot discharge two writes to the same slot.
			if outputs[raw] {
				a.recordFFI(m, "acquisition", raw.name, "duplicate", span(m.file.Path, call.Span), nil)
				a.addUnsupported(m.file.Path, call.Span, "owned FFI outputs require distinct bindings; repeated "+raw.name)
				continue
			}
			outputs[raw] = true
			flow := ffiFlow{a: a, raw: raw, release: release}
			if mode == hir.OutOwnedSuccess && !pair.current.Mutable {
				flow.status = a.bindingSymbols[pair.current]
			}
			status := flow.analyze(m, "acquisition", raw.name, call.Span, &pair.rest)
			if status == "verified" {
				continue
			}
			a.addUnsupportedRecord(Unsupported{Span: span(m.file.Path, call.Span), FFIName: raw.name, Feature: "owned FFI output " + raw.name + " requires adoption or consumption on every exit: " + status})
			continue
		}
		a.addUnsupported(m.file.Path, call.Span, "owned FFI output requires a direct acquisition binding")
	}
}

// Identify the exact destination field. A sibling may own another handle
// or simply borrow a pointer. Do not transfer the whole initializer.
func (a *analyzer) adoptionField(record *ast.Expression, raw *symbol, release *symbol) *ast.Expression {
	if record == nil || record.Kind != syntax.KindRecord || len(record.Children) < 2 {
		return nil
	}
	var field *ast.Expression
	for _, f := range record.Children[1:] {
		if len(f.Children) != 1 {
			return nil
		}
		v := f.Children[0]
		if v.Kind != syntax.KindPath && v.Kind != syntax.KindLiteral {
			return nil
		}
		if a.resolved[v] == raw {
			if field != nil {
				return nil
			}
			field = f
		}
	}
	if field == nil {
		return nil
	}
	owner := a.resolved[record.Children[0]]
	if owner == nil || owner.resource == nil || owner.resource.Cleanup == nil {
		return nil
	}
	var inv flowInventory
	inv.collectBlock(owner.resource.Cleanup.Body)
	found := false
	for _, expr := range inv.expressions {
		if expr.Kind != syntax.KindCall || len(expr.Children) < 2 {
			continue
		}
		fn := a.resolved[expr.Children[0]]
		if fn == nil || len(fn.ownership.Slots) == 0 {
			continue
		}
		modes := fn.ownership.Slots
		for i, arg := range expr.Children[1:] {
			if i < len(modes) && modes[i].Consumes() && arg.Kind == syntax.KindFieldExpr && arg.Text == field.Text && len(arg.Children) == 1 && arg.Children[0].Text == owner.resource.Cleanup.ReceiverName {
				if release != nil && fn.underlyingFFI() != release {
					return nil
				}
				found = true
			}
		}
	}
	if found {
		return field
	}
	return nil
}
