package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sqliteFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "examples", "sqlite_resource")
	for _, name := range []string{"fairy.toml", "fairy.lock", "fairy.linux.json", "src/main.fy", "src/sqlite.fy", "native/sqlite_adapter.c", "native/sqlite_adapter.h"} {
		writeWorkspaceFile(t, root, name, string(readSourceFixture(t, fixture, name)))
	}
	return root
}

func TestSQLiteResourceAfterMove(t *testing.T) {
	root := sqliteFixture(t)
	main := string(readSourceFixture(t, root, "src/main.fy"))
	for _, bad := range []string{"sqlite::close(db);", "let i32 again = sqlite::query(ref db, scenario)?;"} {
		src := strings.Replace(main, "sqlite::close(db);", "sqlite::close(db);\n        "+bad, 1)
		writeWorkspaceFile(t, root, "src/main.fy", src)
		code, _, diag := runForTest([]string{"check"}, root)
		if code != ExitSourceDiagnostics || !strings.Contains(diag, "E1101: resource is used after ownership was moved (db)") || !strings.Contains(diag, "borrow with ref") || !strings.Contains(diag, "declaration: main.fy:") || !strings.Contains(diag, "move: main.fy:") {
			t.Fatal(diag)
		}
		code, out, diag := runForTest([]string{"check", "--json"}, root)
		var report struct {
			Diagnostics []checkJSONDiagnostic `json:"diagnostics"`
		}
		if code != ExitSourceDiagnostics || json.Unmarshal([]byte(out), &report) != nil || len(report.Diagnostics) != 1 {
			t.Fatal(out, diag)
		}
		d := report.Diagnostics[0]
		if d.Code != "E1101" || len(d.Related) != 2 || d.Related[0].Role != "declaration" || d.Related[1].Role != "move" || d.Location == nil || d.Related[0].Location == nil || d.Related[1].Location == nil {
			t.Fatalf("%+v", d)
		}
		if !(d.Related[0].Location.StartByte < d.Related[1].Location.StartByte && d.Related[1].Location.StartByte < d.Location.StartByte) {
			t.Fatal(out)
		}
	}
}

func TestSQLiteResourceNative(t *testing.T) {
	if os.Getenv("FAIRYC_TEST_SQLITE") != "1" {
		t.Skip("set FAIRYC_TEST_SQLITE=1 with SQLite development files")
	}
	root := sqliteFixture(t)
	for _, args := range [][]string{{"lock", "--native"}, {"lock", "--native", "--release"}} {
		if code, _, diag := runForTest(args, root); code != 0 {
			t.Fatal(diag)
		}
	}
	const want = `success result=42 events=OPSFC ok
open-error result=-10 events=OC ok
no-handle result=-10 events=- ok
prepare-error result=-20 events=OC ok
step-error result=-30 events=OPSFC ok
early-return result=-40 events=OPFC ok
explicit-close result=42 events=OPSFCX ok
`
	for _, args := range [][]string{{"run", "--locked"}, {"run", "--locked", "--release"}} {
		if code, out, diag := runForTest(args, root); code != 0 || out != want || diag != "" {
			t.Fatalf("%v: %d %q %q", args, code, out, diag)
		}
	}
	code, out, diag := runForTest([]string{"build", "--locked", "--json", "--timings"}, root)
	var receipt workspaceBuildReceipt
	var timing nativeBuildTimingsReport
	if code != 0 || json.Unmarshal([]byte(out), &receipt) != nil || json.Unmarshal([]byte(diag), &timing) != nil || timing.Build == nil || !slices.Contains([]string{"no_record", "ineligible", "toolchain_bypass"}, timing.Build.Artifact) {
		t.Fatalf("native build: %d %s %s", code, out, diag)
	}
	for _, path := range []string{"fairy.linux.json", "native/sqlite_adapter.c"} {
		want := nativeInputDigest{Path: path, SHA256: fmt.Sprintf("%x", sha256.Sum256(readSourceFixture(t, root, path)))}
		if !slices.Contains(receipt.NativeInputs.Files, want) {
			t.Fatalf("missing declared input %s: %s", path, out)
		}
	}
	image := "build/sqlite-resource"
	before := readSourceFixture(t, root, image)
	config := string(readSourceFixture(t, root, "fairy.linux.json"))
	writeWorkspaceFile(t, root, "fairy.linux.json", strings.Replace(config, "sqlite3", "fairyc_missing_sqlite_xyz", 1))
	if code, _, diag := runForTest([]string{"build", "--locked"}, root); code != ExitBuildFailure || !strings.Contains(diag, "fairyc_missing_sqlite_xyz") {
		t.Fatalf("missing library: %d %s", code, diag)
	}
	if !bytes.Equal(before, readSourceFixture(t, root, image)) {
		t.Fatal("failed link replaced prior image")
	}
}

