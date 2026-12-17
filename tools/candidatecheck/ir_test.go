package main

import (
	"math/big"
	"strings"
	"testing"
)

// Scalar observations from candidate-cli-shared-usage-20261009.
func TestIRReplay(t *testing.T) {
	src := "module main;fn i32 main(){return 7;}"
	hir := "fairyc.scalar-hir/v1\nP\t0\nF\t1\t1\t12\t36\t1\t1\t0\t0\t0\nB\t1\tfunction\ti32\t19\t23\t0\t0\t0\t2\t0\t0\nE\t1\tinteger\ti32\t-\t33\t34\t0\t0\t0\t0\t0\t0\t0\t0\t7\nS\t1\treturn\t26\t35\t2\t1\t0\t0\t-\t0\t0\t0\t0\nK\t1\t25\t36\t1\t2\t1\t0\t1\t0\nA\t0\t1\n"
	mir := "fairyc.scalar-mir/v1\nP\t0\nT\t1\t1\t0\t2\t1\t0\t0\t19\t23\t0\nF\t1\t1\t1\t0\t1\t0\t1\t0\t0\t12\t36\t0\nL\t1\t1\t0\t1\t0\t0\t33\t34\nB\t1\t1\t1\t1\t1\t1\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t26\t35\nO\t1\t1\t1\t1\t1\t1\t1\t0\t0\t0\t0\t0\t1\t0\t33\t34\t7\n"
	h := readIR("hir", hir, src).candidateTree()
	if len(h) != 1 || h[0]["name"] != "main" || h[0]["result"] != "i32" {
		t.Fatal(h)
	}
	m := readIR("mir", mir, src)
	got := m.interpret(m.validate(), false)
	if got["Kind"] != "return" || !same(got["Value"], 7) {
		t.Fatal(got)
	}
	rejects(t, func() { readIR("hir", hir+"A\t0\t1\n", src) })
	rejects(t, func() { readIR("mir", strings.Replace(mir, "33\t34", "33\t37", 1), src) })
	rejects(t, func() { readIR("hir", strings.Replace(hir, "A\t0\t1", "A\t0\t2", 1), src).candidateTree() })
}
func TestMIRBoundaries(t *testing.T) {
	for _, c := range []struct {
		op, typ int
		a, b    int64
		want    int
	}{{1, 3, 254, 1, 0}, {1, 3, 255, 1, 1}, {6, 1, 1, 0, 2}, {6, 2, -1 << 63, -1, 4}, {11, 4, 1, 32, 8}} {
		if got := checkOp(c.op, c.typ, big.NewInt(c.a), big.NewInt(c.b)); got != c.want {
			t.Fatal(c, got)
		}
	}
}
