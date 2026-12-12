package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFFICheckAdapter(t *testing.T) {
	root := sqliteFixture(t)
	args := []string{"ffi-check", "sqlite", "--header", "native/sqlite_adapter.h"}
	path := filepath.Join(root, "fairy.lock")
	before := readSourceFixture(t, root, "fairy.lock")
	header := string(readSourceFixture(t, root, args[3]))
	if code, out, diag := runForTest(args, root); code != 0 || out != "ffi-check ok: sqlite (5 declarations)\n" || diag != "" {
		t.Fatal(code, out, diag)
	}
	for _, change := range [][2]string{
		{"void **output", "void *output"}, {"void *handle", "const void *handle"},
		{"int32_t demo_close", "void demo_close"}, {"demo_step", "other_step"},
		{"void *statement, int32_t *output", "void *statement"}, {"demo_close(void *handle)", "demo_close()"},
	} {
		writeWorkspaceFile(t, root, args[3], strings.Replace(header, change[0], change[1], 1))
		if code, out, diag := runForTest(args, root); code != ExitBuildFailure || out != "" || diag == "" {
			t.Fatalf("%v %d %s %s", change, code, out, diag)
		}
	}
	for _, bad := range [][]string{args[:1], args[:3], append(args, "--bad"), {"ffi-check", "sqlite", "--check", "test.h"}} {
		if code, _, _ := runForTest(bad, root); code != ExitInvalidInvocation {
			t.Fatal(bad, code)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatal("lock changed")
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatal("unexpected publication")
	}
}

func TestZlibResource(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join("..", "..", "examples", "zlib_resource")
	for _, path := range []string{"fairy.toml", "fairy.lock", "fairy.linux.json", "src/main.fy", "src/stream.fy", "native/zlib_adapter.c", "native/zlib_adapter.h"} {
		writeWorkspaceFile(t, root, path, string(readSourceFixture(t, src, path)))
	}
	for _, args := range [][]string{{"check", "--locked"}, {"ffi-check", "stream", "--header", "native/zlib_adapter.h"}, {"ffi-check", "main", "--header", "native/zlib_adapter.h"}, {"ffi-wrap", "stream"}} {
		if code, _, diag := runForTest(args, root); code != 0 {
			t.Fatalf("%v %d %s", args, code, diag)
		}
	}
	if code, out, diag := runForTest([]string{"ffi-check", "stream", "--header", "native/zlib_adapter.h", "--ownership-report", "--strict"}, root); code != 0 || !strings.Contains(out, "cleanup Stream.handle verified") || diag != "" {
		t.Fatal(code, out, diag)
	}
	if os.Getenv("FAIRYC_TEST_ZLIB") != "1" {
		return
	}
	const want = `success result=7 acquired=1 ended=1 ok
init-error result=-10 acquired=0 ended=0 ok
data-error result=-20 acquired=1 ended=1 ok
early-return result=-30 acquired=1 ended=1 ok
explicit-close result=7 acquired=1 ended=1 ok
`
	for _, flags := range [][]string{nil, {"--release"}} {
		prepareNativeProfile(t, root, flags...)
		if code, out, diag := runForTest(append([]string{"run", "--locked"}, flags...), root); code != 0 || out != want || diag != "" {
			t.Fatal(code, out, diag)
		}
	}
}

func TestFFICheckRejectsUnreviewedInput(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource+"\n@ffi_unchecked unsafe extern C fn i32 external(ptr mut void handle);")
	writeWorkspaceFile(t, root, "api.h", "int external(void *handle);")
	args := []string{"ffi-check", "main", "--header", "api.h"}
	if code, out, diag := runForTest(args, root); code != ExitPackageFailure || out != "" || !strings.Contains(diag, "reviewed pointer ownership") {
		t.Fatal(code, out, diag)
	}
	// Keep this probe free of conditional cleanup: unchecked ownership must
	// independently make an otherwise matching signature fail strict review.
	reportArgs := append(args, "--ownership-report")
	strictArgs := append(reportArgs, "--strict")
	code, report, diag := runForTest(reportArgs, root)
	if code != ExitSuccess || diag != "" || !strings.Contains(report, "signatures matched: main (1 declarations)") ||
		!strings.Contains(report, "contract external @ffi_unchecked main.fy@") {
		t.Fatal(code, report, diag)
	}
	if code, out, diag := runForTest(strictArgs, root); code != ExitPackageFailure || out != report || !strings.Contains(diag, "FFI ownership review incomplete") {
		t.Fatal(code, out, diag)
	}
	writeWorkspaceFile(t, root, "src/main.fy", workspaceSessionRootSource+"\n@ffi_borrow(handle) unsafe extern C fn i32 external(ptr mut void handle);")
	if code, out, diag := runForTest(strictArgs, root); code != ExitSuccess || diag != "" ||
		!strings.Contains(out, "contract external @ffi_borrow(handle)") || strings.Contains(out, "@ffi_unchecked") {
		t.Fatal(code, out, diag)
	}
	writeWorkspaceFile(t, root, "api.h", "#include \"types.h\"\nstatus_t external(void *handle);")
	writeWorkspaceFile(t, root, "types.h", "#include <stdint.h>\ntypedef int32_t status_t;")
	if code, _, diag := runForTest(args, root); code != 0 {
		t.Fatal(code, diag)
	}
	writeWorkspaceFile(t, root, "api.h", strings.Repeat(" ", (4<<20)+1))
	if code, _, diag := runForTest(args, root); code != ExitPackageFailure || !strings.Contains(diag, "4 MiB") {
		t.Fatal(code, diag)
	}
}

