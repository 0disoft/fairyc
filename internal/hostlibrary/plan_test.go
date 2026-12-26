package hostlibrary

import (
	"reflect"
	"slices"
	"testing"
)

func TestHostPlanOrderAndProfiles(t *testing.T) {
	p := Project{profile: "brownie-abi5", sources: []string{"z.c", "a.c"}, headers: []string{"fc5.h"},
		imports: []string{"input"}, symbols: []string{"answer"},
		files: map[string][]byte{manifest: []byte("{}"), "a.c": nil, "fc5.h": nil, "z.c": nil, "engine.c": nil}}
	release, files := p.buildPlanFor(linuxTarget, true)
	dev, _ := p.buildPlanFor(linuxTarget, false)
	if _, ok := p.files["exports.map"]; ok || string(files["exports.map"]) != "BROWNIE_5 { global: answer; local: *; };\n" {
		t.Fatal("version script or project mutation")
	}
	for i, name := range []string{"a.c", "engine.c", manifest, "fc5.h", "z.c", "exports.map"} {
		f := release.Inputs[i]
		if f.Name != name || f.SHA256 != digest(files[name]) {
			t.Fatal(f)
		}
	}
	for i, name := range []string{"engine.c", "z.c", "a.c"} {
		u := release.Units[i]
		if u.Source != name || !slices.Contains(u.Preprocess, name) || !slices.Contains(u.Compile, "-O2") ||
			!slices.Contains(dev.Units[i].Compile, "-O0") {
			t.Fatal(u)
		}
	}
	want := []string{"-shared", "-pthread", "-Wl,--gc-sections,-z,defs,--version-script=exports.map",
		"-Wl,-soname,libbrownie.so.5", "-Wl,--require-defined=input", "-Wl,--require-defined=answer",
		"unit0.o", "unit1.o", "unit2.o", "-o", "library.so"}
	if !slices.Equal(release.Link, want) {
		t.Fatal(release.Link)
	}
	again, _ := p.buildPlanFor(linuxTarget, true)
	if !reflect.DeepEqual(again, release) {
		t.Fatal("unstable plan")
	}
}
