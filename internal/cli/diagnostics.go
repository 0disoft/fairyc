package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/semantic"
)

func writeDiagnostics(writer io.Writer, relativePath string, sourceBytes []byte, values []diagnostic.Diagnostic) error {
	positions := diagnosticPositionIndex{source: sourceBytes}
	for _, value := range values {
		report := value.SourceReport()
		line, column := positions.position(report.Span.StartByte)
		if _, err := fmt.Fprintf(
			writer,
			"%s:%d:%d: %s: %s [bytes %d..%d, repair=%s]\n",
			safeDisplayPath(relativePath),
			line,
			column,
			report.Code,
			report.Message,
			report.Span.StartByte,
			report.Span.EndByte,
			value.Repair,
		); err != nil {
			return err
		}
	}
	return nil
}

func writeSemanticDiagnostics(writer io.Writer, sources map[string][]byte, values []semantic.Diagnostic) error {
	positions := make(map[string]*diagnosticPositionIndex)
	position := func(path string, offset int) (int, int) {
		index := positions[path]
		if index == nil {
			index = &diagnosticPositionIndex{source: sources[path]}
			positions[path] = index
		}
		return index.position(offset)
	}
	for _, value := range values {
		report := value.SourceReport()
		line, column := position(value.Primary.Source, report.Span.StartByte)
		if _, err := fmt.Fprintf(
			writer,
			"%s:%d:%d: %s: %s [bytes %d..%d]\n",
			safeDisplayPath(value.Primary.Source),
			line,
			column,
			report.Code,
			report.Message,
			report.Span.StartByte,
			report.Span.EndByte,
		); err != nil {
			return err
		}
		for _, related := range value.Related {
			relatedLine, relatedColumn := position(related.Span.Source, related.Span.StartByte)
			if _, err := fmt.Fprintf(
				writer,
				"  %s: %s:%d:%d [bytes %d..%d]\n",
				related.Role,
				safeDisplayPath(related.Span.Source),
				relatedLine,
				relatedColumn,
				related.Span.StartByte,
				related.Span.EndByte,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeUnsupportedSemantics(writer io.Writer, values []semantic.Unsupported) error {
	return writeUnsupportedSemanticsWithLabel(writer, values, "experimental semantic subset")
}

func writeStableUnsupportedSemantics(writer io.Writer, values []semantic.Unsupported) error {
	return writeUnsupportedSemanticsWithLabel(writer, values, "semantic subset")
}

func writeUnsupportedSemanticsWithLabel(writer io.Writer, values []semantic.Unsupported, label string) error {
	for _, value := range values {
		if _, err := fmt.Fprintf(
			writer,
			"fairyc: %s does not support %s at %s [bytes %d..%d]\n",
			label,
			value.Feature,
			safeDisplayPath(value.Span.Source),
			value.Span.StartByte,
			value.Span.EndByte,
		); err != nil {
			return err
		}
	}
	return nil
}

func safeDisplayPath(relativePath string) string {
	if strings.ContainsAny(relativePath, "\r\n\t") {
		return strconv.Quote(relativePath)
	}
	return relativePath
}
