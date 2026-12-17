package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestSDKRuntimeInputs(t *testing.T) {
	t.Chdir("../..")
	cases := decode(resource("sdk.json"))["cases"].(M)
	if len(cases) != 41 {
		t.Fatal(len(cases))
	}
	for n, val := range cases {
		spec := val.(M)
		b, inputs := sdkRuntime(spec)
		if bytes.Contains(b, []byte("@@COMPONENTS@@")) || len(rows(spec["stats"])) == 0 {
			t.Fatal(n)
		}
		for _, m := range inputs {
			if !bytes.Contains(b, read(verify(m))) {
				t.Fatal(n)
			}
		}
	}
}
func TestModuleSuites(t *testing.T) {
	suites := decode(resource("modules.json"))["suites"].(M)
	if len(suites) != 16 {
		t.Fatal(suites)
	}
	for _, s := range suites {
		for n, v := range s.([]any)[0].(M) {
			pair := v.([]any)
			if _, ok := pair[0].(float64); !ok {
				t.Fatal(n)
			}
			if _, ok := pair[1].(string); !ok {
				t.Fatal(n)
			}
		}
	}
	if len(literals([][][]byte{{nil, []byte(sum([]byte{65})), []byte("65")}})) != 1 {
		t.Fatal("literal")
	}
	rejects(t, func() { literals([][][]byte{{nil, []byte(strings.Repeat("0", 64)), []byte("65")}}) })
}
