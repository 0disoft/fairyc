package diagnostic

import (
	"fmt"
	"regexp"
)

// SourceReport is the code, wording and byte range of one source diagnostic.
// Callers own file lookup and any conversion to a display position.
type SourceReport struct {
	Code    string
	Message string
	Span    Span
}

func (value Diagnostic) SourceReport() SourceReport {
	return SourceReport{Code: value.Code, Message: syntaxSummary(value), Span: value.Span}
}

func syntaxSummary(value Diagnostic) string {
	switch value.Code {
	case "E0001":
		return "invalid UTF-8 or unsupported identifier syntax"
	case "E0002":
		return "module declaration does not match the source-root-relative file path"
	case "E0003":
		return "invalid Stage 0 import"
	case "E0004":
		return "invalid numeric literal"
	case "E0005":
		return "invalid string escape or unterminated string"
	case "E0006":
		return "C-string contains an interior NUL"
	case "E0007":
		if value.Token != "" {
			return fmt.Sprintf("expected %q", value.Token)
		}
		return "required token is missing"
	case "E0008":
		return "unexpected token"
	case "E0009":
		return "comparison operators require explicit grouping"
	case "E0010":
		return "frontend resource budget exhausted"
	default:
		if entry, found := Lookup(value.Code); found {
			return entry.Meaning
		}
		return "frontend diagnostic"
	}
}

func semanticDiagnosticSummary(code string) string {
	switch code {
	case "E0101":
		return "unresolved name or path"
	case "E0102":
		return "duplicate declaration in one scope"
	case "E0103":
		return "item is not visible from this module"
	case "E1006":
		return "incompatible expected and actual types"
	case "E1007":
		return "condition or logical operand must be bool"
	case "E1008":
		return "assignment target is not mutable"
	case "E1009":
		return "return value does not match the declared result type"
	case "E1010":
		return "call argument count does not match the declaration"
	case "E1012":
		return "break and continue require an enclosing loop"
	case "E1101":
		return "resource is used after ownership was moved"
	case "E1103":
		return "moving a field out of a resource is not supported"
	case "E1104":
		return "branch join leaves resource ownership path-dependent"
	case "E1105":
		return "loop body changes the resource state required by the next iteration"
	case "E3101":
		return "Region-derived value escapes its lexical region"
	case "E3102":
		return "plain Region placement cannot contain a resource that needs drop"
	case "E3103":
		return "compiler-owned Region capability cannot be stored"
	case "E3104":
		return "compiler-owned Region capability cannot be constructed directly"
	case "E4101":
		return "Result value must be returned, propagated, matched, or explicitly discarded"
	case "E4102":
		return "postfix ? requires a Result value"
	case "E4103":
		return "propagated Result error type does not match the enclosing return type"
	case "E4201":
		return "@must_use must appear once without arguments on a callable with an eligible inert result"
	case "E4202":
		return "@must_use call result must be consumed or explicitly discarded"
	case "E5106":
		return "@link_name requires exactly one nonempty string and may appear only once"
	default:
		if entry, found := Lookup(code); found {
			return entry.Meaning
		}
		return "semantic diagnostic"
	}
}

var diagnosticPackageQualifier = regexp.MustCompile(`\$p[0-9]+::`)

// SemanticMessage formats the shared text for an analyzed source diagnostic.
func SemanticMessage(code, expected, actual string) string {
	summary := semanticDiagnosticSummary(code)
	if code != "E1006" || expected == "" || actual == "" {
		return summary
	}
	shortExpected := diagnosticPackageQualifier.ReplaceAllString(expected, "")
	shortActual := diagnosticPackageQualifier.ReplaceAllString(actual, "")
	if shortExpected != shortActual {
		expected, actual = shortExpected, shortActual
	}
	return fmt.Sprintf("%s: expected %q, got %q", summary, expected, actual)
}