func TestMajorSQLiteAdoption(t *testing.T) {
	root := sqliteFixture(t)
	src := string(readSourceFixture(t, root, "src/sqlite.fy"))
	for _, change := range []struct{ old, new, want string }{
		{"let Database db =", "if (status != 0) { return .err(10); }\n let Database db =", "owned FFI output"},
		{"db.handle == null", "raw == null", "E1101"},
		{"@ffi_consume(statement)", "@ffi_borrow(statement)", "owned FFI output"},
	} {
		writeWorkspaceFile(t, root, "src/sqlite.fy", strings.Replace(src, change.old, change.new, 1))
		if code, _, diag := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(diag, change.want) {
			t.Fatalf("%s: %d %s", change.old, code, diag)
		}
	}
}

func TestMajorNativeLockHeader(t *testing.T) {
	if os.Getenv("FAIRYC_TEST_SQLITE") != "1" {
		t.Skip("needs SQLite development files")
	}
	root := sqliteFixture(t)
	src := readSourceFixture(t, root, "native/sqlite_adapter.c")
	writeWorkspaceFile(t, root, "native/sqlite_adapter.c", "#include \"local.h\"\n"+string(src))
	writeWorkspaceFile(t, root, "native/local.h", "#define LOCAL_VERSION 1\n")
	if code, _, diag := runForTest([]string{"lock", "--native"}, root); code != 0 {
		t.Fatal(diag)
	}
	if code, _, diag := runForTest([]string{"build", "--locked"}, root); code != 0 {
		t.Fatal(diag)
	}
	image := readSourceFixture(t, root, "build/sqlite-resource")
	writeWorkspaceFile(t, root, "native/local.h", "#define LOCAL_VERSION 2\n")
	if code, _, diag := runForTest([]string{"build", "--locked"}, root); code != ExitBuildFailure || !strings.Contains(diag, "native inputs differ") {
		t.Fatalf("%d %s", code, diag)
	}
	if !bytes.Equal(image, readSourceFixture(t, root, "build/sqlite-resource")) {
		t.Fatal("mismatch published image")
	}
}

func TestDependentSQLiteStatement(t *testing.T) {
	root := sqliteFixture(t)
	src := string(readSourceFixture(t, root, "src/main.fy"))
	src = strings.Replace(src, "let i32 value = sqlite::query(ref db, scenario)?;", "let statement = sqlite::prepare(ref db, scenario)?; sqlite::close(db); return .ok(42);", 1)
	src = src[:strings.Index(src, "    if (scenario == 6)")] + "}\n" + src[strings.Index(src, "@effects(console, filesystem)"):]
	writeWorkspaceFile(t, root, "src/main.fy", src)
	if code, _, diag := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(diag, "statement depends on it") {
		t.Fatalf("%d %s", code, diag)
	}
	code, out, diag := runForTest([]string{"check", "--json"}, root)
	var report struct {
		Diagnostics []checkJSONDiagnostic `json:"diagnostics"`
	}
	if code != ExitSourceDiagnostics || json.Unmarshal([]byte(out), &report) != nil || len(report.Diagnostics) != 1 {
		t.Fatal(out, diag)
	}
	d := report.Diagnostics[0]
	if d.Code != "E1110" || len(d.Related) != 2 || d.Related[0].Role != "dependent" || d.Related[1].Role != "owner" || d.Related[0].Location == nil || d.Related[1].Location == nil {
		t.Fatal(out)
	}
}

func TestDependentSQLiteExplicitFinish(t *testing.T) {
	if os.Getenv("FAIRYC_TEST_SQLITE") != "1" {
		t.Skip("needs SQLite development files")
	}
	root := sqliteFixture(t)
	src := string(readSourceFixture(t, root, "src/main.fy"))
	src = strings.Replace(src, "@effects(filesystem)", `@closes(child)
@effects(filesystem)
fn void finish(sqlite::Statement child) {}

@effects(filesystem)`, 1)
	src = strings.Replace(src, "let i32 value =", `if (scenario == 5) {
        let alias = ref db;
        let statement = sqlite::prepare(alias, scenario)?;
        finish(statement);
        sqlite::close(db);
        return .err(40);
    }
    let i32 value =`, 1)
	writeWorkspaceFile(t, root, "src/main.fy", src)
	if code, out, diag := runForTest([]string{"run"}, root); code != 0 || !strings.Contains(out, "early-return result=-40 events=OPFC ok") {
		t.Fatalf("%d %s %s", code, out, diag)
	}
}
