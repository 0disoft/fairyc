package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/cstdlibcontract"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type cIdentifierScope uint8

const (
	cIdentifierFileScope cIdentifierScope = iota
	cIdentifierMemberScope
)

func validCABIRecordIdentifier(value string) bool {
	return validCIdentifier(value, cIdentifierFileScope) && !reservedBackendCRecordName(value)
}

func validCABIMemberIdentifier(value string) bool {
	return validCIdentifier(value, cIdentifierMemberScope)
}

func validateCXXRecordNames(tag string, fields []mir.StructField) error {
	if cxxReservedIdentifier(tag) || cxxStandardHeaderName(tag) {
		return fmt.Errorf("C++23 cannot declare C ABI record %q: reserved identifier", tag)
	}
	for _, field := range fields {
		if cxxReservedIdentifier(field.Name) {
			return fmt.Errorf("C++23 cannot declare C ABI record %q field %q: reserved identifier", tag, field.Name)
		}
	}
	return nil
}

// C permits a struct tag to share a typedef name. C++ puts the tag in
// the same namespace as the typedefs from the public header's includes.
func cxxStandardHeaderName(name string) bool {
	switch name {
	case "int8_t", "int16_t", "int32_t", "int64_t", "intmax_t", "intptr_t",
		"uint8_t", "uint16_t", "uint32_t", "uint64_t", "uintmax_t", "uintptr_t",
		"int_fast8_t", "int_fast16_t", "int_fast32_t", "int_fast64_t",
		"uint_fast8_t", "uint_fast16_t", "uint_fast32_t", "uint_fast64_t",
		"int_least8_t", "int_least16_t", "int_least32_t", "int_least64_t",
		"uint_least8_t", "uint_least16_t", "uint_least32_t", "uint_least64_t",
		"max_align_t", "nullptr_t", "ptrdiff_t", "size_t", "std", "wint_t":
		return true
	default:
		return false
	}
}

// These C++23 keywords can pass the existing C11 name checks. C++ also
// reserves a double underscore anywhere in the identifier.
func cxxReservedIdentifier(name string) bool {
	switch name {
	case "alignas", "alignof", "and", "and_eq", "asm", "bitand", "bitor", "bool",
		"catch", "char8_t", "char16_t", "char32_t", "class", "compl", "concept",
		"const_cast", "consteval", "constexpr", "constinit", "co_await", "co_return", "co_yield",
		"decltype", "delete", "dynamic_cast", "explicit", "export", "false", "friend",
		"mutable", "namespace", "new", "noexcept", "not", "not_eq", "nullptr", "operator",
		"or", "or_eq", "private", "protected", "public", "reinterpret_cast", "requires",
		"static_assert", "static_cast", "template", "this", "thread_local", "throw", "true", "try",
		"typeid", "typename", "using", "virtual", "wchar_t", "xor", "xor_eq":
		return true
	default:
		return strings.Contains(name, "__")
	}
}

func validExternalCIdentifier(value string, targetID target.ID) bool {
	if value == "main" || !validCIdentifier(value, cIdentifierFileScope) {
		return false
	}
	if strings.HasPrefix(value, "fy_") && !cstdlibcontract.AdmittedForTarget(value, targetID) {
		return false
	}
	return true
}

func validCIdentifier(value string, scope cIdentifierScope) bool {
	if value == "" || reservedCImplementationIdentifier(value, scope) || strings.HasPrefix(value, "FY_") || strings.HasPrefix(value, "fy_c_callback_") {
		return false
	}
	if _, reserved := generatedCNames[value]; reserved {
		return false
	}
	if _, reserved := cHeaderMacroNames[value]; reserved {
		return false
	}
	for index, character := range value {
		if character > 0x7f || !(character == '_' || character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || index > 0 && character >= '0' && character <= '9') {
			return false
		}
	}
	_, keyword := c11Keywords[value]
	return !keyword
}

func reservedCImplementationIdentifier(value string, scope cIdentifierScope) bool {
	if !strings.HasPrefix(value, "_") {
		return false
	}
	if scope == cIdentifierFileScope || strings.HasPrefix(value, "__") {
		return true
	}
	return len(value) > 1 && value[1] >= 'A' && value[1] <= 'Z'
}

func reservedBackendCRecordName(value string) bool {
	switch value {
	case "fy_region", "fy_byte_slice", "fy_mut_byte_slice", "fy_i64_slice", "fy_mut_i64_slice", "fy_i32_slice", "fy_mut_i32_slice", "fy_u32_slice", "fy_mut_u32_slice", "fy_usize_slice", "fy_mut_usize_slice", "fy_struct_slice", "fy_str":
		return true
	default:
		return false
	}
}

