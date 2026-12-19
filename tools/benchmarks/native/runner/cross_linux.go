package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The reference and generated program independently check their result in
// end_search. Guest clock samples must never enter hardware comparisons.
func crossSearch(n int) object {
	require(n >= 16 && n <= 1048576 && n%4 == 0, "invalid size")
	clock := filepath.Join(root, "measure.c")
	write(clock, strings.Replace(read(clock), "N = 262144", fmt.Sprintf("N = %d", n), 1))
	results := object{}
	positions := []string{"first", "middle", "last", "absent"}
	for _, platform := range []struct {
		arch  string
		modes []string
	}{
		{"aarch64", []string{"scalar", "libc", "sve", "sve2"}},
		{"riscv64", []string{"scalar", "libc", "rvv"}},
	} {
		target := platform.arch + "-linux-gnu"
		qemu := "qemu-" + platform.arch
		ref := filepath.Join(root, "reference-"+platform.arch)
		run(60, target+"-gcc", "-static", "-O3", "-std=c11", "reference.c", "-o", ref)
		run(180, compiler, "build", "--backend", "native", "--release", "--target", target)
		image := filepath.Join(root, "build", target, "native-bench")
		for _, position := range positions {
			check(os.Setenv("FAIRYC_SEARCH_POSITION", position))
			for _, mode := range platform.modes {
				out := run(60, qemu, "-cpu", "max", ref, mode)
				require(strings.Count(out, "\n") == 4, mode+" reference output incomplete")
			}
			out := run(60, qemu, "-cpu", "max", image)
			require(strings.Count(out, "\n") == 7, target+" output incomplete")
		}
		results[target] = object{"references": platform.modes, "llvmImageBytes": size(image), "referenceImageBytes": size(ref), "positions": positions, "checks": len(positions) * (1 + len(platform.modes))}
	}
	return object{"schema": "fairyc.cross-search/v1", "execution": "qemu-user max", "bytes": n, "targets": results}
}
