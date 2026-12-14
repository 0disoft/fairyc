package hir

import (
	"github.com/0disoft/fairyc/internal/hardware"
	"testing"
)

func TestSIMDShapeContract(t *testing.T) {
	count, legacy := 0, 0
	hardware.EachFixed(func(s hardware.Shape) {
		count++
		name := s.Name()
		v, ok := SIMDType(name, true)
		lane, n := SIMDShape(v)
		if !ok || ParseType(name) != v || n != s.Lanes || lane.String() != s.Element || SIMDBytes(v)*8 != s.Bits() || SIMDAlignment(v) != SIMDBytes(v) || SIMDMaskBits(v)*n != s.Bits() {
			t.Fatalf("invalid vector %s: %v %v", name, lane, n)
		}
		if _, ok := SIMDType(name, false); ok {
			legacy++
			if name != "i32x4" && name != "u32x4" && name != "u8x16" {
				t.Fatal(name)
			}
		}
	})
	if count != 15 || legacy != 3 {
		t.Fatalf("shapes %d, legacy %d", count, legacy)
	}
	for _, name := range []string{"f32x016", "i32x3", "u8x128", "u8x0", "f64xauto", "u16x32"} {
		if _, ok := SIMDType(name, true); ok {
			t.Fatal(name)
		}
	}
}
