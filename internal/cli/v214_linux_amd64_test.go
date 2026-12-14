package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV214NativeCleanup(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		exit         int
	}{
		{"nest", `extern C record(id: i32)
extern C events() -> i32
resource Leaf {
    id: i32
    drop {
        unsafe { record(self.id) }
    }
}
resource Parent {
    x: Leaf
    y: Leaf
    drop {
        unsafe { record(3) }
    }
}
run() {
    a := Leaf { id: 1 }
    b := Leaf { id: 2 }
    owner := Parent { x: move a, y: move b }
}
main() -> i32 {
    run()
    assert(unsafe { events() } == 321)
    return 0
}
`, 0},
		{"loop", `extern C record(id: i32)
extern C events() -> i32
resource Leaf {
    id: i32
    drop {
        unsafe { record(self.id) }
    }
}
take(n: i32) -> Leaf fails i32 {
    if n == 3 { fail 7 }
    return Leaf { id: n }
}
run() -> i32 fails i32 {
    var i := 0
    for i < 5 {
        i += 1
        leaf := try take(i)
        if i == 1 { continue }
        if i == 2 { break }
    }
    last := Leaf { id: 3 }
    gone := try take(3)
    return 99
}
main() -> i32 {
    x := run() catch err {
        assert(err == 7)
        assert(unsafe { events() } == 123)
        return 0
    }
    return x
}
`, 0},
		{"owned-option", `extern C record(id: i32)
extern C events() -> i32
resource Leaf {
    id: i32
    drop {
        unsafe { record(self.id) }
    }
}
pick(flag: bool) -> option[Leaf] {
    if flag { return .some(Leaf { id: 1 }) }
    return .none
}
run() {
    a := pick(true)
    b := pick(false)
}
main() -> i32 {
    run()
    assert(unsafe { events() } == 1)
    return 0
}
`, 0},
		{"tags", `enum Message {
    Empty
    Number { value: i32 }
}
read(m: Message) -> option[i32] {
    return switch (m) {
        case .Number { value: x }: { .some(x) }
        case .Empty: { .none }
    }
}
main() -> i32 {
    m: Message = .Number { value: 42 }
    return switch (read(m)) {
        case .some(x): { x }
        case .none: { 1 }
    }
}
`, 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := llvmProject(t)
			writeV26(t, root, "src/main.fy", tc.source)
			if tc.name != "tags" {
				writeV26(t, root, "bridge.c", `static int trace; void record(int n){trace=trace*10+n;} int events(void){return trace;}
`)
				writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["bridge.c"]}`)
			}
			for _, id := range targetsV25() {
				opts := "--release --target " + string(id)
				buildV27(t, root, opts)
				runNativeV26(t, root, id, tc.exit)
				if hit := buildV27(t, root, opts); hit.Compiled != 0 || hit.CCompiled != 0 || hit.Links != 0 {
					t.Fatalf("repeated build: %+v", hit)
				}
				if tc.name == "tags" {
					reordered := strings.Replace(tc.source, "Empty\n    Number { value: i32 }", "Number { value: i32 }\n    Empty", 1)
					writeV26(t, root, "src/main.fy", reordered)
					if r := buildV27(t, root, opts); r.IRReused != 0 || r.Compiled == 0 {
						t.Fatalf("stale enum layout: %+v", r)
					}
					runNativeV26(t, root, id, tc.exit)
					writeV26(t, root, "src/main.fy", tc.source)
				}
			}
		})
	}
}

func TestV214ForwardedCleanup(t *testing.T) {
	for _, src := range []string{`extern C acquire() -> owned *void
extern C release(h: consume *void)
extern C attempt(h: consume *void on success) -> i32 success 0
get() -> *void {
    return unsafe { acquire() }
}
dispose(p: *void) {
    unsafe { release(p) }
}
resource Owner {
    handle: *void
    drop {
        status := unsafe { attempt(self.handle) }
        if status != 0 { dispose(self.handle) }
    }
}
main() -> i32 {
    raw := get()
    o := Owner { handle: raw }
    return 0
}
`, `extern C acquire() -> owned *void
extern C release(h: consume *void)
get() -> *void {
    return unsafe { acquire() }
}
dispose(p: *void) {
    unsafe { release(p) }
}
resource Owner {
    handle: *void
    drop {
        for self.handle != null {
            dispose(self.handle)
            break
        }
    }
}
main() -> i32 {
    raw := get()
    o := Owner { handle: raw }
    return 0
}
`} {
		root, _ := llvmProject(t)
		writeV26(t, root, "src/main.fy", src)
		args := []string{"experimental", "atlas-ownership", "main", "--json"}
		r := readOwnershipReview(t, root, 0, args...)
		if r.Status != "verified" || len(r.Paths) == 0 || r.Paths[0].Name != "raw" || len(r.CleanupExits) != 1 || len(r.CleanupExits[0].Drops) != 1 || r.CleanupExits[0].Drops[0].Name != "o" {
			t.Fatalf("%+v", r)
		}
		bad := strings.Replace(src, "!= 0", "== 0", 1)
		bad = strings.Replace(bad, "!= null", "== null", 1)
		writeV26(t, root, "src/main.fy", bad)
		want := ExitSuccess
		if strings.Contains(bad, "status ==") {
			want = ExitSourceDiagnostics
		}
		if got := readOwnershipReview(t, root, want, args...); got.Status != "partial" || got.SourceVerified != (want == ExitSuccess) {
			t.Fatalf("%+v", got)
		}
	}
}

func TestV214SQLiteEvidence(t *testing.T) {
	root := sqliteFixture(t)
	for _, file := range []string{"fairy.toml", "fairy.lock", "src/main.fy", "src/sqlite.fy"} {
		writeWorkspaceFile(t, root, file, string(readSourceFixture(t, "../../examples/sqlite_resource/language22", file)))
	}
	llvmCLI(t, root, "check --backend native")
	for _, tc := range []struct{ site, kind, name, parent string }{
		{"src/main.fy:12", "propagate", "db", ""},
		{"src/sqlite.fy:64", "return", "statement", "db"},
	} {
		r := readOwnershipReview(t, root, 0, "explain", "ownership", tc.site, "--paths", "--json")
		if len(r.CleanupExits) != 1 || r.CleanupExits[0].Kind != tc.kind || len(r.CleanupExits[0].Drops) != 1 {
			t.Fatalf("%+v", r)
		}
		d := r.CleanupExits[0].Drops[0]
		if d.Name != tc.name || d.Parent != tc.parent {
			t.Fatalf("%+v", d)
		}
	}
	if os.Getenv("FAIRYC_TEST_SQLITE") == "1" {
		llvmCLI(t, root, "prepare --all")
		for _, flags := range []string{"", " --backend native --cache"} {
			llvmCLI(t, root, "build --locked --release"+flags)
			out, err := exec.Command(filepath.Join(root, "build", "sqlite-resource")).CombinedOutput()
			if err != nil || string(out) != `success result=42 events=OPSFC ok
open-error result=-10 events=OC ok
no-handle result=-10 events=- ok
prepare-error result=-20 events=OC ok
step-error result=-30 events=OPSFC ok
early-return result=-40 events=OPFC ok
explicit-close result=42 events=OPSFCX ok
` {
				t.Fatalf("%s: %v %s", flags, err, out)
			}
		}
	}
}

func TestV214ForwardedConsumerDiff(t *testing.T) {
	before, _ := llvmProject(t)
	after, _ := llvmProject(t)
	const src = `extern C release(h: consume *void)
extern C finish(h: consume *void)
dispose(p: *void) { unsafe { release(p) } }
close(p: *void) { dispose(p) }
resource Owner {
    handle: *void
    drop { close(self.handle) }
}
main() -> i32 { return 0 }
`
	writeV26(t, before, "src/main.fy", src)
	writeV26(t, after, "src/main.fy", strings.Replace(src, "release(p)", "finish(p)", 1))
	code, out, diag := runForTest([]string{"ownership-diff", before, after, "--ffi", "--json"}, after)
	if code != 1 || !strings.Contains(out, "verified:release") || !strings.Contains(out, "verified:finish") {
		t.Fatal(code, out, diag)
	}
}
