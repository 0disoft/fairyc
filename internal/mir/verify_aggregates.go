package mir

import (
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
)

func verifyEnumTypes(definitions []EnumType) (map[hir.Type]*EnumType, []VerificationError) {
	enums := make(map[hir.Type]*EnumType, len(definitions))
	var failures []VerificationError
	for index := range definitions {
		if verificationReportsFull(failures) {
			return nil, failures
		}
		definition := &definitions[index]
		entity := fallbackEntity(definition.Entity, enumTypeEntity(definition.Type))
		if definition.Type == hir.ParseType("") || definition.Type == hir.TypeInvalid || definition.Name == "" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateIdentity, Entity: entity, Detail: "enum definition has no concrete identity"})
			continue
		}
		if _, duplicate := enums[definition.Type]; duplicate {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateIdentity, Entity: entity, Detail: "enum definition is duplicated"})
			continue
		}
		enums[definition.Type] = definition
		if definition.CBase != "" {
			capacity := hir.CEnumVariantCapacity(definition.CBase)
			if capacity == 0 || len(definition.Variants) == 0 || uint64(len(definition.Variants)) > capacity {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "invalid C enum base or discriminant range"})
			}
			for _, variant := range definition.Variants {
				if verificationReportsFull(failures) {
					return nil, failures
				}
				if len(variant.Fields) != 0 {
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "C enum has payload fields"})
				}
			}
		}
		variantNames := make(map[string]struct{}, len(definition.Variants))
		for _, variant := range definition.Variants {
			if verificationReportsFull(failures) {
				return nil, failures
			}
			if variant.Name == "" {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "enum definition has an empty variant"})
				continue
			}
			if _, duplicate := variantNames[variant.Name]; duplicate {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "enum definition has a duplicate variant"})
				continue
			}
			variantNames[variant.Name] = struct{}{}
			fieldNames := make(map[string]struct{}, len(variant.Fields))
			for _, field := range variant.Fields {
				if verificationReportsFull(failures) {
					return nil, failures
				}
				if field.Name == "" || field.Type == hir.ParseType("") || field.Type == hir.TypeInvalid {
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "enum definition has an invalid payload field"})
					continue
				}
				if _, duplicate := fieldNames[field.Name]; duplicate {
					failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "enum definition has a duplicate payload field"})
					continue
				}
				fieldNames[field.Name] = struct{}{}
			}
		}
	}
	return enums, failures
}

func verifyStructTypes(definitions []StructType, enums map[hir.Type]*EnumType) (map[hir.Type]*StructType, []VerificationError) {
	structs := make(map[hir.Type]*StructType, len(definitions))
	var failures []VerificationError
	for index := range definitions {
		if verificationReportsFull(failures) {
			return nil, failures
		}
		definition := &definitions[index]
		entity := fallbackEntity(definition.Entity, structTypeEntity(definition.Type))
		if definition.Type == hir.ParseType("") || definition.Type == hir.TypeInvalid || definition.Name == "" {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateIdentity, Entity: entity, Detail: "struct definition has no concrete identity"})
			continue
		}
		if _, duplicate := structs[definition.Type]; duplicate {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateIdentity, Entity: entity, Detail: "struct definition is duplicated"})
			continue
		}
		structs[definition.Type] = definition
		if n := definition.Alignment; (definition.Packed || n != 0) && (definition.ReprC || len(definition.Fields) == 0 || n > 4096 || n&(n-1) != 0 || n != 0 && definition.Packed) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "invalid explicit layout"})
		}
		if definition.ReprC && len(definition.Fields) == 0 {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "repr(C) struct definition is empty"})
		}
		fieldNames := make(map[string]struct{}, len(definition.Fields))
		for _, field := range definition.Fields {
			if verificationReportsFull(failures) {
				return nil, failures
			}
			if definition.Packed && !hir.PackableScalar(field.Type) || field.Name == "" || field.Type == hir.ParseType("") || field.Type == hir.TypeInvalid {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "struct definition has an invalid field"})
				continue
			}
			if _, duplicate := fieldNames[field.Name]; duplicate {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "struct definition has a duplicate field"})
				continue
			}
			fieldNames[field.Name] = struct{}{}
		}
	}
	properties := typeProperties{structs: structs, enums: enums}
	for _, definition := range definitions {
		if verificationReportsFull(failures) {
			return nil, failures
		}
		for _, field := range definition.Fields {
			if verificationReportsFull(failures) {
				return nil, failures
			}
			allowed := properties.inlineArrayField(field.Type)
			if definition.ReprC {
				allowed = hir.ReprCArrayField(field.Type) || hir.CEnumArray(field.Type, properties.cEnumBase) || properties.cRecordArray(field.Type)
			}
			if _, _, array := hir.FixedArrayParts(field.Type); array && !allowed {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: fallbackEntity(definition.Entity, definition.Type.String()), Detail: "invalid inline array struct field"})
			}
		}
	}
	return structs, failures
}

