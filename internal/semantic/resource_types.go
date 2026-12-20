package semantic

import (
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
)

type resourceInfo struct {
	symbol        *symbol
	abilities     resourceAbilityDeclaration
	fields        map[string]resourceField
	orderedFields []resourceField
}

type structInfo struct {
	alignment     uint64
	packed        bool
	symbol        *symbol
	fields        map[string]resourceField
	orderedFields []resourceField
	reprC         bool
}

type enumInfo struct {
	cBase           string
	symbol          *symbol
	variants        map[string]enumVariant
	orderedVariants []enumVariant
}

type enumVariant struct {
	name          string
	span          hir.Span
	declaration   hir.Span
	fields        map[string]resourceField
	orderedFields []resourceField
}

type resourceField struct {
	name        string
	typ         hir.Type
	span        hir.Span
	declaration hir.Span
	typeSpan    hir.Span
}

func (a *analyzer) prepareAggregateIdentities() {
	for _, module := range a.moduleOrder {
		for index := range module.file.Module.Enums {
			enumeration := &module.file.Module.Enums[index]
			if value := a.enums[enumeration]; value != nil {
				value.typ = hir.ParseType(module.identityPath() + "::" + enumeration.Name)
				a.enumTypes[value.typ] = &enumInfo{symbol: value, variants: make(map[string]enumVariant)}
			}
		}
		for index := range module.file.Module.Structs {
			structure := &module.file.Module.Structs[index]
			if value := a.structs[structure]; value != nil {
				value.typ = hir.ParseType(module.identityPath() + "::" + structure.Name)
				a.structTypes[value.typ] = &structInfo{symbol: value, fields: make(map[string]resourceField)}
			}
		}
		for index := range module.file.Module.Resources {
			resource := &module.file.Module.Resources[index]
			value := a.resources[resource]
			if value == nil {
				continue
			}
			value.typ = hir.ParseType(module.identityPath() + "::" + resource.Name)
			a.resourceTypes[value.typ] = &resourceInfo{symbol: value, fields: make(map[string]resourceField)}
		}
	}
}

func (a *analyzer) prepareEnumTypes() {
	for _, module := range a.moduleOrder {
		for enumIndex := range module.file.Module.Enums {
			enumeration := &module.file.Module.Enums[enumIndex]
			value := a.enums[enumeration]
			if value == nil {
				continue
			}
			info := a.enumTypes[value.typ]
			for variantIndex := range enumeration.Variants {
				variantDeclaration := &enumeration.Variants[variantIndex]
				if previous, duplicate := info.variants[variantDeclaration.Name]; duplicate {
					a.addDiagnostic("E0102", span(module.file.Path, variantDeclaration.NameSpan), RelatedSpan{
						Role: "previous-declaration", Span: previous.declaration,
					})
					continue
				}
				variant := enumVariant{
					name: variantDeclaration.Name, span: span(module.file.Path, variantDeclaration.Span),
					declaration: span(module.file.Path, variantDeclaration.NameSpan), fields: make(map[string]resourceField),
				}
				for fieldIndex := range variantDeclaration.Fields {
					field := &variantDeclaration.Fields[fieldIndex]
					if previous, duplicate := variant.fields[field.Name]; duplicate {
						a.addDiagnostic("E0102", span(module.file.Path, field.NameSpan), RelatedSpan{
							Role: "previous-declaration", Span: previous.declaration,
						})
						continue
					}
					fieldType := a.canonicalType(module, field.Type)
					if _, _, array := hir.FixedArrayParts(fieldType); array {
						a.addUnsupported(module.file.Path, field.Type.Span, "fixed-array enum payload")
					}
					resolved := resourceField{
						name: field.Name, typ: fieldType, span: span(module.file.Path, field.Span),
						declaration: span(module.file.Path, field.NameSpan), typeSpan: span(module.file.Path, field.Type.Span),
					}
					variant.fields[field.Name] = resolved
					variant.orderedFields = append(variant.orderedFields, resolved)
				}
				info.variants[variant.name] = variant
				info.orderedVariants = append(info.orderedVariants, variant)
			}
		}
	}

	// All payload definitions are complete. Share both successful and failed
	// copyability results across fields, but never beyond this validation pass.
	copyability := make(map[hir.Type]uint8)
	for _, info := range a.enumTypes {
		for _, variant := range info.orderedVariants {
			for _, field := range variant.orderedFields {
				if field.typ == hir.TypeInvalid {
					continue
				}
				if field.typ == hir.TypeRegion {
					a.addDiagnostic("E3103", field.typeSpan, RelatedSpan{Role: "capability", Span: field.declaration})
					continue
				}
				if _, _, array := hir.FixedArrayParts(field.typ); array {
					continue
				}
				if !a.inertCopyable(field.typ, copyability) {
					a.addDiagnostic("E1004", field.typeSpan, RelatedSpan{Role: "variant", Span: variant.declaration})
				}
			}
		}
	}
}

