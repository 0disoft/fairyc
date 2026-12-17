package main

import (
	"strings"
	"testing"
)

func TestFixtureMatrices(t *testing.T) {
	for kind, n := range map[string]int{"test-list": 89, "native-tests": 30, "semantic-tests": 104} {
		d := decode(resource(kind + ".json"))
		cases := rows(d["cases"])
		if len(cases) != n {
			t.Fatal(kind, len(cases))
		}
		for _, c := range cases {
			if d["homes"].(M)[str(c, "home")] == nil {
				t.Fatal(c)
			}
			binaryData(str(c, "stdin"))
		}
	}
}
func TestManifestRequest(t *testing.T) {
	t.Chdir("../..")
	for _, kind := range []string{"values", "strings"} {
		cases, _, _, _, inputs := manifestRequest(options{kind: kind})
		if len(cases) < 256 || !strings.HasSuffix(str(cases[len(cases)-1], "name"), "-255") {
			t.Fatal(kind)
		}
		t.Log(kind, len(cases))
		for _, m := range inputs {
			verify(m)
		}
	}
}