func verifyResourceTypes(definitions []ResourceType) (map[hir.Type]*ResourceType, []VerificationError) {
	resources := make(map[hir.Type]*ResourceType, len(definitions))
	var failures []VerificationError
	for index := range definitions {
		if verificationReportsFull(failures) {
			return nil, failures
		}
		definition := &definitions[index]
		entity := fallbackEntity(definition.Entity, resourceTypeEntity(definition.Type))
		if definition.Type == hir.ParseType("") || definition.Type == hir.TypeInvalid {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateIdentity, Entity: entity, Detail: "resource definition has no concrete type"})
			continue
		}
		if !slices.Equal(definition.DropEffects, hir.CanonicalEffects(definition.DropEffects)) {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeDropGlue, Entity: entity, Detail: "drop effects are not canonical"})
		}
		for _, effect := range definition.DropEffects {
			if verificationReportsFull(failures) {
				return nil, failures
			}
			if _, valid := hir.ParseEffect(string(effect)); !valid {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeDropGlue, Entity: entity, Detail: "drop effect is outside the Stage 0 vocabulary"})
				break
			}
		}
		if _, duplicate := resources[definition.Type]; duplicate {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateIdentity, Entity: entity, Detail: "resource definition is duplicated"})
			continue
		}
		resources[definition.Type] = definition
		if definition.DropKind != hir.ResourceDropEmpty && definition.DropKind != hir.ResourceDropNonEmpty {
			failures = appendVerificationErrors(failures, VerificationError{Code: CodeDropGlue, Entity: entity, Detail: "resource definition has unsupported drop behavior"})
		}
		fieldNames := make(map[string]struct{}, len(definition.Fields))
		for _, field := range definition.Fields {
			if verificationReportsFull(failures) {
				return nil, failures
			}
			if field.Name == "" || field.Type == hir.ParseType("") || field.Type == hir.TypeInvalid {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "resource definition has an invalid field"})
				continue
			}
			if _, duplicate := fieldNames[field.Name]; duplicate {
				failures = appendVerificationErrors(failures, VerificationError{Code: CodeAggregateFields, Entity: entity, Detail: "resource definition has a duplicate field"})
				continue
			}
			fieldNames[field.Name] = struct{}{}
		}
	}
	return resources, failures
}

func enumVariantNames(variants []EnumVariant) []string {
	result := make([]string, len(variants))
	for index := range variants {
		result[index] = variants[index].Name
	}
	return result
}

func uniqueNonEmpty(values []string) bool {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value == "" {
			return false
		}
		if _, duplicate := seen[value]; duplicate {
			return false
		}
		seen[value] = struct{}{}
	}
	return true
}

func containsDefinedResource(value hir.Type, definitions map[hir.Type]*ResourceType) bool {
	if definitions[value] != nil {
		return true
	}
	if len(definitions) == 0 {
		return false
	}
	return hir.ContainsTaggedType(value, func(current hir.Type) bool {
		return definitions[current] != nil
	})
}

func resourceFieldNames(fields []ResourceField) []string {
	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.Name)
	}
	return names
}

func structFieldNames(fields []StructField) []string {
	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.Name)
	}
	return names
}

func resourceField(fields []ResourceField, name string) (ResourceField, bool) {
	for _, field := range fields {
		if field.Name == name {
			return field, true
		}
	}
	return ResourceField{}, false
}

func structField(fields []StructField, name string) (StructField, bool) {
	for _, field := range fields {
		if field.Name == name {
			return field, true
		}
	}
	return StructField{}, false
}

func fieldAggregateType(value hir.Type) hir.Type {
	if element, _, borrow := hir.BorrowElement(value); borrow {
		return element
	}
	return value
}
