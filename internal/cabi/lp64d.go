package cabi

import (
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/layout"
)

// The LP64D rules below apply to fixed, non-variadic signatures. A split
// argument's remaining high eightbyte is at the next stack location.
const (
	ClassFloat    Class        = "float"
	LocationSplit LocationKind = "register-stack"
)

func rvIntegerClasses(size uint64) []Class {
	if size > 16 {
		return []Class{ClassMemory}
	}
	if size > 8 {
		return []Class{ClassInteger, ClassInteger}
	}
	return []Class{ClassInteger}
}

// Flatten at most two fields for the hard-float exception. Larger trees
// are integer aggregates, regardless of the individual field types.
func rvFields(t layout.Type, fields *[]Class) bool {
	if len(*fields) >= 2 {
		return false
	}
	switch t.Kind {
	case layout.KindStruct:
		for _, f := range t.Fields {
			if !rvFields(f.Type, fields) {
				return false
			}
		}
	case layout.KindArray:
		if t.Length > 2 {
			return false
		}
		for i := uint64(0); i < t.Length; i++ {
			if !rvFields(*t.Element, fields) {
				return false
			}
		}
	case layout.KindUnion:
		return false
	default:
		c := ClassInteger
		if t.Kind == layout.KindLanguageScalar && (t.Name == "f32" || t.Name == "f64") || t.Kind == layout.KindCScalar && (t.Name == "c.float" || t.Name == "c.double") {
			c = ClassFloat
		}
		*fields = append(*fields, c)
	}
	return true
}
func (e *Engine) classifyRV(value layout.Type) (Classification, error) {
	l, err := e.layout.Of(value)
	if err != nil {
		return Classification{}, Error{Code: ErrorLayoutRejected, Detail: err.Error()}
	}
	if l.SizeBytes == 0 {
		return Classification{}, Error{Code: ErrorInvalidType, Detail: "empty LP64D value"}
	}
	if value.Kind == layout.KindCEnum && (value.Name == "c.float" || value.Name == "c.double") {
		return Classification{}, Error{Code: ErrorInvalidCEnumBase, Detail: "non-integer enum"}
	}
	c := Classification{SizeBytes: l.SizeBytes, AlignmentBytes: l.AlignmentBytes, Classes: rvIntegerClasses(l.SizeBytes)}
	var fields []Class
	if rvFields(value, &fields) && slices.Contains(fields, ClassFloat) {
		c.Classes = fields
	}
	return c, nil
}
func (e *Engine) planRV(sig Signature) (Plan, error) {
	p := Plan{Return: ReturnLocation{Kind: LocationVoid, Registers: []Register{}, Classification: Classification{Classes: []Class{}}}, Arguments: []ArgumentLocation{}}
	gp, fp := 0, 0
	take := func(c Class) Register {
		if c == ClassFloat {
			fp++
			return Register(fmt.Sprintf("fa%d", fp-1))
		}
		gp++
		return Register(fmt.Sprintf("a%d", gp-1))
	}
	classify := func(t layout.Type) (Classification, error) {
		if err := validateSignatureType(t); err != nil {
			return Classification{}, err
		}
		return e.Classify(t)
	}
	if sig.Result != nil {
		c, err := classify(*sig.Result)
		if err != nil {
			return Plan{}, err
		}
		p.Return.Classification = c
		if isMemory(c) {
			p.Return.Kind = LocationIndirect
			p.Return.HiddenPointerRegister = take(ClassInteger)
		} else {
			p.Return.Kind = LocationRegisters
			for _, cl := range c.Classes {
				p.Return.Registers = append(p.Return.Registers, take(cl))
			}
			gp, fp = 0, 0
		}
	}
	for i, t := range sig.Parameters {
		c, err := classify(t)
		if err != nil {
			return Plan{}, fmt.Errorf("argument %d: %w", i, err)
		}
		floats := 0
		for _, cl := range c.Classes {
			if cl == ClassFloat {
				floats++
			}
		}
		if floats > 0 && (fp+floats > 8 || gp+len(c.Classes)-floats > 8) {
			c.Classes = rvIntegerClasses(c.SizeBytes)
		}
		a := ArgumentLocation{Index: i, Classification: c, Kind: LocationRegisters, Registers: []Register{}}
		if isMemory(c) {
			a.Kind = LocationIndirect
			if gp < 8 {
				a.Registers = append(a.Registers, take(ClassInteger))
			}
		} else {
			for _, cl := range c.Classes {
				if cl != ClassFloat && gp >= 8 {
					if len(a.Registers) == 0 {
						a.Kind = LocationStack
					} else {
						a.Kind = LocationSplit
					}
					break
				}
				a.Registers = append(a.Registers, take(cl))
			}
		}
		p.Arguments = append(p.Arguments, a)
	}
	return p, nil
}