var generatedCNames = map[string]struct{}{
	"fy_c_callback_i32_userdata": {},
	"int8_t":                     {}, "int16_t": {}, "uint16_t": {}, "intptr_t": {},
	"uint8_t": {}, "int32_t": {}, "uint32_t": {}, "uint64_t": {}, "uintptr_t": {}, "size_t": {}, "ssize_t": {},
	"UINT8_C": {}, "INT32_C": {}, "UINT32_C": {}, "UINT64_C": {},
	"INT32_MIN": {}, "INT32_MAX": {}, "UINT8_MAX": {}, "UINT32_MAX": {}, "UINTPTR_MAX": {},
}

var cHeaderMacroNames = map[string]struct{}{
	"FLT_RADIX": {}, "FLT_ROUNDS": {}, "FLT_EVAL_METHOD": {}, "DECIMAL_DIG": {},
	"FLT_MANT_DIG": {}, "FLT_DIG": {}, "FLT_DECIMAL_DIG": {}, "FLT_MIN_EXP": {}, "FLT_MIN_10_EXP": {}, "FLT_MAX_EXP": {}, "FLT_MAX_10_EXP": {}, "FLT_MAX": {}, "FLT_EPSILON": {}, "FLT_MIN": {}, "FLT_TRUE_MIN": {}, "FLT_HAS_SUBNORM": {},
	"DBL_MANT_DIG": {}, "DBL_DIG": {}, "DBL_DECIMAL_DIG": {}, "DBL_MIN_EXP": {}, "DBL_MIN_10_EXP": {}, "DBL_MAX_EXP": {}, "DBL_MAX_10_EXP": {}, "DBL_MAX": {}, "DBL_EPSILON": {}, "DBL_MIN": {}, "DBL_TRUE_MIN": {}, "DBL_HAS_SUBNORM": {},
	"LDBL_MANT_DIG": {}, "LDBL_DIG": {}, "LDBL_DECIMAL_DIG": {}, "LDBL_MIN_EXP": {}, "LDBL_MIN_10_EXP": {}, "LDBL_MAX_EXP": {}, "LDBL_MAX_10_EXP": {}, "LDBL_MAX": {}, "LDBL_EPSILON": {}, "LDBL_MIN": {}, "LDBL_TRUE_MIN": {}, "LDBL_HAS_SUBNORM": {},
	"NULL": {}, "offsetof": {},
	"INT8_C": {}, "INT16_C": {}, "INT64_C": {},
	"UINT16_C": {}, "UINT32_C": {}, "UINT64_C": {},
	"INT8_MIN": {}, "INT16_MIN": {}, "INT64_MIN": {},
	"INT8_MAX": {}, "INT16_MAX": {}, "INT64_MAX": {},
	"UINT16_MAX": {}, "UINT64_MAX": {},
	"INT_LEAST8_MIN": {}, "INT_LEAST16_MIN": {}, "INT_LEAST32_MIN": {}, "INT_LEAST64_MIN": {},
	"INT_LEAST8_MAX": {}, "INT_LEAST16_MAX": {}, "INT_LEAST32_MAX": {}, "INT_LEAST64_MAX": {},
	"UINT_LEAST8_MAX": {}, "UINT_LEAST16_MAX": {}, "UINT_LEAST32_MAX": {}, "UINT_LEAST64_MAX": {},
	"INT_FAST8_MIN": {}, "INT_FAST16_MIN": {}, "INT_FAST32_MIN": {}, "INT_FAST64_MIN": {},
	"INT_FAST8_MAX": {}, "INT_FAST16_MAX": {}, "INT_FAST32_MAX": {}, "INT_FAST64_MAX": {},
	"UINT_FAST8_MAX": {}, "UINT_FAST16_MAX": {}, "UINT_FAST32_MAX": {}, "UINT_FAST64_MAX": {},
	"INTPTR_MIN": {}, "INTPTR_MAX": {}, "UINTPTR_MAX": {},
	"INTMAX_MIN": {}, "INTMAX_MAX": {}, "UINTMAX_MAX": {},
	"PTRDIFF_MIN": {}, "PTRDIFF_MAX": {}, "SIG_ATOMIC_MIN": {}, "SIG_ATOMIC_MAX": {},
	"SIZE_MAX": {}, "WCHAR_MIN": {}, "WCHAR_MAX": {}, "WINT_MIN": {}, "WINT_MAX": {},
}

var c11Keywords = map[string]struct{}{
	"auto": {}, "break": {}, "case": {}, "char": {}, "const": {}, "continue": {}, "default": {},
	"do": {}, "double": {}, "else": {}, "enum": {}, "extern": {}, "float": {}, "for": {}, "goto": {},
	"if": {}, "inline": {}, "int": {}, "long": {}, "register": {}, "restrict": {}, "return": {},
	"short": {}, "signed": {}, "sizeof": {}, "static": {}, "struct": {}, "switch": {}, "typedef": {},
	"union": {}, "unsigned": {}, "void": {}, "volatile": {}, "while": {}, "_Alignas": {}, "_Alignof": {},
	"_Atomic": {}, "_Bool": {}, "_Complex": {}, "_Generic": {}, "_Imaginary": {}, "_Noreturn": {},
	"_Static_assert": {}, "_Thread_local": {},
}
