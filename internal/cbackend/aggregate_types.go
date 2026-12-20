package cbackend

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/mir"
)

type aggregateLayoutResolver struct {
	engine       *layout.Engine
	structures   map[hir.Type]mir.StructType
	enumerations map[hir.Type]mir.EnumType
	types        map[hir.Type]layout.Type
	results      map[hir.Type]layout.Result
	state        map[hir.Type]uint8
}

func prepareAggregateTypes(
	structDefinitions []mir.StructType,
	enumDefinitions []mir.EnumType,
	engine *layout.Engine,
) ([]structCType, map[hir.Type]int, []enumCType, map[hir.Type]int, error) {
	resolver := aggregateLayoutResolver{
		engine: engine, structures: make(map[hir.Type]mir.StructType, len(structDefinitions)),
		enumerations: make(map[hir.Type]mir.EnumType, len(enumDefinitions)),
		types:        make(map[hir.Type]layout.Type), results: make(map[hir.Type]layout.Result),
		state: make(map[hir.Type]uint8),
	}
	for _, definition := range structDefinitions {
		if _, duplicate := resolver.structures[definition.Type]; duplicate {
			return nil, nil, nil, nil, fmt.Errorf("duplicate C struct type %q", definition.Type)
		}
		resolver.structures[definition.Type] = definition
	}
	for _, definition := range enumDefinitions {
		if _, duplicate := resolver.enumerations[definition.Type]; duplicate {
			return nil, nil, nil, nil, fmt.Errorf("duplicate C enum type %q", definition.Type)
		}
		resolver.enumerations[definition.Type] = definition
	}
	allTypes := make([]hir.Type, 0, len(structDefinitions)+len(enumDefinitions))
	for typ := range resolver.structures {
		allTypes = append(allTypes, typ)
	}
	for typ := range resolver.enumerations {
		if _, collision := resolver.structures[typ]; collision {
			return nil, nil, nil, nil, fmt.Errorf("aggregate type %q is both struct and enum", typ)
		}
		allTypes = append(allTypes, typ)
	}
	slices.SortFunc(allTypes, func(left, right hir.Type) int { return strings.Compare(left.String(), right.String()) })
	for _, typ := range allTypes {
		if _, err := resolver.resolve(typ); err != nil {
			return nil, nil, nil, nil, err
		}
	}

	orderedStructs, err := orderStructDefinitions(structDefinitions)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	structures := make([]structCType, 0, len(orderedStructs))
	structByType := make(map[hir.Type]int, len(orderedStructs))
	publicNames := make(map[string]hir.Type)
	for _, definition := range orderedStructs {
		if definition.ReprC {
			if !validCABIRecordIdentifier(definition.Name) {
				return nil, nil, nil, nil, CapabilityError{Feature: "repr(C) struct name " + strconv.Quote(definition.Name)}
			}
			if previous, duplicate := publicNames[definition.Name]; duplicate {
				return nil, nil, nil, nil, fmt.Errorf("repr(C) structs %q and %q share C tag %q", previous, definition.Type, definition.Name)
			}
			publicNames[definition.Name] = definition.Type
		}
		fieldIndex := make(map[string]int, len(definition.Fields))
		for index, field := range definition.Fields {
			if definition.ReprC && !validCABIMemberIdentifier(field.Name) {
				return nil, nil, nil, nil, CapabilityError{Feature: "repr(C) struct " + strconv.Quote(definition.Name) + " field name " + strconv.Quote(field.Name)}
			}
			fieldIndex[field.Name] = index
		}
		structByType[definition.Type] = len(structures)
		structures = append(structures, structCType{
			definition: definition, layout: resolver.results[definition.Type],
			layoutType: resolver.types[definition.Type], fieldIndex: fieldIndex,
		})
	}

	orderedEnums := slices.Clone(enumDefinitions)
	slices.SortFunc(orderedEnums, func(left, right mir.EnumType) int {
		return strings.Compare(left.Type.String(), right.Type.String())
	})
	enumerations := make([]enumCType, 0, len(orderedEnums))
	enumByType := make(map[hir.Type]int, len(orderedEnums))
	for _, definition := range orderedEnums {
		value := enumCType{
			definition: definition, layout: resolver.results[definition.Type], layoutType: resolver.types[definition.Type],
			variantIndex: make(map[string]int, len(definition.Variants)), fieldIndex: make([]map[string]int, len(definition.Variants)),
		}
		for variantIndex, variant := range definition.Variants {
			value.variantIndex[variant.Name] = variantIndex
			value.fieldIndex[variantIndex] = make(map[string]int, len(variant.Fields))
			for fieldIndex, field := range variant.Fields {
				value.fieldIndex[variantIndex][field.Name] = fieldIndex
			}
		}
		enumByType[definition.Type] = len(enumerations)
		enumerations = append(enumerations, value)
	}
	return structures, structByType, enumerations, enumByType, nil
}

