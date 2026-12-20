package semantic

import (
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/syntax"
	"github.com/0disoft/fairyc/internal/target"
)

type layoutFact struct {
	result  layout.Result
	offsets map[string]uint64
}

func layoutQuery(module *moduleScope, e *ast.Expression) string {
	if !module.file.Module.V2 || e.Kind != syntax.KindCall || len(e.Children) == 0 || e.Children[0] == nil || e.Children[0].Kind != syntax.KindPath {
		return ""
	}
	name := e.Children[0].Text
	switch name {
	case "size_of", "align_of", "offset_of", "field_count":
		return name
	}
	return ""
}

// Only representations also supported by the aggregate C layout resolver
// are admitted. Reject unknown nominal or target-specific storage.
func measuredField(t hir.Type) (layout.Type, bool) {
	if hir.PackableScalar(t) || t == hir.TypeUSize || t == hir.TypeISize {
		return layout.Type{Kind: layout.KindLanguageScalar, Name: t.String()}, true
	}
	if t == hir.TypeBool {
		return layout.Type{Kind: layout.KindLanguageScalar, Name: "u8"}, true
	}
	if _, _, ok := hir.RawPointerElement(t); ok {
		return layout.Type{Kind: layout.KindPointer}, true
	}
	if element, length, array := hir.FixedArrayParts(t); array && hir.ScalarArrayField(t) {
		value, ok := measuredField(element)
		return layout.Type{Kind: layout.KindArray, Element: &value, Length: length}, ok
	}
	return layout.Type{}, false
}

func (a *analyzer) measure(module *moduleScope, e *ast.Expression) (uint64, bool) {
	name := layoutQuery(module, e)
	count := 2
	if name == "offset_of" {
		count++
	}
	if len(e.Children) != count || e.CallLabels != nil {
		return 0, false
	}
	for _, arg := range e.Children[1:] {
		if arg == nil || arg.Kind != syntax.KindPath {
			return 0, false
		}
	}
	typeName := e.Children[1].Text
	sym := module.structs[typeName]
	fact, cached := a.layoutFacts[sym]
	if sym == nil || !cached {
		id := target.ID(module.file.Module.TargetID)
		// Both RV64 profiles use the LP64D data layout.
		if id == target.RISCV64NoneELF {
			id = target.RISCV64LinuxGNU
		}
		spec, ok := target.LookupForCheck(id)
		if !ok {
			return 0, false
		}
		engine, err := layout.New(spec)
		if err != nil {
			return 0, false
		}
		var typ layout.Type
		if sym != nil {
			info := a.structTypes[sym.typ]
			if info == nil || len(info.orderedFields) == 0 {
				return 0, false
			}
			typ = layout.Type{Kind: layout.KindStruct, Alignment: info.alignment, Packed: info.packed}
			for _, f := range info.orderedFields {
				field, valid := measuredField(f.typ)
				if !valid {
					return 0, false
				}
				typ.Fields = append(typ.Fields, layout.Field{Name: f.name, Type: field})
			}
		} else {
			typ, ok = measuredField(hir.ParseType(typeName))
			if !ok || name == "field_count" {
				return 0, false
			}
		}
		fact.result, err = engine.Of(typ)
		if err != nil {
			return 0, false
		}
		if sym != nil {
			fact.offsets = make(map[string]uint64, len(fact.result.Fields))
			for _, field := range fact.result.Fields {
				fact.offsets[field.Name] = field.OffsetBytes
			}
			if a.layoutFacts == nil {
				a.layoutFacts = map[*symbol]layoutFact{}
			}
			a.layoutFacts[sym] = fact
		}
	}
	switch name {
	case "offset_of":
		v, ok := fact.offsets[e.Children[2].Text]
		return v, ok
	case "size_of":
		return fact.result.SizeBytes, true
	case "align_of":
		return fact.result.AlignmentBytes, true
	case "field_count":
		return uint64(len(fact.result.Fields)), true
	}
	return 0, false
}
