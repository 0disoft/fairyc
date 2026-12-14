package cdriver

import (
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestMachineBoundaries(t *testing.T) {
	const asm = `
first: # @first
    .cfi_startproc
    vmovups %ymm1, 16(%rsp) # 32-byte Spill
.LBB0_1:
    vaddps 16(%rsp), %ymm0, %ymm1 # 32-byte Folded Reload
    retq # %zmm8
    .size first, .-first
    mov %rbx, %rax
second:
    retq
    .size second, .-second
third:
    retq
`
	rows := machineListings(asm, map[string]uint64{"first": 16, "second": 2, "third": 1}, target.X8664LinuxGNU)
	a, b := rows["first"], rows["second"]
	if len(rows) != 2 || a == nil || b == nil || a.Instructions != 3 || *a.SpillLoads != 1 || *a.SpillStores != 1 || *a.MaxVectorRegisterBits != 256 || !slices.Equal(a.Registers, []string{"rsp", "ymm0", "ymm1"}) || strings.Contains(a.Assembly, "rbx") {
		t.Fatalf("%+v", a)
	}
	if b.Instructions != 1 || len(b.Registers) != 0 || b.SpillLoads != nil || b.MaxVectorRegisterBits != nil {
		t.Fatal(b)
	}
	rv := machineListings("main:\n  vadd.vv v1, v2, v3, v0.t\n  sd ra, 8(sp)\n  .size main, .-main\n", map[string]uint64{"main": 8}, target.RISCV64LinuxGNU)["main"]
	if !slices.Equal(rv.Registers, []string{"ra", "sp", "v0", "v1", "v2", "v3"}) || rv.MaxVectorRegisterBits != nil || !slices.Equal(rv.vectors, []string{"vadd.vv"}) {
		t.Fatal(rv)
	}
}

func TestOptimizationEvidence(t *testing.T) {
	const data = `--- !Analysis
Pass: loop-vectorize
Name: UnsafeDep
Function: main
Args:
  - String: 'loop not vectorized: '
  - String: 'can''t prove independence'
...
--- !Missed
Pass: slp-vectorizer
Name: NotBeneficial
Function: main
...
--- !Passed
Pass: loop-vectorize
Name: Vectorized
Function: main
Args:
  - String: 'width '
  - VectorizationFactor: '4'
...
--- !Missed
Pass: inline
Name: Inlined
Function: main
Args:
  - Callee: foo
...
`
	inline, passed, details := optimizationRecords(data, map[string]string{"main": "main", "foo": "foo"})
	d := details["main"]
	if len(inline) != 0 || !slices.Equal(passed["main"], []string{"loop-vectorize:Vectorized"}) || len(d) != 3 || d[0].Message != "loop not vectorized: can't prove independence" || d[1].Kind != "Missed" || d[2].Message != "width 4" {
		t.Fatal(inline, passed, d)
	}
}
