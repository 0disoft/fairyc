package packagecache

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/genericplan"
	"github.com/0disoft/fairyc/internal/moduleinterface"
)

func genericInputs(t *testing.T) GenericInputs {
	base := testInputs(t)
	return GenericInputs{Base: base, CurrentInterface: moduleinterface.GenericHash{1}, Dependencies: []GenericDependency{{Coordinate: base.Dependencies[0].Coordinate, Interface: moduleinterface.GenericHash{2}}}, Specializations: []genericplan.SpecializationID{genericplan.SpecializationID("g0_" + strings.Repeat("1", 64))}}
}

func TestGenericKeyCoversEnvironmentInterfacesAndSpecializations(t *testing.T) {
	baseline := genericInputs(t)
	first, err := ComputeGeneric(baseline)
	if err != nil {
		t.Fatal(err)
	}
	const original = "fycacheg0-sha256-144ef77fd8f42b95c55157a3326aa91b4c3c1a843cdcce69ddda8818e39e0299"
	if first.String() != original {
		t.Fatalf("generic key = %s, want %s", first, original)
	}
	if _, err := ParseKey(first.String()); err == nil {
		t.Fatal("generic key accepted by stable v4 parser")
	}
	for _, name := range []string{"compiler", "source", "interface", "dependency", "specialization", "empty"} {
		t.Run(name, func(t *testing.T) {
			changed := genericInputs(t)
			switch name {
			case "compiler":
				changed.Base.CompilerBuild = "compiler:b"
			case "source":
				changed.Base.Source[0] ^= 1
			case "interface":
				changed.CurrentInterface[0] ^= 2
			case "dependency":
				changed.Dependencies[0].Interface[0] ^= 1
			case "specialization":
				changed.Specializations = append(changed.Specializations, genericplan.SpecializationID("g0_"+strings.Repeat("2", 64)))
			case "empty":
				changed.Specializations = nil
			}
			key, err := ComputeGeneric(changed)
			if err != nil || key == first {
				t.Fatalf("invalidation absent: %v", err)
			}
		})
	}
	if repeated, err := ComputeGeneric(baseline); err != nil || first != repeated {
		t.Fatal("nondeterministic key")
	}
}

func TestKeyEncodingPreservesLargeTuple(t *testing.T) {
	input := genericInputs(t)
	input.Base.CompilerBuild = strings.Repeat("c", 1800)
	ordinary, err := Compute(input.Base)
	const original = "fycache5-sha256-5720e2aa81a3edd66448d248bb4cef5504e2b0d51972d86994ba11e5b8486498"
	if err != nil || ordinary.String() != original {
		t.Fatalf("ordinary key = %s, %v; want %s", ordinary, err, original)
	}
	generic, err := ComputeGeneric(input)
	const originalGeneric = "fycacheg0-sha256-79ade1771e7fd8914e497cb02d2007c6bb824ada0e5c8039366563e6c1406260"
	if err != nil || generic.String() != originalGeneric {
		t.Fatalf("generic key = %s, %v; want %s", generic, err, originalGeneric)
	}
}

func TestGenericKeyRejectsIncompleteOrNoncanonicalInputs(t *testing.T) {
	for _, name := range []string{"environment", "interface", "missing-dependency", "wrong-coordinate", "dependency-interface", "id", "hex", "duplicate", "order"} {
		t.Run(name, func(t *testing.T) {
			input := genericInputs(t)
			switch name {
			case "environment":
				input.Base.CompilerBuild = ""
			case "interface":
				input.CurrentInterface = moduleinterface.GenericHash{}
			case "missing-dependency":
				input.Dependencies = nil
			case "wrong-coordinate":
				input.Dependencies[0].Coordinate[0] ^= 1
			case "dependency-interface":
				input.Dependencies[0].Interface = moduleinterface.GenericHash{}
			case "id":
				input.Specializations[0] = "g0_short"
			case "hex":
				input.Specializations[0] = genericplan.SpecializationID("g0_" + strings.Repeat("z", 64))
			case "duplicate":
				input.Specializations = append(input.Specializations, input.Specializations[0])
			case "order":
				input.Specializations = append(input.Specializations, genericplan.SpecializationID("g0_"+strings.Repeat("0", 64)))
			}
			if _, err := ComputeGeneric(input); err == nil {
				t.Fatal("invalid generic key accepted")
			}
		})
	}
}
