package llvmbackend

import (
	"fmt"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

// Keep the static-library ABI v1 classifier closed. LLVM handles register
// assignment for the normalized AAPCS64 argument and return transports.
func (g *generator) armRecordPlan(f *mir.Function, s signature) (signature, error) {
	spec, _ := target.Lookup(g.Target)
	engine, err := layout.New(spec)
	if err != nil {
		return s, err
	}
	convert := func(t hir.Type, ret bool) (transport, error) {
		r := g.records[t]
		if r == nil {
			return transport{}, nil
		}
		info, err := engine.Of(r.layout)
		if err != nil {
			return transport{}, err
		}
		// Homogeneous float aggregates use FP registers even above 16 bytes.
		if scalar, n := hfa(r.layout); n > 0 {
			ty := fmt.Sprintf("[%d x %s]", n, scalar)
			return transport{typ: ty, parts: []string{ty}}, nil
		}
		if info.SizeBytes > 16 {
			ptr := "ptr"
			if ret {
				ptr = fmt.Sprintf("ptr sret(%s) align %d", r.ir, info.AlignmentBytes)
			}
			return transport{typ: "void", parts: []string{ptr}, indirect: true}, nil
		}
		ty := "i64"
		if info.SizeBytes > 8 {
			ty = "[2 x i64]"
		} else if ret {
			ty = fmt.Sprintf("i%d", 8*info.SizeBytes)
		}
		return transport{typ: ty, parts: []string{ty}}, nil
	}
	s.result, err = convert(f.ResultType, true)
	if err != nil {
		return s, err
	}
	for i, t := range f.ParameterTypes {
		s.args[i], err = convert(t, false)
		if err != nil {
			return s, err
		}
	}
	return s, nil
}

func hfa(t layout.Type) (string, int) {
	switch t.Kind {
	case layout.KindLanguageScalar:
		if t.Name == "f32" {
			return "float", 1
		}
		if t.Name == "f64" {
			return "double", 1
		}
	case layout.KindArray:
		if t.Length > 0 && t.Length <= 4 && t.Element != nil {
			kind, n := hfa(*t.Element)
			if count := n * int(t.Length); count <= 4 {
				return kind, count
			}
		}
	case layout.KindStruct:
		var base string
		count := 0
		for _, f := range t.Fields {
			kind, n := hfa(f.Type)
			if n == 0 || base != "" && base != kind || count+n > 4 {
				return "", 0
			}
			base = kind
			count += n
		}
		return base, count
	}
	return "", 0
}
