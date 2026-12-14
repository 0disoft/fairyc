package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
	"github.com/0disoft/fairyc/internal/parallel"
	"github.com/0disoft/fairyc/internal/target"
)

func splitSource(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../examples/parallel_split/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestV213Parallel(t *testing.T) {
	root, _ := llvmProject(t)
	body := splitSource(t)
	if llvmCLI(t, root, "examples --topic parallel") != body {
		t.Fatal("embedded parallel example drift")
	}
	writeV26(t, root, "src/main.fy", body)
	llvmCLI(t, root, "fmt --check --workspace")
	llvmCLI(t, root, "lock")
	for range 2 {
		llvmCLI(t, root, "check --locked --cache")
	}
	for _, id := range targetsV25() {
		if id == target.X8664LinuxGNU {
			llvmCLI(t, root, "prepare --release")
			llvmCLI(t, root, "build --backend c --locked --release --target "+string(id))
		} else {
			llvmCLI(t, root, "build --backend c --release --target "+string(id))
		}
		for _, policy := range []string{"scope", "pool", "serial"} {
			t.Setenv("FAIRYC_PARALLEL", policy)
			runNativeV26(t, root, id, 0)
		}
	}
}

func TestV213JoinAndAtomic(t *testing.T) {
	const src = `plus(x: i32, y: i32) -> i32 {
    return x + y
}
nested(x: i32) -> i32 {
    parallel {
        a := spawn plus(x, 1)
        b := spawn plus(x, 2)
    }
    return a + b
}
main() -> i32 {
    var counter := atomic.new(1)
    var second := atomic.new(4)
    for i in 0..64 {
        parallel {
            a := spawn nested(3)
            spawn atomic.exchange(edit counter, 5, relaxed)
            spawn atomic.compare_exchange(edit second, 4, 9, acq_rel, acquire)
            b := spawn nested(4)
        }
        assert(a + b == 20)
    }
    assert(atomic.load(view counter, acquire) == 5)
    assert(atomic.load(view second, acquire) == 9)
    return 0
}
`
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", src)
	t.Setenv("FAIRYC_PARALLEL", "pool")
	for _, id := range targetsV25() {
		llvmCLI(t, root, "build --backend c --release --target "+string(id))
		runNativeV26(t, root, id, 0)
	}
}

func TestV213Reject(t *testing.T) {
	root, _ := llvmProject(t)
	src := splitSource(t)
	for _, pair := range [][2]string{
		{"edit data[0..4]", "edit data[0..5]"},
		{"edit data[4..8]", "edit data[4..9]"},
		{"edit data[4..8]", "edit data[4..4]"},
		{"edit data[pivot..]", "edit data[..pivot]"},
		{"edit data[pivot..]", "data[pivot..]"},
		{"edit data[pivot..]", "edit data[pivot + 1..]"},
		{"edit data[pivot..]", "edit data[4..8]"},
		{"spawn add(edit data[4..8], 4)", "bad := spawn sum(view data[2..6])"},
		{"right := spawn sum(view data[4..8])", "spawn add(edit data[4..8], left)\n        right := spawn sum(view data[4..8])"},
		{"left := spawn sum(view data[0..4])", "left := spawn add(edit data[0..4], 1)"},
		{"spawn add(edit data[0..4], delta)", "spawn add(edit data[0..4], delta + 1)"},
		{"spawn add(edit data[4..8], 4)", "return 1"},
	} {
		body := strings.Replace(src, pair[0], pair[1], 1)
		writeV26(t, root, "src/main.fy", body)
		if code, _, diag := runForTest([]string{"check"}, root); body == src || code != ExitSourceDiagnostics {
			t.Errorf("%v: %d %s", pair, code, diag)
		}
	}
	for _, pivot := range []string{"0", "8", "9"} {
		writeV26(t, root, "src/main.fy", strings.Replace(src, "0..8], 4)", "0..8], "+pivot+")", 1))
		llvmCLI(t, root, "build --backend c")
		llvmStatus(t, filepath.Join(root, "build/native-backend"), 129)
	}
}

func TestV213Verify(t *testing.T) {
	_, w := sourceV25(t, splitSource(t), target.X8664LinuxGNU)
	wire, err := mircodec.Encode(w.program, 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	p, err := mircodec.Decode(wire, 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	var ranges []*parallel.Argument
	for _, f := range p.Functions {
		for _, b := range f.Blocks {
			if j := b.Terminator.Parallel; j != nil && j.Args[0].Range && j.Args[0].Mode == parallel.Edit {
				ranges = append(ranges, &j.Args[0])
			}
		}
	}
	if len(ranges) != 4 {
		t.Fatal(len(ranges))
	}
	for _, r := range ranges {
		saved := *r
		if r.Split != 0 {
			r.Split = 1000
		} else {
			r.Start = 0
			r.End = 8
		}
		if len(mir.Verify(p)) == 0 {
			t.Fatalf("invalid range accepted: %+v", r)
		}
		*r = saved
	}
}

func TestV213FieldRanges(t *testing.T) {
	const src = `struct Buffers {
    a: [4]i32
    b: [4]i32
}

fill(part: edit []i32, x: i32) {
    part[0] = x
}

main() -> i32 {
    var buf := Buffers { a: [0 repeat 4], b: [0 repeat 4] }
    parallel {
        spawn fill(edit buf.a[0..2], 10)
        spawn fill(edit buf.a[2..4], 11)
        spawn fill(edit buf.b[0..2], 12)
    }
    return buf.a[0] + buf.a[2] + buf.b[0] - 33
}
`
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", src)
	for _, id := range targetsV25() {
		llvmCLI(t, root, "build --backend c --release --target "+string(id))
		runNativeV26(t, root, id, 0)
	}
	writeV26(t, root, "src/main.fy", strings.Replace(src, "edit buf.b", "edit buf.a", 1))
	if c, _, d := runForTest([]string{"check"}, root); c != ExitSourceDiagnostics || !strings.Contains(d, "overlapping") {
		t.Fatal(c, d)
	}
}

func TestV213WorkerCreationFailure(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", splitSource(t))
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["unavailable.c"]}`)
	writeV26(t, root, "unavailable.c", `#include <pthread.h>
#include <errno.h>
#include <stdio.h>
int pthread_create(pthread_t *t, const pthread_attr_t *attr, void *(*f)(void *), void *arg) {
    (void)t; (void)attr; (void)f; (void)arg;
    fputs("fallback\n", stderr);
    return EAGAIN;
}
`)
	llvmCLI(t, root, "build --backend c --release")
	for policy, attempts := range map[string]int{"pool": 1, "scope": 3, "serial": 0} {
		t.Setenv("FAIRYC_PARALLEL", policy)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		out, err := exec.CommandContext(ctx, filepath.Join(root, "build/native-backend")).CombinedOutput()
		cancel()
		if err != nil || string(out) != strings.Repeat("fallback\n", attempts) {
			t.Fatalf("%s: %v %s", policy, err, out)
		}
	}
}