func (r *aggregateLayoutResolver) resolve(typ hir.Type) (layout.Type, error) {
	if value, found := r.types[typ]; found {
		return value, nil
	}
	if r.state[typ] == 1 {
		if _, structure := r.structures[typ]; structure {
			return layout.Type{}, CapabilityError{Feature: "recursive struct dependency involving " + strconv.Quote(typ.String())}
		}
		return layout.Type{}, CapabilityError{Feature: "recursive aggregate dependency involving " + strconv.Quote(typ.String())}
	}
	r.state[typ] = 1
	var value layout.Type
	var err error
	if definition, found := r.structures[typ]; found {
		value, err = r.resolveStruct(definition)
	} else if definition, found := r.enumerations[typ]; found {
		value, err = r.resolveEnum(definition)
	} else if tagged, found, taggedErr := r.resolveAggregateTagged(typ); found {
		value, err = tagged, taggedErr
	} else {
		err = fmt.Errorf("missing aggregate type %q", typ)
	}
	if err != nil {
		return layout.Type{}, err
	}
	computed, err := r.engine.Of(value)
	if err != nil {
		return layout.Type{}, fmt.Errorf("compute C transport layout for aggregate %q: %w", typ, err)
	}
	r.state[typ] = 2
	r.types[typ] = value
	r.results[typ] = computed
	return value, nil
}

func (r *aggregateLayoutResolver) resolveStruct(definition mir.StructType) (layout.Type, error) {
	if len(definition.Fields) == 0 {
		if definition.ReprC {
			return layout.Type{}, CapabilityError{Feature: "empty repr(C) struct type " + strconv.Quote(definition.Type.String())}
		}
		// Private C11 transport needs storage, even for a fieldless source value.
		// This byte is not a source field and does not change the public C ABI.
		return layout.Type{Kind: layout.KindStruct, Fields: []layout.Field{{Name: "f_0", Type: layout.Type{Kind: layout.KindLanguageScalar, Name: "u8"}}}}, nil
	}
	if definition.ReprC {
		v, err := cabi.RecordType(definition, func(t hir.Type) (layout.Type, error) { return r.resolveStructField(t, true) })
		if err != nil {
			return layout.Type{}, CapabilityError{Feature: err.Error()}
		}
		return v, nil
	}
	fields := make([]layout.Field, 0, len(definition.Fields))
	for index, field := range definition.Fields {
		fieldType, err := r.resolveStructField(field.Type, false)
		if definition.Packed && hir.PackableScalar(field.Type) {
			fieldType, err = layout.Type{Kind: layout.KindLanguageScalar, Name: field.Type.String()}, nil
		}
		if err != nil {
			return layout.Type{}, CapabilityError{Feature: "struct type " + strconv.Quote(definition.Type.String()) + " field " + strconv.Quote(field.Name) + " of type " + strconv.Quote(field.Type.String()) + ": " + err.Error()}
		}
		name := fmt.Sprintf("f_%d", index)
		fields = append(fields, layout.Field{Name: name, Type: fieldType})
	}
	return layout.Type{Kind: layout.KindStruct, Fields: fields, Alignment: definition.Alignment, Packed: definition.Packed}, nil
}