func TestFFIOwnershipReport(t *testing.T) {
	root := sqliteFixture(t)
	args := []string{"ffi-check", "sqlite", "--header", "native/sqlite_adapter.h", "--ownership-report"}
	code, out, diag := runForTest(args, root)
	if code != 0 || diag != "" {
		t.Fatal(code, diag)
	}
	for _, want := range []string{"signatures matched: sqlite (5 declarations)", "@ffi_out_owned(output)", "@ffi_consume_success(handle)", "acquisition raw verified", "cleanup Database.handle conditional", "cleanup Statement.handle verified", "child-before-parent", "raw aliases"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s in %s", want, out)
		}
	}
	if code, report, diag := runForTest(append(args, "--strict"), root); code != ExitPackageFailure || report != out || !strings.Contains(diag, "incomplete") {
		t.Fatal(code, report, diag)
	}
	src := string(readSourceFixture(t, root, "src/sqlite.fy"))
	writeWorkspaceFile(t, root, "src/sqlite.fy", strings.Replace(src, "let Statement statement = Statement", "if(status != 0){return .err(20);} let Statement statement = Statement", 1))
	if code, _, diag := runForTest(args, root); code != 0 {
		t.Fatal(code, diag)
	}
	writeWorkspaceFile(t, root, "src/sqlite.fy", strings.Replace(src, "@ffi_borrow(statement)\n@ffi_borrow(output)", "@ffi_unchecked", 1))
	if code, report, diag := runForTest(args, root); code != 0 || !strings.Contains(report, "demo_step @ffi_unchecked sqlite.fy@") {
		t.Fatal(code, report, diag)
	}
	if code, _, _ := runForTest(append(args, "--strict"), root); code != ExitPackageFailure {
		t.Fatal("unchecked declaration accepted in strict review")
	}
	writeWorkspaceFile(t, root, "native/sqlite_adapter.h", "int demo_step(void);")
	if code, out, _ := runForTest(args, root); code != ExitBuildFailure || out != "" {
		t.Fatal(code, out)
	}
}

func TestFFICleanupPaths(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	writeWorkspaceFile(t, root, "api.h", "void release(void *h); int flag(void);")
	const release = "unsafe{release(this.h);};"
	for _, tc := range []struct{ name, body, want string }{
		{"exclusive", "if(unsafe{flag()}==0){" + release + "}else{" + release + "}", "verified"},
		{"missing", "if(unsafe{flag()}==0){" + release + "}", "missing"},
		{"double", release + release, "duplicate"},
		{"nullable", "if(this.h!=null){" + release + "}", "verified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeWorkspaceFile(t, root, "src/main.fy", "module main; @ffi_consume(h) unsafe extern C fn void release(ptr mut void h); unsafe extern C fn i32 flag(); resource Handle{ptr mut void h;cleanup{"+tc.body+"}} fn i32 main(){return 0;}")
			if tc.want == "duplicate" {
				if code, _, diag := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(diag, "duplicate") {
					t.Fatal(code, diag)
				}
				return
			}
			args := []string{"ffi-check", "main", "--header", "api.h"}
			if code, _, diag := runForTest(args, root); code != 0 {
				t.Fatal(code, diag)
			}
			want := ExitSuccess
			if tc.want != "verified" {
				want = ExitPackageFailure
			}
			if code, report, diag := runForTest(append(args, "--ownership-report", "--strict"), root); code != want || !strings.Contains(report, "cleanup Handle.h "+tc.want) {
				t.Fatal(code, report, diag)
			}
		})
	}
}

