//go:build amd64 && (linux || windows)

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindFairyKeywords(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "api.h", `int unsafe(int);
struct Payload { int fn; };
struct cleanup { int x; };
int edit(int);
int valid_fn(int);
void *create(void);
void *open_file(void);
void close_file(void *);
void *defer(void);
/* @ffi_release(dispose) */
void *resource(void);
void dispose(void *);
`)
	code, src, diag := runForTest([]string{"bind", "api.h"}, root)
	if code != 0 || src != "extern C edit(arg0: i32) -> i32\nextern C valid_fn(arg0: i32) -> i32\n" {
		t.Fatal(code, src, diag)
	}
	for _, name := range []string{"unsafe", "Payload", "cleanup"} {
		if !strings.Contains(diag, "review required for "+name+" (omitted)") {
			t.Fatal(diag)
		}
	}
	writeWorkspaceFile(t, root, "fairy.toml", string(readSourceFixture(t, filepath.Join("..", "..", "examples", "native_backend"), "fairy.toml")))
	writeWorkspaceFile(t, root, "src/main.fy", src+"main() -> i32 { return 0 }\n")
	if code, out, diag := runForTest([]string{"check"}, root); code != 0 {
		t.Fatal(code, out, diag)
	}
	code, out, diag := runForTest([]string{"bind", "api.h", "--suggest-contracts"}, root)
	var report struct {
		Candidates []struct{ Contract struct{ Acquire string } }
	}
	if code != 0 || json.Unmarshal([]byte(out), &report) != nil || len(report.Candidates) != 1 || report.Candidates[0].Contract.Acquire != "open_file" {
		t.Fatal(code, out, diag)
	}
}

func TestBindRejectsReservedContractNames(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "api.h", "void *create(int); void *defer(int); void dispose(void *);")
	const good = `{"schema":"fairyc.handles/v3","resources":[{"type":"Handle","factory":"make_handle","acquire":"create","release":"dispose","output":"owned","consume":"consume","parameters":[{"name":"count","type":"i32"}],"effects":[]}]}`
	args := []string{"bind", "api.h", "--contracts", "plan.json"}
	writeWorkspaceFile(t, root, "plan.json", good)
	if code, out, diag := runForTest(args, root); code != 0 || out == "" {
		t.Fatal(code, out, diag)
	}
	for _, pair := range [][2]string{{"Handle", "fn"}, {"make_handle", "unsafe"}, {"create", "defer"}, {"count", "let"}} {
		writeWorkspaceFile(t, root, "plan.json", strings.Replace(good, pair[0], pair[1], 1))
		if code, out, diag := runForTest(append(args, "--output", "invalid.fy"), root); code == 0 || out != "" || diag == "" {
			t.Fatal(pair, code, out, diag)
		}
		if _, err := os.Stat(filepath.Join(root, "invalid.fy")); !os.IsNotExist(err) {
			t.Fatal(pair, err)
		}
	}
}

func TestBindTagAndFunctionShareName(t *testing.T) {
	const tag = "struct Item { int id; };"
	const fn = "int Item(int);"
	root := t.TempDir()
	writeWorkspaceFile(t, root, "fairy.toml", string(readSourceFixture(t, filepath.Join("..", "..", "examples", "native_backend"), "fairy.toml")))
	for _, pair := range []string{tag + fn, fn + tag} {
		writeWorkspaceFile(t, root, "api.h", "int first(void);"+pair+"int last(void);")
		code, src, diag := runForTest([]string{"bind", "api.h"}, root)
		if code != 0 || src != "extern C first() -> i32\nextern C last() -> i32\n" || diag != "manual FFI review required for Item (omitted)\n" {
			t.Fatal(code, src, diag)
		}
		writeWorkspaceFile(t, root, "src/main.fy", src+"main() -> i32 { return 0 }\n")
		if code, out, diag := runForTest([]string{"check"}, root); code != 0 {
			t.Fatal(code, out, diag)
		}
	}
	writeWorkspaceFile(t, root, "api.h", tag+fn)
	if code, out, diag := runForTest([]string{"bind", "api.h", "--output", "collision.fy"}, root); code == 0 || out != "" || !strings.Contains(diag, "no supported C declarations") {
		t.Fatal(code, out, diag)
	}
	if _, err := os.Stat(filepath.Join(root, "collision.fy")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	// Forward tags, repeated prototypes and unsupported declarations must
	// not suppress the one eligible declaration of each name.
	writeWorkspaceFile(t, root, "api.h", "struct Item;"+fn+fn+"struct Box { int id; }; void Box(void *p);")
	if code, out, diag := runForTest([]string{"bind", "api.h"}, root); code != 0 || strings.Count(out, "extern C Item(") != 1 || !strings.Contains(out, "struct Box {") || !strings.Contains(diag, "Box (omitted)") {
		t.Fatal(code, out, diag)
	}
}