func (r *aggregateLayoutResolver) resolveStructField(value hir.Type, reprC bool) (layout.Type, error) {
	if reprC && value == hir.TypeBool {
		return layout.Type{}, fmt.Errorf("Fairy bool is not a repr(C) field; use c::bool")
	}
	value = canonicalCValueType(value)
	if hir.IsClosureI32(value) {
		if reprC {
			return layout.Type{}, fmt.Errorf("closure is not a repr(C) field")
		}
		return closureValueLayout(), nil
	}
	if reprC && (hir.CEnumArray(value, r.cEnumBase) || r.cRecordArray(value)) {
		element, length, _ := hir.FixedArrayParts(value)
		resolved, err := r.resolve(element)
		if err != nil {
			return layout.Type{}, err
		}
		return layout.Type{Kind: layout.KindArray, Element: &resolved, Length: length}, nil
	}
	if (!reprC && hir.ScalarArrayField(value)) || (reprC && hir.ReprCArrayField(value)) {
		if array, ok := scalarArrayLayoutType(value); ok {
			return array, nil
		}
	}
	if element, length, array := hir.FixedArrayParts(value); !reprC && array && hir.ExecutableFixedArrayShape(element, length) {
		if definition, found := r.structures[element]; found {
			if structHasClosureField(definition) {
				return layout.Type{}, fmt.Errorf("array of closure structs")
			}
			resolved, err := r.resolve(element)
			if err != nil {
				return layout.Type{}, err
			}
			return layout.Type{Kind: layout.KindArray, Element: &resolved, Length: length}, nil
		}
	}
	if nested, found := r.structures[value]; found {
		for _, field := range nested.Fields {
			if hir.IsClosureI32(field.Type) {
				return layout.Type{}, fmt.Errorf("nested closure struct is unsupported")
			}
		}
		if reprC && !nested.ReprC {
			return layout.Type{}, fmt.Errorf("nested struct type %q is not repr(C)", value)
		}
		return r.resolve(value)
	}
	if enumeration, found := r.enumerations[value]; found {
		if reprC && enumeration.CBase == "" {
			return layout.Type{}, fmt.Errorf("inert enum type %q is not a repr(C) field", value)
		}
		return r.resolve(value)
	}
	if tagged, found := copyScalarTaggedAggregateLayout(value); found && !reprC {
		return tagged, nil
	}
	if !reprC {
		if _, option := hir.OptionElement(value); option {
			return r.resolve(value)
		}
		if _, _, result := hir.ResultElements(value); result {
			return r.resolve(value)
		}
	}
	switch value {
	case hir.TypeI8, hir.TypeI16, hir.TypeU16, hir.TypeU64, hir.TypeISize:
		if reprC {
			return layout.Type{Kind: layout.KindLanguageScalar, Name: value.String()}, nil
		}
		return layout.Type{}, fmt.Errorf("integer transport field %q requires repr(C)", value)
	case hir.TypeF32, hir.TypeF64:
		if reprC || value == hir.TypeF32 {
			return layout.Type{Kind: layout.KindLanguageScalar, Name: value.String()}, nil
		}
		return layout.Type{}, fmt.Errorf("floating field %q requires repr(C)", value)
	case hir.TypeU8, hir.TypeI32, hir.TypeI64, hir.TypeU32, hir.TypeUSize:
		return layout.Type{Kind: layout.KindLanguageScalar, Name: value.String()}, nil
	default:
		if transport, found := cScalarTransportForType(value); found && reprC {
			return layout.Type{Kind: layout.KindCScalar, Name: transport.targetName}, nil
		}
		if _, _, pointer := hir.RawPointerElement(value); pointer {
			return layout.Type{Kind: layout.KindPointer}, nil
		}
		return layout.Type{}, fmt.Errorf("unsupported struct field type %q", value)
	}
}

