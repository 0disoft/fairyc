package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pathFactory = `
export resource DB {
    n: i32
    drop {}
}
export resource Child {
    n: i32
    drop {}
}
@depends_on_path(ok, a)
@depends_on_path(err, b)
export choose(a: view DB, b: view DB, flag: bool) -> result[Child, Child] {
    if (flag) { return .ok(Child { n: a.n }) }
    return .err(Child { n: b.n })
}
export make(n: i32) -> DB { return DB { n: n } }
export read(x: view Child) -> i32 { return x.n }
`
const pathClient = `use api as api
close(x: api.DB) {}
main() -> i32 {
    a: api.DB = api.make(1)
    b: api.DB = api.make(2)
    c: result[api.Child, api.Child] = api.choose(view a, view b, true)
    switch (move c) {
        case .ok(x): {
            close(move b)
            return api.read(view x)
        }
        case .err(y): {
            close(move a)
            return api.read(view y)
        }
    }
    return 0
}
`

func pathWorkspace(t *testing.T) (string, string) {
	t.Helper()
	root := boundaryProject(t, "v3")
	dep := filepath.Join(root, "libs", "api")
	if err := os.MkdirAll(filepath.Join(dep, "src"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "fairy.toml")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, dep, "fairy.toml", strings.ReplaceAll(string(data), "sample", "api"))
	writeWorkspaceFile(t, root, "fairy.toml", string(data)+`
[workspace]
members = ["libs/api"]
[dependencies.api]
path = "libs/api"
version = "0.1.0"
features = []
`)
	writeWorkspaceFile(t, dep, "src/api.fy", pathFactory)
	putBoundary(t, root, pathClient)
	return root, dep
}

func TestV32ResultParents(t *testing.T) {
	root, dep := pathWorkspace(t)
	review := func() string {
		c, out, msg := runForTest([]string{"ownership-diff", "--contracts", "."}, root)
		if c != 0 {
			t.Fatal(msg)
		}
		return out
	}
	before := review()
	for _, r := range []string{`"path":"result.err","parents":[1]`, `"path":"result.ok","parents":[0]`} {
		if !strings.Contains(before, r) {
			t.Fatal(before)
		}
	}
	check := func(src, why string) {
		t.Helper()
		putBoundary(t, root, src)
		c, _, msg := runForTest([]string{"check"}, root)
		if (why == "") != (c == 0) || !strings.Contains(msg, why) {
			t.Fatalf("want %q, got %d %s", why, c, msg)
		}
	}
	for _, src := range []string{pathClient, strings.Replace(pathClient, "c: result[api.Child, api.Child] = api.choose(view a, view b, true)\n    switch (move c)", "switch (api.choose(view a, view b, true))", 1)} {
		check(src, "")
		for _, p := range []string{"a", "b"} {
			check(strings.ReplaceAll(src, "close(move "+p+")", "close(move "+map[string]string{"a": "b", "b": "a"}[p]+")"), "E1110")
		}
	}
	for _, prefix := range []string{"close(move a)", "if (true) {} else {}\n    close(move b)", "for false {}\n    close(move a)"} {
		check(strings.Replace(pathClient, "switch", prefix+"\n    switch", 1), "E1110")
	}
	check(strings.Replace(pathClient, "view b, true", "view a, true", 1), "E1110")
	escape := strings.NewReplacer("close(move a)", "", "close(move b)", "", "switch (move c)", "d := move c\n    switch (move d)").Replace(pathClient)
	check(escape, "cannot escape")
	for _, bad := range []string{"ok, a, a", "ok, flag", "missing, a", "err, a"} {
		writeWorkspaceFile(t, dep, "src/api.fy", strings.Replace(pathFactory, "ok, a", bad, 1))
		check(pathClient, "@depends_on_path")
	}
	writeWorkspaceFile(t, dep, "src/api.fy", strings.Replace(pathFactory, "ok, a", "ok, b", 1))
	check(pathClient, "E1110")
	writeWorkspaceFile(t, dep, "src/api.fy", strings.Replace(pathFactory, "@depends_on_path(ok, a)\n@depends_on_path(err, b)", "@depends_on_path(err, b)\n@depends_on_path(ok, a)", 1))
	check(pathClient, "")
	if review() != before {
		t.Fatal("annotation order changed the public interface")
	}
}

func TestV32NestedFailure(t *testing.T) {
	root, dep := pathWorkspace(t)
	factory := strings.NewReplacer("path(ok, a)", "path(err, ok, a)", "path(err, b)", "path(err, err, b)", "result[Child, Child]", "result[i32, result[Child, Child]]", "return .ok(", "return .err(.ok(", "return .err(", "return .err(.err(", ".n })", ".n }))").Replace(pathFactory)
	writeWorkspaceFile(t, dep, "src/api.fy", factory)
	client := strings.NewReplacer("c: result[api.Child, api.Child]", "r: result[i32, result[api.Child, api.Child]]", "switch (move c)", "switch (move r) {\n case .ok(_): {return 4}\n case .err(c): {\n switch (move c)", "return 0", "}\n }\n return 0").Replace(pathClient)
	putBoundary(t, root, client)
	if c, _, msg := runForTest([]string{"check"}, root); c != 0 {
		t.Fatal(msg)
	}
	putBoundary(t, root, strings.Replace(client, "close(move a)", "close(move b)", 1))
	if c, _, msg := runForTest([]string{"check"}, root); c == 0 || !strings.Contains(msg, "E1110") {
		t.Fatal(msg)
	}
}
