package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

const reader34 = `export read(a: view i32) -> i32 { return *a }
`
const caller34 = `use lib as lib
sum(a: view i32) -> i32 {
    first := *a
    middle := lib.read(a)
    return first + middle + *a
}
main() -> i32 {
    x := 14
    return sum(view x)
}
`
const reuse34 = " --reuse-loads calls.json"

func setupReads34(t *testing.T, root, caller, leaf string) {
	t.Helper()
	writeWorkspaceFile(t, root, "src/lib.fy", leaf)
	putBoundary(t, root, caller)
	writeWorkspaceFile(t, root, "calls.json", callerSnapshot(t, root))
}

func TestV34ReadReuse(t *testing.T) {
	root := boundaryProject(t, "v3")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	setupReads34(t, root, caller34, reader34)
	base := llvmCLI(t, root, "emit --ir")
	reduced := llvmCLI(t, root, "emit --ir"+reuse34)
	for _, op := range []string{"load i32, ptr %v", "load ptr, ptr %s"} {
		if strings.Count(base, op)-strings.Count(reduced, op) != 1 {
			t.Fatal(op, reduced)
		}
	}
	for _, op := range []string{"call i32 @fy_", "noalias", "call void @_Exit", "@llvm.sadd.with.overflow.i32"} {
		if strings.Count(base, op) != strings.Count(reduced, op) {
			t.Fatal(op)
		}
	}
	if !strings.Contains(llvmCLI(t, root, "inspect --optimization-report --release --json"+reuse34), `"reusedBorrowLoads":1`) {
		t.Fatal("missing reuse count")
	}
	binary := filepath.Join(root, "build", "sample")
	llvmCLI(t, root, "build --backend c --release")
	llvmStatus(t, binary, 42)
	buildV27(t, root, "--release")
	llvmStatus(t, binary, 42)
	if r := buildV27(t, root, "--release"+reuse34); r.IRReused != 2 || r.Compiled != 1 {
		t.Fatal(r)
	}
	llvmStatus(t, binary, 42)
	if r := buildV27(t, root, "--release"+reuse34); r.Compiled != 0 || r.Links != 0 {
		t.Fatal(r)
	}
	// A changed v7 provider with an otherwise identical call must miss the proof.
	writeWorkspaceFile(t, root, "src/lib.fy", reader34+"export extra() -> i32 { return 0 }\n")
	if a, b := llvmCLI(t, root, "emit --ir"), llvmCLI(t, root, "emit --ir"+reuse34); a != b {
		t.Fatal("stale evidence")
	}
	writeWorkspaceFile(t, root, "src/lib.fy", reader34)
	writeWorkspaceFile(t, root, "calls.json", "{}")
	if llvmCLI(t, root, "emit --ir"+reuse34) != base {
		t.Fatal("missing evidence")
	}
	for _, cmd := range []string{"build --backend c", "emit --mir", "emit --ir --target riscv64-linux-gnu", "emit --ir --target aarch64-linux-gnu"} {
		if c, _, _ := runForTest(strings.Fields(cmd+reuse34), root); c == 0 {
			t.Fatal(cmd)
		}
	}
}

func TestV34Barriers(t *testing.T) {
	root := boundaryProject(t, "v3")
	write := strings.NewReplacer("a: view", "a: edit", "x := 14", "var x := 14", "sum(view", "sum(edit").Replace(caller34)
	for _, tc := range []struct{ name, caller, leaf string }{
		{"write", write, "export read(a: edit i32) -> i32 { *a = 1\n return *a }\n"},
		{"two calls", strings.Replace(caller34, "middle := lib.read(a)", "middle := lib.read(a) + lib.read(a)", 1), reader34},
		{"foreign", caller34, "extern C other() -> i32\nexport read(a: view i32) -> i32 { return *a + unsafe { other() } }\n"},
		{"unsafe scope", caller34, "export read(a: view i32) -> i32 { return unsafe { *a } }\n"},
		{"unsafe", strings.Replace(caller34, "lib.read(a)", "unsafe { lib.read(a) }", 1), "export unsafe read(a: view i32) -> i32 { return *a }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupReads34(t, root, tc.caller, tc.leaf)
			if llvmCLI(t, root, "emit --ir") != llvmCLI(t, root, "emit --ir"+reuse34) {
				t.Fatal("crossed barrier")
			}
			if tc.name == "write" {
				llvmCLI(t, root, "build --backend native --release"+reuse34)
				llvmStatus(t, filepath.Join(root, "build", "sample"), 16)
			}
		})
	}
}

func TestV34TrapAndCleanup(t *testing.T) {
	root := boundaryProject(t, "v3")
	const drops = `extern C record()
resource Guard {
    drop { unsafe { record() } }
}
run() -> i32 {
    g := Guard {}
    x := 14
    return sum(view x)
}
extern C events() -> i32
main() -> i32 {
    if (run() != 42) { return 1 }
    return unsafe { events() }
}
`
	writeWorkspaceFile(t, root, "trace.c", "static int count; void record(void){++count;} int events(void){return count;}\n")
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["trace.c"]}`)
	for _, tc := range []struct {
		src  string
		code int
	}{
		{strings.Split(caller34, "main()")[0] + drops, 1},
		{strings.Replace(caller34, "x := 14", "x := 1073741824", 1), 130},
	} {
		setupReads34(t, root, tc.src, reader34)
		if llvmCLI(t, root, "emit --ir") == llvmCLI(t, root, "emit --ir"+reuse34) {
			t.Fatal("expected optimized caller")
		}
		for _, opts := range []string{"c", "native", "native" + reuse34} {
			llvmCLI(t, root, "build --release --backend "+opts)
			llvmStatus(t, filepath.Join(root, "build", "sample"), tc.code)
		}
	}
}

func TestV34DependencyBodyChange(t *testing.T) {
	root, dep := pathWorkspace(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	putBoundary(t, root, strings.Replace(caller34, "use lib as lib", "use api as lib", 1))
	writeWorkspaceFile(t, dep, "src/api.fy", reader34)
	writeWorkspaceFile(t, root, "calls.json", callerSnapshot(t, root))
	before := llvmCLI(t, root, "ownership-diff --contracts .")
	if llvmCLI(t, root, "emit --ir") == llvmCLI(t, root, "emit --ir"+reuse34) {
		t.Fatal("package call not optimized")
	}
	buildV27(t, root, "--release"+reuse34)
	// Introducing a helper preserves both public interfaces. The old
	// snapshot cannot authorize a non-leaf or resurrect the optimized unit.
	writeWorkspaceFile(t, dep, "src/api.fy", `export read(a: view i32) -> i32 { return helper(a) }
helper(a: view i32) -> i32 { return *a }
`)
	if before != llvmCLI(t, root, "ownership-diff --contracts .") {
		t.Fatal("expected identical public contracts")
	}
	if llvmCLI(t, root, "emit --ir") != llvmCLI(t, root, "emit --ir"+reuse34) {
		t.Fatal("stale leaf proof")
	}
	if r := buildV27(t, root, "--release"+reuse34); r.IRReused > 1 || r.Compiled < 3 {
		t.Fatal(r)
	}
	llvmStatus(t, filepath.Join(root, "build", "sample"), 42)
}
