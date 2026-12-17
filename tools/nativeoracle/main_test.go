package main

import (
	"strings"
	"testing"
)

func TestInputs(t *testing.T) {
	t.Chdir("../..")
	for k, s := range cases {
		for _, p := range inputs[k] {
			read(p)
		}
		b := string(read("examples/lexer_candidate/tests/" + s.module + ".fy"))
		for _, test := range strings.Fields(s.tests) {
			if !strings.Contains(b, "fn void "+test+"(") {
				t.Error(k, test)
			}
		}
	}
}
func TestCounts(t *testing.T) {
	if count([]byte("FYCRUNTIME1\n\x01\x04\x00\x00"), "FYCRUNTIME1\n") != 1025 {
		t.Fatal("bad count")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("accepted short header")
		}
	}()
	count([]byte("FYCRUNTIME1\n"), "FYCRUNTIME1\n")
}