func (r *aggregateLayoutResolver) resolveEnum(definition mir.EnumType) (layout.Type, error) {
	if definition.CBase != "" {
		return layout.Type{Kind: layout.KindCEnum, Name: definition.CBase}, nil
	}
	if len(definition.Variants) == 0 {
		return layout.Type{}, CapabilityError{Feature: "empty enum type " + strconv.Quote(definition.Type.String())}
	}
	unionFields := []layout.Field{{Name: "unused", Type: layout.Type{Kind: layout.KindLanguageScalar, Name: "u8"}}}
	for variantIndex, variant := range definition.Variants {
		if len(variant.Fields) == 0 {
			continue
		}
		fields := make([]layout.Field, 0, len(variant.Fields))
		for fieldIndex, field := range variant.Fields {
			fieldType, err := r.resolveEnumField(field.Type)
			if err != nil {
				return layout.Type{}, CapabilityError{Feature: "enum type " + strconv.Quote(definition.Type.String()) + " variant " + strconv.Quote(variant.Name) + " field " + strconv.Quote(field.Name) + " of type " + strconv.Quote(field.Type.String())}
			}
			fields = append(fields, layout.Field{Name: fmt.Sprintf("f_%d", fieldIndex), Type: fieldType})
		}
		unionFields = append(unionFields, layout.Field{Name: fmt.Sprintf("v_%d", variantIndex), Type: layout.Type{Kind: layout.KindStruct, Fields: fields}})
	}
	return layout.Type{Kind: layout.KindStruct, Fields: []layout.Field{
		{Name: "tag", Type: layout.Type{Kind: layout.KindLanguageScalar, Name: "u32"}},
		{Name: "payload", Type: layout.Type{Kind: layout.KindUnion, Fields: unionFields}},
	}}, nil
}

func (r *aggregateLayoutResolver) resolveEnumField(value hir.Type) (layout.Type, error) {
	value = canonicalCValueType(value)
	if definition, found := r.structures[value]; found {
		if structHasClosureField(definition) {
			return layout.Type{}, fmt.Errorf("enum field containing closure struct")
		}
		return r.resolve(value)
	}
	if _, found := r.enumerations[value]; found {
		return r.resolve(value)
	}
	if tagged, found := copyScalarTaggedAggregateLayout(value); found {
		return tagged, nil
	}
	if _, option := hir.OptionElement(value); option {
		return r.resolve(value)
	}
	if _, _, result := hir.ResultElements(value); result {
		return r.resolve(value)
	}
	switch value {
	case hir.TypeU8, hir.TypeI32, hir.TypeI64, hir.TypeU32, hir.TypeUSize:
		return layout.Type{Kind: layout.KindLanguageScalar, Name: value.String()}, nil
	default:
		if _, _, pointer := hir.RawPointerElement(value); pointer {
			return layout.Type{Kind: layout.KindPointer}, nil
		}
		return layout.Type{}, fmt.Errorf("unsupported enum field type %q", value)
	}
}

func (r *aggregateLayoutResolver) resolveAggregateTagged(value hir.Type) (layout.Type, bool, error) {
	tag := layout.Field{Name: "tag", Type: layout.Type{Kind: layout.KindLanguageScalar, Name: "u32"}}
	if element, option := hir.OptionElement(value); option {
		payload, found, err := r.resolveAggregateTaggedPayload(element)
		if err != nil {
			return layout.Type{}, true, err
		}
		if !found {
			return layout.Type{}, true, fmt.Errorf("unsupported aggregate-bearing tagged type %q", value)
		}
		return layout.Type{Kind: layout.KindStruct, Fields: []layout.Field{
			tag,
			{Name: "p_0", Type: payload},
		}}, true, nil
	}
	success, failure, result := hir.ResultElements(value)
	if !result {
		return layout.Type{}, false, nil
	}
	successLayout, successFound, err := r.resolveAggregateTaggedPayload(success)
	if err != nil {
		return layout.Type{}, true, err
	}
	failureLayout, failureFound, err := r.resolveAggregateTaggedPayload(failure)
	if err != nil {
		return layout.Type{}, true, err
	}
	if !successFound || !failureFound {
		return layout.Type{}, true, fmt.Errorf("unsupported aggregate-bearing tagged type %q", value)
	}
	return layout.Type{Kind: layout.KindStruct, Fields: []layout.Field{
		tag,
		{Name: "p_0", Type: successLayout},
		{Name: "p_1", Type: failureLayout},
	}}, true, nil
}

