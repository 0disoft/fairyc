package target

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestBrowserSourceAdmission(t *testing.T) {
	id := Wasm32Emscripten
	spec, ok := Lookup(id)
	if !ok || Validate(spec) != nil || spec.Pointer != (Layout{4, 4}) || spec.FunctionPointer != spec.Pointer || spec.DataModel != "ilp32" || spec.Endianness != "little" {
		t.Fatal(spec)
	}
	for name, size := range map[string]uint32{"usize": 4, "isize": 4, "i64": 8, "u64": 8, "c.long": 4, "c.ulong": 4, "c.size_t": 4, "c.longlong": 8} {
		if !slices.ContainsFunc(slices.Concat(spec.LanguageScalars, spec.CScalars), func(s Scalar) bool { return s.Name == name && s.Layout.SizeBytes == size }) {
			t.Fatal(name)
		}
	}
	if !spec.Evidence.Emittable || spec.Evidence.Conformant || spec.Evidence.Supported || spec.SupportsVolatileScalar("u32") {
		t.Fatal("unexpected emission")
	}
	if got, ok := LookupForCheck(id); !ok || got.ID != id {
		t.Fatal("missing target-width source checks")
	}
	if _, ok := LookupForC(id); ok {
		t.Fatal("C admitted")
	}
	if _, ok := LookupNativeSupport(id); ok {
		t.Fatal("native host admitted")
	}
	if _, ok := LinuxProfile(id); ok {
		t.Fatal("LLVM admitted")
	}
	if slices.ContainsFunc(All(), func(s Spec) bool { return s.ID == id }) {
		t.Fatal("preview published")
	}
	for _, mutate := range []func(*Spec){
		func(s *Spec) { s.FunctionPointer.SizeBytes = 8 },
		func(s *Spec) { s.Pointer.AlignmentBytes = 8 },
		func(s *Spec) { s.LanguageScalars[0].Layout.SizeBytes = 4 },
		func(s *Spec) { s.CScalars[0].Layout.AlignmentBytes = 4 },
		func(s *Spec) { s.Evidence.Emittable = false },
		func(s *Spec) { s.Evidence.Missing[0] = "bogus" },
		func(s *Spec) { s.Stack.CallAlignmentBytes = 8 },
	} {
		changed, _ := Lookup(id)
		mutate(&changed)
		if Validate(changed) == nil {
			t.Fatal("accepted altered browser model")
		}
		if Validate(spec) != nil {
			t.Fatal("shared backing storage")
		}
	}
	data, err := json.Marshal(spec)
	var round Spec
	if err != nil || json.Unmarshal(data, &round) != nil || Validate(round) != nil {
		t.Fatal("invalid round trip")
	}
	for _, native := range AllNativeSupport() {
		n, _ := Lookup(native.ID)
		n.Pointer = spec.Pointer
		if Validate(n) == nil {
			t.Fatal("accepted ILP32 native target", native.ID)
		}
	}
}
func TestOperationAdmissionByHost(t *testing.T) {
	h := Host{OS: "linux", Arch: "amd64"}
	for _, tc := range []struct {
		id                     ID
		check, emit, link, run bool
	}{
		{X8664LinuxGNU, true, true, true, true},
		{X8664WindowsMSVC, true, true, true, false},
		{AArch64LinuxGNU, true, true, true, false},
		{RISCV64LinuxGNU, true, true, false, false},
		{RISCV64NoneELF, true, false, false, false},
		{X8664NoneELF, true, false, false, false},
		{Wasm32Emscripten, true, false, true, false},
		{"wasm32-wasi", false, false, false, false},
	} {
		a := Operations(tc.id, h)
		if a.Check != tc.check || a.EmitC != tc.emit || a.LinkLibrary != tc.link || a.HostRun != tc.run {
			t.Fatal(tc.id, a)
		}
	}
}