const (
	copyabilityChecking uint8 = iota + 1
	copyabilityAccepted
	copyabilityRejected
)

func (a *analyzer) inertCopyable(value hir.Type, state map[hir.Type]uint8) (copyable bool) {
	if hir.IsSIMD(value) || hir.IsCScalar(value) || hir.IsFloatScalar(value) || hir.IsIntegerTransportScalar(value) {
		return true
	}
	switch value {
	case hir.TypeBool, hir.TypeU8, hir.TypeI32, hir.TypeI64, hir.TypeU32, hir.TypeUSize:
		return true
	case hir.TypeInvalid, hir.TypeVoid, hir.TypeRegion:
		return false
	}
	if _, _, pointer := hir.RawPointerElement(value); pointer {
		return true
	}
	if _, _, borrow := hir.BorrowElement(value); borrow {
		return false
	}
	// Tagged payloads are checked below, so only the current identity needs a
	// resource lookup here; a second transitive resource search repeats that work.
	if _, resource := a.resourceTypes[value]; resource {
		return false
	}
	switch state[value] {
	case copyabilityChecking, copyabilityRejected:
		return false
	case copyabilityAccepted:
		return true
	}
	state[value] = copyabilityChecking
	defer func() {
		state[value] = copyabilityRejected
		if copyable {
			state[value] = copyabilityAccepted
		}
	}()
	if element, option := hir.OptionElement(value); option {
		return a.inertCopyable(element, state)
	}
	if success, failure, result := hir.ResultElements(value); result {
		return a.inertCopyable(success, state) && a.inertCopyable(failure, state)
	}
	if info := a.structTypes[value]; info != nil {
		for _, field := range info.orderedFields {
			if !a.inertCopyable(field.typ, state) {
				return false
			}
		}
		return true
	}
	if info := a.enumTypes[value]; info != nil {
		for _, variant := range info.orderedVariants {
			for _, field := range variant.orderedFields {
				if !a.inertCopyable(field.typ, state) {
					return false
				}
			}
		}
		return true
	}
	return false
}

func (a *analyzer) prepareResourceTypes() {
	for _, module := range a.moduleOrder {
		for index := range module.file.Module.Resources {
			resource := &module.file.Module.Resources[index]
			value := a.resources[resource]
			if value == nil {
				continue
			}
			info := a.resourceTypes[value.typ]
			for fieldIndex := range resource.Fields {
				field := &resource.Fields[fieldIndex]
				if previous, duplicate := info.fields[field.Name]; duplicate {
					a.addDiagnostic("E0102", span(module.file.Path, field.NameSpan), RelatedSpan{
						Role: "previous-declaration",
						Span: previous.declaration,
					})
					continue
				}
				fieldType := a.canonicalType(module, field.Type)
				if _, _, array := hir.FixedArrayParts(fieldType); array {
					a.addUnsupported(module.file.Path, field.Type.Span, "fixed-array resource field")
				}
				if fieldType == hir.TypeRegion {
					a.addDiagnostic("E3103", span(module.file.Path, field.Type.Span), RelatedSpan{
						Role: "capability",
						Span: span(module.file.Path, field.NameSpan),
					})
				}
				if _, _, borrow := hir.BorrowElement(fieldType); borrow {
					a.addDiagnostic("E1003", span(module.file.Path, field.Type.Span))
				}
				resolved := resourceField{
					name:        field.Name,
					typ:         fieldType,
					span:        span(module.file.Path, field.Span),
					declaration: span(module.file.Path, field.NameSpan),
				}
				info.fields[field.Name] = resolved
				info.orderedFields = append(info.orderedFields, resolved)
			}
		}
	}
}