func (r *aggregateLayoutResolver) resolveAggregateTaggedPayload(value hir.Type) (layout.Type, bool, error) {
	value = canonicalCValueType(value)
	if tagged, found := copyScalarTaggedAggregateLayout(value); found {
		return tagged, true, nil
	}
	if _, option := hir.OptionElement(value); option {
		resolved, err := r.resolve(value)
		return resolved, true, err
	}
	if _, _, result := hir.ResultElements(value); result {
		resolved, err := r.resolve(value)
		return resolved, true, err
	}
	switch value {
	case hir.TypeU8, hir.TypeI32, hir.TypeI64, hir.TypeU32, hir.TypeUSize:
		return layout.Type{Kind: layout.KindLanguageScalar, Name: value.String()}, true, nil
	}
	if definition, found := r.structures[value]; found {
		if structHasClosureField(definition) {
			return layout.Type{}, false, fmt.Errorf("tagged payload containing closure struct")
		}
		resolved, err := r.resolve(value)
		return resolved, true, err
	}
	if _, found := r.enumerations[value]; found {
		resolved, err := r.resolve(value)
		return resolved, true, err
	}
	return layout.Type{}, false, nil
}

func orderStructDefinitions(definitions []mir.StructType) ([]mir.StructType, error) {
	sorted := slices.Clone(definitions)
	slices.SortFunc(sorted, func(left, right mir.StructType) int {
		return strings.Compare(left.Type.String(), right.Type.String())
	})
	byType := make(map[hir.Type]mir.StructType, len(sorted))
	for _, definition := range sorted {
		if _, duplicate := byType[definition.Type]; duplicate {
			return nil, fmt.Errorf("duplicate C struct type %q", definition.Type)
		}
		byType[definition.Type] = definition
	}
	state := make(map[hir.Type]uint8, len(sorted))
	ordered := make([]mir.StructType, 0, len(sorted))
	var visit func(mir.StructType) error
	visit = func(definition mir.StructType) error {
		switch state[definition.Type] {
		case 1:
			return CapabilityError{Feature: "recursive struct dependency involving " + strconv.Quote(definition.Type.String())}
		case 2:
			return nil
		}
		state[definition.Type] = 1
		dependencies := make([]hir.Type, 0, len(definition.Fields))
		for _, field := range definition.Fields {
			dependency := field.Type
			if element, _, array := hir.FixedArrayParts(dependency); array {
				dependency = element
			}
			if _, nested := byType[dependency]; nested {
				dependencies = append(dependencies, dependency)
			}
		}
		slices.SortFunc(dependencies, func(left, right hir.Type) int { return strings.Compare(left.String(), right.String()) })
		for _, dependency := range slices.Compact(dependencies) {
			if err := visit(byType[dependency]); err != nil {
				return err
			}
		}
		state[definition.Type] = 2
		ordered = append(ordered, definition)
		return nil
	}
	for _, definition := range sorted {
		if err := visit(definition); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

type aggregateEmissionNode struct {
	typ         hir.Type
	structure   int
	enumeration int
	tagged      int
	array       int
}

func (e *emissionAnalysis) aggregateEmissionOrder() ([]aggregateEmissionNode, error) {
	nodes := make(map[hir.Type]aggregateEmissionNode, len(e.structTypes)+len(e.enumTypes))
	for index, value := range e.structTypes {
		nodes[value.definition.Type] = aggregateEmissionNode{typ: value.definition.Type, structure: index, enumeration: -1, tagged: -1, array: -1}
	}
	for index, value := range e.enumTypes {
		nodes[value.definition.Type] = aggregateEmissionNode{typ: value.definition.Type, structure: -1, enumeration: index, tagged: -1, array: -1}
	}
	for index := range e.taggedTypes {
		if !e.taggedParticipatesInAggregateGraph(index) {
			continue
		}
		value := e.taggedTypes[index]
		nodes[value.typ] = aggregateEmissionNode{typ: value.typ, structure: -1, enumeration: -1, tagged: index, array: -1}
	}
	for index, value := range e.arrayTypes {
		if !hir.ArrayStorageElement(value.element) {
			nodes[value.typ] = aggregateEmissionNode{typ: value.typ, structure: -1, enumeration: -1, tagged: -1, array: index}
		}
	}
	roots := make([]hir.Type, 0, len(nodes))
	for _, value := range e.structTypes {
		roots = append(roots, value.definition.Type)
	}
	for _, value := range e.enumTypes {
		roots = append(roots, value.definition.Type)
	}
	for index := range e.taggedTypes {
		if e.taggedParticipatesInAggregateGraph(index) {
			roots = append(roots, e.taggedTypes[index].typ)
		}
	}
	for _, value := range e.arrayTypes {
		if !hir.ArrayStorageElement(value.element) {
			roots = append(roots, value.typ)
		}
	}
	state := make(map[hir.Type]uint8, len(nodes))
	ordered := make([]aggregateEmissionNode, 0, len(nodes))
	var visit func(hir.Type) error
	visit = func(typ hir.Type) error {
		if state[typ] == 2 {
			return nil
		}
		if state[typ] == 1 {
			return CapabilityError{Feature: "recursive aggregate emission dependency involving " + strconv.Quote(typ.String())}
		}
		state[typ] = 1
		node := nodes[typ]
		dependencies := make([]hir.Type, 0)
		if node.structure >= 0 {
			for _, field := range e.structTypes[node.structure].definition.Fields {
				if _, found := nodes[canonicalCValueType(field.Type)]; found {
					dependencies = append(dependencies, canonicalCValueType(field.Type))
				}
			}
		} else if node.enumeration >= 0 {
			for _, variant := range e.enumTypes[node.enumeration].definition.Variants {
				for _, field := range variant.Fields {
					if _, found := nodes[canonicalCValueType(field.Type)]; found {
						dependencies = append(dependencies, canonicalCValueType(field.Type))
					}
				}
			}
		} else if node.array >= 0 {
			element := canonicalCValueType(e.arrayTypes[node.array].element)
			if _, found := nodes[element]; found {
				dependencies = append(dependencies, element)
			}
		} else {
			for _, payload := range e.taggedTypes[node.tagged].payloads {
				if _, found := nodes[canonicalCValueType(payload)]; found {
					dependencies = append(dependencies, canonicalCValueType(payload))
				}
			}
		}
		slices.SortFunc(dependencies, func(left, right hir.Type) int { return strings.Compare(left.String(), right.String()) })
		for _, dependency := range slices.Compact(dependencies) {
			if err := visit(dependency); err != nil {
				return err
			}
		}
		state[typ] = 2
		ordered = append(ordered, node)
		return nil
	}
	for _, typ := range roots {
		if err := visit(typ); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func (e *emitter) emitAggregateTypes(output *strings.Builder) error {
	ordered, err := e.analysis.aggregateEmissionOrder()
	if err != nil {
		return err
	}
	for _, node := range ordered {
		if node.structure >= 0 {
			if e.headerStructs[node.structure] {
				continue
			}
			if err := e.emitStructType(output, node.structure); err != nil {
				return err
			}
		} else if node.enumeration >= 0 {
			if err := e.emitEnumType(output, node.enumeration); err != nil {
				return err
			}
		} else if node.array >= 0 {
			if err := e.emitArrayType(output, node.array); err != nil {
				return err
			}
		} else {
			if err := e.emitTaggedType(output, node.tagged); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *emitter) emitStructType(output *strings.Builder, index int) error {
	return e.emitStructTypeWithLabel(output, index, fmt.Sprintf("struct %d", index))
}

func (e *emitter) emitStructTypeWithLabel(output *strings.Builder, index int, label string) error {
	if err := e.emitStructDeclaration(output, index); err != nil {
		return err
	}
	assertion, alignment := e.layoutKeywords()
	e.emitStructLayoutAssertions(output, index, label, assertion, alignment)
	output.WriteByte('\n')
	return nil
}

func (e *emitter) emitStructDeclaration(output *strings.Builder, index int) error {
	structure := e.analysis.structTypes[index]
	cType := e.analysis.structCTypeName(index)
	if structure.definition.Packed || structure.definition.Alignment != 0 {
		if e.analysis.targetSpec.OperatingSystem != "linux" || e.cxx23 {
			return CapabilityError{Feature: "explicit struct layout requires Linux C11"}
		}
		if structure.definition.Packed {
			output.WriteString("typedef struct __attribute__((__packed__)) {\n")
		} else {
			fmt.Fprintf(output, "typedef struct __attribute__((__aligned__(%d))) {\n", structure.definition.Alignment)
		}
	} else if structure.definition.ReprC {
		fmt.Fprintf(output, "%s {\n", cType)
	} else {
		output.WriteString("typedef struct {\n")
	}
	if len(structure.definition.Fields) == 0 {
		output.WriteString("    uint8_t f_0;\n")
	}
	for fieldIndex, field := range structure.definition.Fields {
		if structure.definition.ReprC && e.analysis.reprCArrayField(field.Type) {
			element, length, _ := hir.FixedArrayParts(field.Type)
			cType, err := e.analysis.cValueType(element)
			if err != nil {
				return err
			}
			fmt.Fprintf(output, "    %s %s[UINT64_C(%d)];\n", cType, field.Name, length)
			continue
		}
		cType, err := e.analysis.cValueType(field.Type)
		if err != nil {
			return fmt.Errorf("emit struct %q field %q: %w", structure.definition.Type, field.Name, err)
		}
		fmt.Fprintf(output, "    %s %s;\n", cType, e.analysis.structCFieldName(index, fieldIndex))
	}
	if structure.definition.ReprC {
		output.WriteString("};\n")
	} else {
		fmt.Fprintf(output, "} %s;\n", cType)
	}
	return nil
}

func (e *emitter) emitStructLayoutAssertions(output *strings.Builder, index int, label, assertion, alignment string) {
	structure := e.analysis.structTypes[index]
	cType := e.analysis.structCTypeName(index)
	fmt.Fprintf(output, "%s(sizeof(%s) == UINT64_C(%d), \"fairyc %s size\");\n", assertion, cType, structure.layout.SizeBytes, label)
	fmt.Fprintf(output, "%s(%s(%s) == UINT64_C(%d), \"fairyc %s alignment\");\n", assertion, alignment, cType, structure.layout.AlignmentBytes, label)
	for fieldIndex, field := range structure.layout.Fields {
		fmt.Fprintf(output, "%s(offsetof(%s, %s) == UINT64_C(%d), \"fairyc %s field %d offset\");\n", assertion, cType, e.analysis.structCFieldName(index, fieldIndex), field.OffsetBytes, label, fieldIndex)
	}
}

func (e *emitter) emitEnumType(output *strings.Builder, enumIndex int) error {
	enumeration := e.analysis.enumTypes[enumIndex]
	if enumeration.definition.CBase != "" {
		return e.emitCEnumType(output, enumIndex)
	}
	output.WriteString("typedef union {\n    uint8_t unused;\n")
	for variantIndex, variant := range enumeration.definition.Variants {
		if len(variant.Fields) == 0 {
			continue
		}
		output.WriteString("    struct {\n")
		for fieldIndex, field := range variant.Fields {
			cType, err := e.analysis.enumPayloadCType(field.Type)
			if err != nil {
				return fmt.Errorf("emit enum %q variant %q field %q: %w", enumeration.definition.Type, variant.Name, field.Name, err)
			}
			fmt.Fprintf(output, "        %s f_%d;\n", cType, fieldIndex)
		}
		fmt.Fprintf(output, "    } v_%d;\n", variantIndex)
	}
	fmt.Fprintf(output, "} fy_enum_payload_%d;\n", enumIndex)
	fmt.Fprintf(output, "typedef struct { uint32_t tag; fy_enum_payload_%d payload; } fy_enum_%d;\n", enumIndex, enumIndex)
	fmt.Fprintf(output, "_Static_assert(sizeof(fy_enum_%d) == UINT64_C(%d), \"fairyc enum %d size\");\n", enumIndex, enumeration.layout.SizeBytes, enumIndex)
	fmt.Fprintf(output, "_Static_assert(_Alignof(fy_enum_%d) == UINT64_C(%d), \"fairyc enum %d alignment\");\n", enumIndex, enumeration.layout.AlignmentBytes, enumIndex)
	for fieldIndex, field := range enumeration.layout.Fields {
		fmt.Fprintf(output, "_Static_assert(offsetof(fy_enum_%d, %s) == UINT64_C(%d), \"fairyc enum %d field %d offset\");\n", enumIndex, field.Name, field.OffsetBytes, enumIndex, fieldIndex)
	}
	output.WriteByte('\n')
	return nil
}
