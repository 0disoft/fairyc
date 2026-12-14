package hardware

import "testing"

func TestFeatureDependencies(t *testing.T) {
	seen := map[string]string{}
	for _, f := range Features() {
		if seen[f.Name] != "" || (f.Requires != "" && seen[f.Requires] != f.Arch) {
			t.Fatalf("unordered or invalid dependency: %+v", f)
		}
		if got, ok := Query("cpu::has." + f.Name); !ok || got != f {
			t.Fatal(f)
		}
		seen[f.Name] = f.Arch
	}
	for _, name := range []string{"avx512bw", "avx512dq", "avx512vl", "avx512vnni"} {
		f, ok := Lookup(name)
		if !ok || f.Requires != "avx512f" || !Specializable(name) {
			t.Fatal(f)
		}
	}
	if _, ok := Query("cpu::has.avx512"); ok {
		t.Fatal("ambiguous feature accepted")
	}
}