func TestFFIOwnershipJSON(t *testing.T) {
	const release = "unsafe{release(this.h);};"
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	writeWorkspaceFile(t, root, "api.h", "void release(void *h); int flag(void);")
	for _, tc := range []struct {
		body, status, last string
		code               int
	}{
		{release, "verified", "consume", 0},
		{"if(unsafe{flag()}==0){" + release + "}", "partial", "fallthrough", ExitPackageFailure},
		{release + release, "partial", "consume", ExitSourceDiagnostics},
	} {
		writeWorkspaceFile(t, root, "src/main.fy", "module main; @ffi_consume(h) unsafe extern C fn void release(ptr mut void h); unsafe extern C fn i32 flag(); resource Handle{ptr mut void h;cleanup{"+tc.body+"}} fn i32 main(){return 0;}")
		r := readOwnershipReview(t, root, tc.code, "ffi-check", "main", "--header", "api.h", "--ownership-report", "--strict", "--json")
		if r.Status != tc.status || len(r.Paths) != 1 {
			t.Fatal(r)
		}
		steps := r.Paths[0].Steps
		if len(steps) == 0 || steps[len(steps)-1].Kind != tc.last {
			t.Fatal(r)
		}
		if tc.code == ExitSourceDiagnostics {
			if r.Header != "not_checked" || r.Paths[0].Status != "duplicate" || len(steps) != 2 || steps[0].At.Start >= steps[1].At.Start {
				t.Fatal(r)
			}
		} else if r.Header != "matched" || len(r.Contracts) != 2 {
			t.Fatal(r)
		}
	}
}

func TestFFISQLiteReviewEvidence(t *testing.T) {
	root := sqliteFixture(t)
	args := []string{"ffi-check", "sqlite", "--header", "native/sqlite_adapter.h", "--ownership-report", "--json"}
	r := readOwnershipReview(t, root, 0, args...)
	if r.Header != "matched" || r.Status != "partial" || !r.SourceVerified || len(r.Dependencies) == 0 {
		t.Fatal(r)
	}
	var adopted, conditional bool
	for _, p := range r.Paths {
		if len(p.Steps) == 0 {
			t.Fatal(p)
		}
		last := p.Steps[len(p.Steps)-1].Kind
		if p.Kind == "acquisition" && last == "adopt" {
			adopted = true
		}
		if p.Name == "Database.handle" && p.Status == "conditional" && last == "consume-on-success" {
			conditional = true
		}
	}
	if !adopted || !conditional {
		t.Fatal(r)
	}
	writeWorkspaceFile(t, root, "native/sqlite_adapter.h", "int demo_step(void);")
	if code, out, _ := runForTest(args, root); code != ExitBuildFailure || out != "" {
		t.Fatal(code, out)
	}
}

func TestFFIDiffChecksBothHeaders(t *testing.T) {
	a, b := sqliteFixture(t), sqliteFixture(t)
	args := []string{"ownership-diff", a, b, "--ffi", "--module", "sqlite", "--header", "native/sqlite_adapter.h", "--json"}
	if code, out, diag := runForTest(args, a); code != 0 || !strings.Contains(out, `"headerModule":"sqlite","changes":[]`) {
		t.Fatal(code, out, diag)
	}
	for _, root := range []string{a, b} {
		original := readSourceFixture(t, root, args[7])
		writeWorkspaceFile(t, root, args[7], "int demo_step(void);")
		if code, out, diag := runForTest(args, a); code != ExitBuildFailure || out != "" {
			t.Fatal(code, out, diag)
		}
		writeWorkspaceFile(t, root, args[7], string(original))
	}
	args[7] = "../other.h"
	if code, out, _ := runForTest(args, a); code != ExitInvalidInvocation || out != "" {
		t.Fatal(code, out)
	}
}

func TestFFIDiffHeaderWorkspaceBoundary(t *testing.T) {
	for _, side := range []string{"baseline", "candidate"} {
		t.Run(side, func(t *testing.T) {
			a, b := sqliteFixture(t), sqliteFixture(t)
			root := a
			if side == "candidate" {
				root = b
			}
			const header = "native/sqlite_adapter.h"
			// Use identical, valid headers so a C signature failure cannot satisfy the test.
			external := t.TempDir()
			writeWorkspaceFile(t, external, header, string(readSourceFixture(t, root, header)))
			for _, workspace := range []string{a, b} {
				target := "native"
				if workspace == root {
					target = filepath.Join(external, "native")
				}
				if err := os.Symlink(target, filepath.Join(workspace, "include")); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"ownership-diff", a, b, "--ffi", "--module", "sqlite", "--header", "include/sqlite_adapter.h", "--json"}
			if code, out, diag := runForTest(args, a); code != ExitPackageFailure || out != "" || diag == "" {
				t.Fatal(code, out, diag)
			}
			if err := os.Remove(filepath.Join(root, "include")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("native", filepath.Join(root, "include")); err != nil {
				t.Fatal(err)
			}
			if code, out, diag := runForTest(args, a); code != ExitSuccess || !strings.Contains(out, `"headerModule":"sqlite"`) || diag != "" {
				t.Fatal(code, out, diag)
			}
			if code, out, diag := runForTest([]string{"ffi-check", "sqlite", "--header", filepath.Join(external, header)}, root); code != ExitSuccess || out == "" || diag != "" {
				t.Fatal(code, out, diag)
			}
		})
	}
}
