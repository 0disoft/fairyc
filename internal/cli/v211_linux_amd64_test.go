package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/target"
)

func TestV211Reference(t *testing.T) {
	root, _ := llvmProject(t)
	var r struct {
		SchemaVersion, Language, SDK, Grammar string
		Examples                              []string
	}
	if err := json.Unmarshal([]byte(llvmCLI(t, root, "language --json")), &r); err != nil || r.SchemaVersion != "fairyc.language/v1" || r.Language != "fairyc-language/22" || r.SDK != sdkstdlib.NameFirstVersion || !strings.Contains(r.Grammar, "parallel =") || strings.Join(r.Examples, ",") != "generics,io,ownership,parallel,vector,vector-ownership" {
		t.Fatal(r, err)
	}
	if strings.Join(r.Examples, "\n")+"\n" != llvmCLI(t, root, "examples --list") {
		t.Fatal("inconsistent inventory")
	}
	for _, topic := range r.Examples {
		body := llvmCLI(t, root, "examples --topic "+topic)
		writeV26(t, root, "src/main.fy", body)
		llvmCLI(t, root, "check")
		llvmCLI(t, root, "fmt --check --workspace")
		llvmCLI(t, root, "build --backend c")
		if topic == "io" {
			if got := llvmCLI(t, root, "run"); got != "Hello, Fairy C!\n" {
				t.Fatal(got)
			}
		} else {
			runNativeV26(t, root, target.X8664LinuxGNU, 0)
		}
	}
	for _, bad := range []string{"examples --topic ../main", "language --json x", "examples --list --topic io"} {
		if c, _, _ := runForTest(strings.Fields(bad), root); c != ExitInvalidInvocation {
			t.Fatal(bad, c)
		}
	}
}

func TestV211MigrateWorkspace(t *testing.T) {
	const original = `module main;
import answer as answer;
resource Token {
    i32 value;
    cleanup {}
}
fn i32 take(Token t) {return t.value;}
fn i32 main() {
    let Token t = Token { .value = answer::value() };
    return take(t) - 42;
}
`
	root := writeWorkspaceSessionFixture(t, original)
	cmd := "migrate --from 1 --to 2 "
	if c, _, d := runForTest(strings.Fields(cmd+"--check"), root); c != ExitFormattingDifference {
		t.Fatal(c, d)
	}
	if string(readSourceFixture(t, root, "src/main.fy")) != original {
		t.Fatal("preview wrote files")
	}
	llvmCLI(t, root, cmd+"--write")
	for _, name := range []string{"src/main.fy", "libs/answer/src/answer.fy", "libs/answer/fairy.toml", "fairy.toml"} {
		if _, err := os.Stat(filepath.Join(root, ".fairyc-v1-backup", name)); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(string(readSourceFixture(t, root, "src/main.fy")), "take(move t)") {
		t.Fatal("missing move")
	}
	llvmCLI(t, root, "check --locked")
	llvmCLI(t, root, "run")
}

func TestV211MigrateLoops(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "fairy.toml", strings.Replace(string(readSourceFixture(t, root, "fairy.toml")), "language/22", "language/21", 1))
	writeV26(t, root, "src/main.fy", `module main;
fn T identity<T>(T x) { return x; }
fn Result<i32, i32> get() { return .ok(42); }
fn Result<i32, i32> read() {
    let i32 x = get()?;
    return .ok(x);
}
fn void scan(ref u8[] data) {
    for (let u8 item in data) { assert(item == 65); }
}
fn i32 main(){
    scan(b"AA");
    for (var usize i = 0; i < 3; i += 1) { assert(i < 3); }
    return identity<i32>(42) - 42;
}
`)
	llvmCLI(t, root, "migrate --from 1 --to 2 --write")
	llvmCLI(t, root, "check --locked")
	llvmCLI(t, root, "run")
}

func TestV211BundledSDK(t *testing.T) {
	root, _ := llvmProject(t)
	body := "use std.io\nuse std.fs\nuse std.json\nuse std.allocator\n" + llvmCLI(t, root, "examples --topic vector-ownership")
	writeV26(t, root, "src/main.fy", body)
	llvmCLI(t, root, "lock")
	if !strings.Contains(string(readSourceFixture(t, root, "fairy.lock")), `"version": "2.2.0"`) {
		t.Fatal("unlocked SDK selection")
	}
	llvmCLI(t, root, "check --locked --cache")
	llvmCLI(t, root, "check --locked --cache")
	llvmCLI(t, root, "run")
	writeV26(t, root, "src/main.fy", strings.Replace(body, "move x", "x", 1))
	if c, _, diag := runForTest([]string{"check"}, root); c != ExitSourceDiagnostics || !strings.Contains(diag, "requires move x") {
		t.Fatal(c, diag)
	}
	for _, name := range []string{"file_search", "file_search/language22"} {
		fixture := filepath.Join("../../examples", name)
		lock := string(readSourceFixture(t, fixture, "fairy.lock"))
		llvmCLI(t, fixture, "check --locked")
		if string(readSourceFixture(t, fixture, "fairy.lock")) != lock {
			t.Fatal("changed retained lock")
		}
	}
}

func TestV211Readmes(t *testing.T) {
	matches, err := filepath.Glob("../../README*.md")
	if err != nil || len(matches) < 2 {
		t.Fatal(matches, err)
	}
	sample := llvmCLI(t, t.TempDir(), "examples --topic io")
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), "```fairyc\n"+sample+"```") {
			t.Fatal(path, err)
		}
	}
}

func TestV211RefuseChangingLoopBound(t *testing.T) {
	const original = `module main;
fn i32 main() {
    var usize limit = 3;
    for (var usize i = 0; i < limit; i += 1) { limit = 1; }
    return 0;
}
`
	root := writeWorkspaceSessionFixture(t, original)
	llvmCLI(t, root, "check")
	if code, _, diag := runForTest(strings.Fields("migrate --from 1 --to 2 --write"), root); code == ExitSuccess || !strings.Contains(diag, "manual migration required for loop") {
		t.Fatal(code, diag)
	}
	if _, err := os.Stat(filepath.Join(root, ".fairyc-v1-backup")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if string(readSourceFixture(t, root, "src/main.fy")) != original || !strings.Contains(string(readSourceFixture(t, root, "libs/answer/fairy.toml")), "language/21") {
		t.Fatal("partial migration")
	}
}