func (a *analyzer) prepareStructTypes() {
	for _, module := range a.moduleOrder {
		for index := range module.file.Module.Structs {
			structure := &module.file.Module.Structs[index]
			value := a.structs[structure]
			if value == nil {
				continue
			}
			info := a.structTypes[value.typ]
			for _, attribute := range structure.Attributes {
				if attribute.Name == constEvalAttribute {
					continue
				}
				if attribute.Name == mustUseAttribute {
					a.addDiagnostic("E4201", span(module.file.Path, attribute.Span), RelatedSpan{Role: "declaration", Span: span(module.file.Path, structure.NameSpan)})
					continue
				}
				if module.file.Module.V2 {
					switch attribute.Name {
					case "layout":
						if len(attribute.Arguments) == 1 && attribute.Arguments[0].Raw == "C" && !info.reprC {
							info.reprC = true
							continue
						}
					case "align":
						if len(attribute.Arguments) == 1 && info.alignment == 0 {
							n, err := strconv.ParseUint(attribute.Arguments[0].Raw, 10, 64)
							if err == nil && n > 0 && n <= 4096 && n&(n-1) == 0 {
								info.alignment = n
								continue
							}
						}
					case "packed":
						if !info.packed && len(attribute.Arguments) == 0 {
							info.packed = true
							continue
						}
					}
				}
				if attribute.Name == "repr" && len(attribute.Arguments) == 1 && attribute.Arguments[0].Raw == "C" && !info.reprC {
					info.reprC = true
					continue
				}
				a.addUnsupported(module.file.Path, attribute.Span, "struct attribute @"+attribute.Name)
			}
			if (info.alignment != 0 || info.packed) && (info.reprC || len(structure.Fields) == 0 || info.alignment != 0 && info.packed) {
				a.addUnsupported(module.file.Path, structure.Span, "custom layout requires a nonempty struct and exactly one of @align or @packed without @layout(C)")
			}
			if info.reprC && len(structure.Fields) == 0 {
				a.addUnsupported(module.file.Path, structure.Span, "empty @repr(C) struct")
			}
			for fieldIndex := range structure.Fields {
				field := &structure.Fields[fieldIndex]
				if previous, duplicate := info.fields[field.Name]; duplicate {
					a.addDiagnostic("E0102", span(module.file.Path, field.NameSpan), RelatedSpan{Role: "previous-declaration", Span: previous.declaration})
					continue
				}
				fieldType := a.canonicalStructFieldType(module, field.Type)
				if fieldType == hir.TypeRegion {
					a.addDiagnostic("E3103", span(module.file.Path, field.Type.Span), RelatedSpan{
						Role: "capability",
						Span: span(module.file.Path, field.NameSpan),
					})
				}
				if _, _, borrow := hir.BorrowElement(fieldType); borrow {
					a.addDiagnostic("E1003", span(module.file.Path, field.Type.Span))
				}
				if a.isResource(fieldType) {
					a.addDiagnostic("E1002", span(module.file.Path, field.Type.Span))
				}
				resolved := resourceField{
					name: field.Name, typ: fieldType,
					span: span(module.file.Path, field.Span), declaration: span(module.file.Path, field.NameSpan),
				}
				info.fields[field.Name] = resolved
				info.orderedFields = append(info.orderedFields, resolved)
			}
		}
	}
	// Resolve every definition before validating nominal element graphs, so a
	// field does not depend on the source order of its element declaration.
	for _, module := range a.moduleOrder {
		for index := range module.file.Module.Structs {
			structure := &module.file.Module.Structs[index]
			value := a.structs[structure]
			if value == nil {
				continue
			}
			info := a.structTypes[value.typ]
			for _, declared := range structure.Fields {
				field := info.fields[declared.Name]
				if info.packed && !hir.PackableScalar(field.typ) {
					a.addUnsupported(module.file.Path, declared.Type.Span, "packed fields require fixed-width scalar values")
				}
				allowed := a.inlineArrayField(field.typ)
				if element, _, array := hir.FixedArrayParts(field.typ); array && element == hir.TypeF32 && !module.file.Module.V2 {
					allowed = false
				}
				if info.reprC {
					allowed = hir.ReprCArrayField(field.typ) || hir.CEnumArray(field.typ, a.cEnumBase) || a.cRecordArray(field.typ)
				}
				if _, _, array := hir.FixedArrayParts(field.typ); array && !allowed {
					a.addUnsupported(module.file.Path, declared.Type.Span, "fixed-array struct field requires bounded C-compatible scalar/enum/record elements for repr(C), or scalar/plain-struct elements for a private struct")
				}
			}
		}
	}
}

