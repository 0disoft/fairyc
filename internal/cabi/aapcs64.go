package cabi

import (
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/layout"
)

var aapcs64IntegerRegisters = []Register{"x0", "x1", "x2", "x3", "x4", "x5", "x6", "x7"}

func aapcs64FixedInteger(value layout.Type) bool {
	if value.Kind != layout.KindLanguageScalar {
		return false
	}
	switch value.Name {
	case "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64":
		return true
	default:
		return false
	}
}

func (e *Engine) classifyAAPCS64(value layout.Type) (Classification, error) {
	computed, err := e.layout.Of(value)
	if err != nil {
		return Classification{}, Error{Code: ErrorLayoutRejected, Detail: err.Error()}
	}
	if value.Kind == layout.KindStruct {
		for _, field := range value.Fields {
			if !aapcs64FixedInteger(field.Type) {
				return Classification{}, Error{Code: ErrorInvalidType, Detail: "ARM64 C ABI records require flat fixed-width integer fields"}
			}
		}
		if computed.SizeBytes > 16 {
			return Classification{}, Error{Code: ErrorInvalidType, Detail: "ARM64 C ABI records are limited to 16 bytes"}
		}
	} else if !aapcs64FixedInteger(value) {
		return Classification{}, Error{Code: ErrorInvalidType, Detail: "ARM64 C ABI requires fixed-width integers or small flat records"}
	}
	classes := make([]Class, (computed.SizeBytes+eightbyteSize-1)/eightbyteSize)
	for i := range classes {
		classes[i] = ClassInteger
	}
	return Classification{SizeBytes: computed.SizeBytes, AlignmentBytes: computed.AlignmentBytes, Classes: classes}, nil
}

func (e *Engine) planAAPCS64(signature Signature) (Plan, error) {
	plan := Plan{
		Return:    ReturnLocation{Kind: LocationVoid, Registers: []Register{}, Classification: Classification{Classes: []Class{}}},
		Arguments: make([]ArgumentLocation, 0, len(signature.Parameters)),
	}
	if signature.Result != nil {
		classification, err := e.classifyAAPCS64(*signature.Result)
		if err != nil {
			return Plan{}, fmt.Errorf("classify return: %w", err)
		}
		plan.Return = ReturnLocation{Kind: LocationRegisters, Classification: classification, Registers: slices.Clone(aapcs64IntegerRegisters[:len(classification.Classes)])}
	}
	next := 0
	for i, parameter := range signature.Parameters {
		classification, err := e.classifyAAPCS64(parameter)
		if err != nil {
			return Plan{}, fmt.Errorf("classify parameter %d: %w", i, err)
		}
		argument := ArgumentLocation{Index: i, Kind: LocationStack, Classification: classification, Registers: []Register{}}
		end := next + len(classification.Classes)
		if end <= len(aapcs64IntegerRegisters) {
			argument.Kind = LocationRegisters
			argument.Registers = slices.Clone(aapcs64IntegerRegisters[next:end])
		}
		// An argument that does not fit exhausts the remaining general registers.
		next = min(end, len(aapcs64IntegerRegisters))
		plan.Arguments = append(plan.Arguments, argument)
	}
	return plan, nil
}
