package layout

import (
	"math"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestWasmAddressLimitAndView(t *testing.T) {
	spec, _ := target.Lookup(target.Wasm32Emscripten)
	e, err := New(spec)
	if err != nil {
		t.Fatal(err)
	}
	view, err := e.BufferView()
	if err != nil || view.SizeBytes != 8 || view.AlignmentBytes != 4 || len(view.Fields) != 2 || view.Fields[0].OffsetBytes != 0 || view.Fields[1].OffsetBytes != 4 || view.Fields[1].SizeBytes != 4 {
		t.Fatal(view, err)
	}
	a := Type{Kind: KindArray, Length: math.MaxUint32, Element: &Type{Kind: KindLanguageScalar, Name: "u8"}}
	if r, err := e.Of(a); err != nil || r.SizeBytes != math.MaxUint32 {
		t.Fatal(r, err)
	}
	a.Length++
	_, err = e.Of(a)
	if code, ok := Code(err); !ok || code != ErrorOverflow {
		t.Fatal(err)
	}
}