func (a *analyzer) canonicalStructFieldType(module *moduleScope, reference ast.TypeReference) hir.Type {
	if reference.Kind == ast.TypeKindGrouped && reference.Element != nil {
		return a.canonicalStructFieldType(module, *reference.Element)
	}
	if reference.Kind == ast.TypeKindArray && reference.Element != nil && reference.Length != nil {
		element, ok := a.canonicalTypeReference(module, *reference.Element, false)
		length, sized := parsePositiveArrayLength(reference.Length.Text)
		if ok && sized && (a.transportOnlyArray(hir.FixedArray(element, length)) ||
			hir.ExecutableFixedArrayShape(element, length) && (hir.ArrayStorageElement(element) || a.structTypes[element] != nil)) {
			return hir.FixedArray(element, length)
		}
		a.addUnsupported(module.file.Path, reference.Span, "type "+strings.TrimSpace(reference.Text))
		return hir.TypeInvalid
	}
	return a.canonicalType(module, reference)
}

func (a *analyzer) structType(value hir.Type) (*structInfo, bool) {
	info, found := a.structTypes[value]
	return info, found
}

func (a *analyzer) canonicalType(module *moduleScope, reference ast.TypeReference) hir.Type {
	value, ok := a.canonicalTypeReference(module, reference, true)
	if ok && validUnsizedTypeUse(value) && a.validStructViewUse(value) && a.validClosureValueType(value) {
		return value
	}
	a.addUnsupported(module.file.Path, reference.Span, "type "+strings.TrimSpace(reference.Text))
	return hir.TypeInvalid
}

func (a *analyzer) canonicalTypeReference(module *moduleScope, reference ast.TypeReference, allowFixedArray bool) (hir.Type, bool) {
	switch reference.Kind {
	case ast.TypeKindClosureFunction:
		if closureValueSourceType(reference) {
			return hir.TypeClosureI32, true
		}
		return hir.TypeInvalid, false
	case ast.TypeKindBoundNominal:
		return a.canonicalBoundNominal(reference)
	case ast.TypeKindArray:
		if !allowFixedArray || reference.Element == nil || reference.Length == nil {
			return hir.TypeInvalid, false
		}
		element, elementOK := a.canonicalTypeReference(module, *reference.Element, false)
		length, lengthOK := parsePositiveArrayLength(reference.Length.Text)
		if !lengthOK && module.file.Module.V2 {
			if c, known := a.constantValues[module.item(reference.Length.Text)]; known && c.typ == hir.TypeUSize && c.u > 0 {
				length, lengthOK = c.u, true
			}
		}
		if !elementOK || !lengthOK || !(a.transportOnlyArray(hir.FixedArray(element, length)) ||
			hir.ExecutableFixedArrayShape(element, length) && (hir.ArrayStorageElement(element) || a.plainViewStruct(element))) {
			return hir.TypeInvalid, false
		}
		return hir.FixedArray(element, length), true
	case ast.TypeKindSlice:
		if reference.Element == nil {
			return hir.TypeInvalid, false
		}
		element, ok := a.canonicalTypeReference(module, *reference.Element, false)
		if !ok {
			return hir.TypeInvalid, false
		}
		slice := hir.Slice(element)
		_, admitted := hir.ScalarViewElement(slice)
		_, nominal := hir.StructSliceElement(slice)
		return slice, admitted || nominal && a.structTypes[element] != nil
	case ast.TypeKindReference:
		if reference.Element == nil {
			return hir.TypeInvalid, false
		}
		// A safe borrow may name one executable fixed array. The array branch still
		// rejects nested fixed arrays by canonicalizing its element with
		// allowFixedArray=false.
		element, ok := a.canonicalTypeReference(module, *reference.Element, true)
		if !ok {
			return hir.TypeInvalid, false
		}
		if reference.Mutable {
			return hir.MutableBorrow(element), true
		}
		return hir.SharedBorrow(element), true
	case ast.TypeKindRawPointer:
		if reference.Element == nil {
			return hir.TypeInvalid, false
		}
		element := hir.TypeInvalid
		ok := false
		if reference.Element.Kind == ast.TypeKindNamed && reference.Element.Path == "void" && len(reference.Element.Arguments) == 0 {
			element, ok = hir.TypeVoid, true
		} else {
			element, ok = a.canonicalTypeReference(module, *reference.Element, false)
		}
		if !ok {
			return hir.TypeInvalid, false
		}
		return hir.RawPointer(element, reference.Mutable), true
	case ast.TypeKindGrouped:
		if reference.Element == nil {
			return hir.TypeInvalid, false
		}
		return a.canonicalTypeReference(module, *reference.Element, allowFixedArray)
	case ast.TypeKindNamed:
		return a.canonicalNamedType(module, reference, allowFixedArray)
	default:
		return hir.TypeInvalid, false
	}
}

