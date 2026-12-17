package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestSuites(t *testing.T) {
	entries, e := files.ReadDir("cases")
	check(e)
	var hirCases, nativeCases int
	for _, file := range entries {
		b, e := files.ReadFile("cases/" + file.Name())
		check(e)
		if b[0] == '[' {
			var cases []lifetimeCase
			check(json.Unmarshal(b, &cases))
			for _, tc := range cases {
				if tc.Source == "" || tc.Name == "" {
					t.Fatal(file.Name())
				}
			}
			nativeCases += len(cases)
		} else {
			var s suite
			check(json.Unmarshal(b, &s))
			hirCases += len(s.Tests)
			for _, tc := range s.Tests {
				if tc.Name == "" || tc.Source == "" || len(tc.Expected) == 0 {
					t.Fatal(file.Name())
				}
			}
		}
	}
	if hirCases != 160 || nativeCases != 352 || len(entries) != 36 {
		t.Fatal(hirCases, nativeCases)
	}
	t.Logf("HIR %d native %d", hirCases, nativeCases)
}
func TestObservation(t *testing.T) {
	hir("fairyc.resource-hir/v1\nO\t98304\t0\t1\nD\tx\tx\tx\t0\t3\t1\t0", []byte("abc"), json.RawMessage(`{"abc":[1,0]}`))
	src := "void fy_fn_1(int32_t fy_l_1){\nreturn;\n}\n"
	if !strings.Contains(observed(src), "fflush(stdout);\nreturn;") {
		t.Fatal("lost function body")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("wrong ownership accepted")
		}
	}()
	hir(fmt.Sprintf("fairyc.resource-hir/v1\nO\t%d\t1\t0", 98304), nil, json.RawMessage("{}"))
}
