package target

import "testing"

func TestRV64CrossEmissionOnly(t *testing.T) {
	s, ok := Lookup(RISCV64LinuxGNU)
	if !ok || Validate(s) != nil || s.CallingConvention != "lp64d" || s.Pointer.SizeBytes != 8 || s.Stack.CallAlignmentBytes != 16 || s.Stack.RedZoneBytes != 0 || !s.Evidence.Emittable || s.Evidence.Supported {
		t.Fatalf("unexpected RV64 profile %+v", s)
	}
	if _, ok := LookupNativeSupport(s.ID); ok {
		t.Fatal("premature native admission")
	}
	s.Evidence.Emittable = false
	if Validate(s) == nil {
		t.Fatal("accepted false emission evidence")
	}
}