func (a *analyzer) canonicalNamedType(module *moduleScope, reference ast.TypeReference, allowFixedArray bool) (hir.Type, bool) {
	if reference.Path == "Option" {
		if len(reference.Arguments) != 1 {
			return hir.TypeInvalid, false
		}
		element, ok := a.canonicalTypeReference(module, reference.Arguments[0], true)
		if !ok {
			return hir.TypeInvalid, false
		}
		return hir.Option(element), true
	}
	if reference.Path == "Result" {
		if len(reference.Arguments) != 2 {
			return hir.TypeInvalid, false
		}
		success, successOK := a.canonicalTypeReference(module, reference.Arguments[0], true)
		failure, failureOK := a.canonicalTypeReference(module, reference.Arguments[1], true)
		if !successOK || !failureOK {
			return hir.TypeInvalid, false
		}
		return hir.Result(success, failure), true
	}
	if len(reference.Arguments) != 0 {
		return hir.TypeInvalid, false
	}
	if t, ok := hir.SIMDType(reference.Path, module.file.Module.V2); ok {
		return t, true
	}
	switch reference.Path {
	case "void":
		return hir.TypeVoid, true
	case "bool":
		return hir.TypeBool, true
	case "u8":
		return hir.TypeU8, true
	case "i32":
		return hir.TypeI32, true
	case "i64":
		return hir.TypeI64, true
	case "u32":
		return hir.TypeU32, true
	case "usize":
		return hir.TypeUSize, true
	case "i8":
		return hir.TypeI8, true
	case "i16":
		return hir.TypeI16, true
	case "u16":
		return hir.TypeU16, true
	case "u64":
		return hir.TypeU64, true
	case "isize":
		return hir.TypeISize, true
	case "f32":
		return hir.TypeF32, true
	case "f64":
		return hir.TypeF64, true
	case "str":
		return hir.TypeStr, true
	case "CStr":
		return hir.TypeCStr, true
	case "Region":
		return hir.TypeRegion, true
	}
	candidate := hir.ParseType(reference.Path)
	if hir.IsCScalar(candidate) {
		return candidate, true
	}
	parts := strings.Split(reference.Path, "::")
	var target *symbol
	switch len(parts) {
	case 1:
		target = module.item(parts[0])
	case 2:
		if imported := module.imports[parts[0]]; imported != nil {
			target = imported.item(parts[1])
		}
	}
	if target == nil || (target.resource == nil && target.structure == nil && target.enumeration == nil) {
		return hir.TypeInvalid, false
	}
	return target.typ, true
}

func parsePositiveArrayLength(raw string) (uint64, bool) {
	clean := strings.ReplaceAll(raw, "_", "")
	base := 10
	digits := clean
	if strings.HasPrefix(clean, "0x") || strings.HasPrefix(clean, "0X") {
		base, digits = 16, clean[2:]
	} else if strings.HasPrefix(clean, "0b") || strings.HasPrefix(clean, "0B") {
		base, digits = 2, clean[2:]
	}
	if digits == "" {
		return 0, false
	}
	value, err := strconv.ParseUint(digits, base, 64)
	return value, err == nil && value > 0
}

func validUnsizedTypeUse(value hir.Type) bool {
	_, structSlice := hir.StructSliceElement(value)
	if _, slice := hir.ScalarViewElement(value); slice || structSlice || value == hir.TypeStr || value == hir.TypeCStr {
		return false
	}
	if element, mutable, borrow := hir.BorrowElement(value); borrow {
		if _, indexed := hir.IndexedViewElement(value); indexed {
			return true
		}
		if element == hir.TypeStr || element == hir.TypeCStr {
			return !mutable
		}
		return validUnsizedTypeUse(element)
	}
	if element, option := hir.OptionElement(value); option {
		return validUnsizedTypeUse(element)
	}
	if success, failure, result := hir.ResultElements(value); result {
		return validUnsizedTypeUse(success) && validUnsizedTypeUse(failure)
	}
	if element, _, pointer := hir.RawPointerElement(value); pointer {
		return validUnsizedTypeUse(element)
	}
	return true
}

func (a *analyzer) resourceType(value hir.Type) (*resourceInfo, bool) {
	info, found := a.resourceTypes[value]
	return info, found
}
