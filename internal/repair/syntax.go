package repair

import "github.com/0disoft/fairyc/internal/diagnostic"

func Punctuation(diag diagnostic.Diagnostic) (string, bool) {
	switch diag.Token {
	case ";", ",", ")", "]", "}", ">":
	default:
		return "", false
	}
	switch {
	case diag.Code == "E0007" && diag.Repair == diagnostic.RepairInsert && diag.Span.StartByte == diag.Span.EndByte:
		return diag.Token, true
	case diag.Code == "E0008" && diag.Repair == diagnostic.RepairSkip && diag.Span.EndByte-diag.Span.StartByte == len(diag.Token):
		return "", true
	default:
		return "", false
	}
}

// A recovered delimiter at the next line belongs before the newline.
func InsertionOffset(text []byte, at int) int {
	start := at
	newline := false
	for start > 0 && start <= len(text) {
		switch text[start-1] {
		case '\r', '\n':
			newline = true
		case ' ', '\t':
		default:
			if newline {
				return start
			}
			return at
		}
		start--
	}
	if newline {
		return start
	}
	return at
}
