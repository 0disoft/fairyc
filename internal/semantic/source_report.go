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
	return diagnostic.SourceReport{
		Code: value.Code, Message: diagnostic.SemanticMessage(value.Code, expected, actual),
		Span: diagnostic.Span{StartByte: value.Primary.StartByte, EndByte: value.Primary.EndByte},
	}
}

func (value Unsupported) SourceReport() diagnostic.SourceReport {
	return diagnostic.SourceReport{
		Code: diagnostic.UnsupportedSourceCode, Message: value.Feature,
		Span: diagnostic.Span{StartByte: value.Span.StartByte, EndByte: value.Span.EndByte},
	}
}
