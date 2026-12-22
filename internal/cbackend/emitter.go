package cbackend

import "strings"

// emitter owns only output state and a read-only analyzed plan.
// Each emission gets its own builder, so a completed plan can be emitted again.
type emitter struct {
	batch         bool
	inlineRoot    string
	analysis      *emissionAnalysis
	output        strings.Builder
	partitioned   bool
	cxx23         bool
	headerStructs map[int]bool
	dropHelpers   []dropSiteKey
	dropHelperIDs map[dropSiteKey]int
}

func (e *emitter) layoutKeywords() (assertion, alignment string) {
	if e.cxx23 {
		return "static_assert", "alignof"
	}
	return "_Static_assert", "_Alignof"
}

func (e *emitter) aggregateValueType(cType string) string {
	if e.cxx23 {
		return strings.TrimPrefix(cType, "struct ")
	}
	return "(" + cType + ")"
}

func (e *emitter) writeFunctionPrefix(output *strings.Builder, name string, inline, nonReturning bool) {
	if e.cxx23 && nonReturning {
		output.WriteString("[[noreturn]] ")
	}
	if e.inlineRoot != "" && name == e.inlineRoot {
		output.WriteString("static inline __attribute__((always_inline)) ")
	} else if inline {
		output.WriteString("static inline ")
	} else {
		output.WriteString(e.functionLinkage())
	}
	if !e.cxx23 && nonReturning {
		output.WriteString("_Noreturn ")
	}
}

func (e *emitter) functionLinkage() string {
	if e.partitioned {
		return ""
	}
	return "static "
}

func (e *emitter) contextError() error {
	if e.analysis.ctx == nil {
		return nil
	}
	return e.analysis.ctx.Err()
}
