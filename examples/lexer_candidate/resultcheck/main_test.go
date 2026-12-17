package main

import (
	"strings"
	"testing"
)

func TestFixtures(t *testing.T) {
	files, e := suites.ReadDir("cases")
	check(e)
	count := 0
	for _, f := range files {
		c := load(strings.TrimSuffix(f.Name(), ".json"))
		count += len(c.Cases)
		for _, tc := range c.Cases {
			if tc.Name == "" || tc.Source == "" {
				t.Fatal(f.Name(), tc.Name)
			}
			if tc.Kind == "reject" {
				if tc.Expected != nil {
					if _, ok := tc.Expected.(string); !ok {
						t.Fatal(tc.Name)
					}
				}
			} else if c.Unit != 0 || f.Name() == "options.json" {
				if _, ok := tc.Expected.(float64); !ok {
					t.Fatal(tc.Name, tc.Expected)
				}
			}
		}
	}
	if count != 861 {
		t.Fatal(count)
	}
}
func TestTraceAndInactiveTags(t *testing.T) {
	out := wrap("void fy_fn_1(int32_t fy_l_1){\n}\n", []int{2, 1})
	if !strings.Contains(out, "if(fy_trace[1]!=1) return 91;fprintf") || !strings.Contains(out, "fy_trace[fy_trace_count++]=fy_l_1;") {
		t.Fatal(out)
	}
	s := ".fy_tag=UINT32_C(0); if(x.fy_tag == UINT32_C(0))"
	for _, name := range []string{"some", "ok"} {
		if got := inactive(s, name); got != strings.ReplaceAll(s, "(0)", "(1)") || inactive(got, "err") != s {
			t.Fatal(got)
		}
	}
}
