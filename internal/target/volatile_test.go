package target

import "testing"

func TestVolatileScalarLayouts(t *testing.T) {
	for _, spec := range All() {
		for _, name := range []string{"u8", "i32", "u32", "i64", "usize"} {
			if !spec.SupportsVolatileScalar(name) {
				t.Fatalf("%s: missing %s", spec.ID, name)
			}
		}
		if spec.SupportsVolatileScalar("bool") || spec.SupportsVolatileScalar("f32") {
			t.Fatalf("%s: invalid register type", spec.ID)
		}
		spec.Pointer.SizeBytes = 4
		if spec.SupportsVolatileScalar("i64") {
			t.Fatal("accepted oversized access")
		}
	}
	spec := Spec{Pointer: Layout{SizeBytes: 8}, LanguageScalars: []Scalar{{Name: "u32", Layout: Layout{SizeBytes: 4, AlignmentBytes: 1}}}}
	if spec.SupportsVolatileScalar("u32") {
		t.Fatal("accepted insufficient alignment")
	}
}
