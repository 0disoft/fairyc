package semantic

import (
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/hir"
)

func (value Diagnostic) SourceReport() diagnostic.SourceReport {
	var expected, actual string
	if value.Code == "E1006" && value.ExpectedType != (hir.Type{}) && value.ActualType != (hir.Type{}) {
		expected, actual = value.ExpectedType.String(), value.ActualType.String()
	}
	message := diagnostic.SemanticMessage(value.Code, expected, actual)
	if value.Code == "E7103" && value.ExecutionViolation != "" {
		message = value.ExecutionViolation
	}
	if value.Code == "E1110" {
		message = "cannot move or modify " + value.ResourceName + " while " + value.DependentName + " depends on it. End all dependent scopes or close each child with @closes first."
	}
	if value.Code == "E1101" && value.ResourceName != "" {
		message += " (" + value.ResourceName + "). Use it before the move or borrow with ref if the earlier call only needs access."
	}
	return diagnostic.SourceReport{
		Code: value.Code, Message: message,
		Span: diagnostic.Span{StartByte: value.Primary.StartByte, EndByte: value.Primary.EndByte},
	}
}

func (value Unsupported) SourceReport() diagnostic.SourceReport {
	return diagnostic.SourceReport{
		Code: diagnostic.UnsupportedSourceCode, Message: value.Feature,
		Span: diagnostic.Span{StartByte: value.Span.StartByte, EndByte: value.Span.EndByte},
	}
}
