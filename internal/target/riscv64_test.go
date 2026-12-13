package target

import "testing"

func TestRV64DescriptionOnly(t *testing.T) {
	s, ok := Lookup(RISCV64LinuxGNU)
	if !ok || Validate(s) != nil || s.CallingConvention != "lp64d" || s.Pointer.SizeBytes != 8 || s.Stack.CallAlignmentBytes != 16 || s.Stack.RedZoneBytes != 0 || s.Evidence.Emittable {
		t.Fatalf("unexpected RV64 profile %+v", s)
	}
	if _, ok := LookupNativeSupport(s.ID); ok {
		t.Fatal("premature native admission")
	}
	s.Evidence.Emittable = true
	if Validate(s) == nil {
		t.Fatal("accepted false emission evidence")
	}
}
