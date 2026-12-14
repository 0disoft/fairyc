package cabi

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/mir"
)

// RecordType preserves source field order. Each consumer supplies its resolver
// for nested nominal types and its own admission policy.
func RecordType(s mir.StructType, resolve func(hir.Type) (layout.Type, error)) (layout.Type, error) {
	if !s.ReprC || s.Packed || s.Alignment != 0 || len(s.Fields) == 0 {
		return layout.Type{}, fmt.Errorf("%s requires a nonempty natural C layout", s.Name)
	}
	t := layout.Type{Kind: layout.KindStruct}
	for _, field := range s.Fields {
		v, err := resolve(field.Type)
		if err != nil {
			return layout.Type{}, fmt.Errorf("struct type %q field %q of type %q: %w", s.Type.String(), field.Name, field.Type.String(), err)
		}
		t.Fields = append(t.Fields, layout.Field{Name: field.Name, Type: v})
	}
	return t, nil
}
