package main

import (
	"strings"
	"testing"
)

func TestTraceHook(t *testing.T) {
	f := decode([]byte("{\"program\":{\"Functions\":[{\"Name\":\"main::defer_trace\",\"Span\":{\"StartByte\":40,\"EndByte\":58}},{\"Name\":\"main::main\",\"Span\":{\"StartByte\":1,\"EndByte\":20}}]}}"))
	unit := "int32_t fy_fn_2(int32_t fy_l_99){\nreturn fy_l_99;}\n"
	code := observeC(unit, true, f)
	if !strings.Contains(code, "fputc((unsigned char)fy_l_99,stdout);(void)fflush(stdout);\nreturn fy_l_99;") {
		t.Fatal(code)
	}
	rejects(t, func() { observeC(unit+unit, true, f) })
	rejects(t, func() { observeC("", true, f) })
}
func TestForeignCases(t *testing.T) {
	data := decode(resource("foreign_calls.json"))
	for _, lane := range []string{"", "ABI_", "RAW_", "SLOT_", "CSTR_", "POINTER_", "REPR_", "CAST_"} {
		for _, k := range []string{"CASES", "REJECTIONS"} {
			cases := tuples(data[lane+k])
			if len(cases) == 0 {
				t.Fatal(lane, k)
			}
			for _, x := range cases {
				if k == "CASES" && len(x) != 4 || k == "REJECTIONS" && len(x) != 3 {
					t.Fatal(x)
				}
			}
		}
	}
	payload := decode(resource("enum_payloads.json"))
	for _, x := range tuples(payload["POSITIVES"]) {
		if payload["EXPECTED"].(M)[x[0].(string)] == nil {
			t.Fatal(x)
		}
	}
}
