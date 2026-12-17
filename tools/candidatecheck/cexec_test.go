package main

import (
	"bytes"
	"fmt"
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
func TestScannerRecords(t *testing.T) {
	m := scannerObservation("2 0 0 1 1 255 1 0 1 1 0 0", 1)
	if m["tokens"].([]M)[0]["cooked"] != "ff" {
		t.Fatal(m)
	}
	for _, s := range []string{"1 0 1 1 0 0", "1 0 0 0 0 0 0", "2 0 0 1 2 255", "1 0 0 0 0 1 0 0 0 0 1"} {
		rejects(t, func() { scannerObservation(s, 0) })
	}
}
func TestBundle(t *testing.T) {
	h := "#ifndef FY_CANDIDATE_PROJECT_HEADER_V1\n#endif\n"
	p := "/* fairyc.candidate-project-literals-c/v1 */\n#include \"fy_project.h\"\n"
	u := "/* fairyc.candidate-project-unit-c/v1 */\n#include \"fy_project.h\"\nextern int fy_fn_1(void){return 0;}\nint32_t fy_candidate_entry(void){return 0;}\n"
	s := fmt.Sprintf("FYCPARTS1\n%d\n%s%d\n%s1\n%d\n%s", len(h), h, len(p), p, len(u), u)
	if parseParts([]byte(s), true).frames != 1 {
		t.Fatal("frame")
	}
	for _, bad := range []string{s + "x", s[:len(s)-1], strings.ReplaceAll(s, "fn_1", "fn_2"), strings.ReplaceAll(s, "entry", "extra")} {
		rejects(t, func() { parseParts([]byte(bad), true) })
	}
}
