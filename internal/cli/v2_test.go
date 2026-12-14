package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV2Workflow(t *testing.T) {
	parent := t.TempDir()
	if code, _, err := runForTest([]string{"new", "demo", "--uid", "example.demo", "--template", "v2"}, parent); code != 0 {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "demo")
	for _, cmd := range []string{"lock", "check --locked", "fmt --check --workspace", "test --locked"} {
		if code, _, err := runForTest(strings.Fields(cmd), root); code != 0 {
			t.Fatalf("%s: %d %s", cmd, code, err)
		}
	}
	file := filepath.Join(root, "src", "main.fy")
	sample, err := os.ReadFile("../../examples/name_first/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ src, diagnostic string }{
		{string(sample), ""},
		{strings.Replace(string(sample), "consume(move token)", "consume(token)", 1), "requires move"},
		{strings.Replace(string(sample), "return consume(move token)", "x := consume(move token)\n    return consume(move token)", 1), "E1101"},
		{"module main; fn i32 main() { return 0; }", "language"},
	} {
		if err := os.WriteFile(file, []byte(tc.src), 0600); err != nil {
			t.Fatal(err)
		}
		code, _, diag := runForTest([]string{"check"}, root)
		if (code == 0) != (tc.diagnostic == "") || !strings.Contains(diag, tc.diagnostic) {
			t.Fatalf("expected %q, got %d %s", tc.diagnostic, code, diag)
		}
	}
}

func TestV2Migrate(t *testing.T) {
	parent := t.TempDir()
	if code, _, err := runForTest([]string{"new", "demo", "--uid", "example.demo", "--template", "v1"}, parent); code != 0 {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "demo")
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	original := read("src/main.fy")
	cmd := "migrate --from 1 --to 2 "
	if code, _, err := runForTest(strings.Fields(cmd+"--check"), root); code != ExitFormattingDifference || read("src/main.fy") != original {
		t.Fatalf("preview %d %s", code, err)
	}
	if code, _, err := runForTest(strings.Fields(cmd+"--write"), root); code != 0 {
		t.Fatal(err)
	}
	if read(".fairyc-v1-backup/src/main.fy") != original || !strings.Contains(read("fairy.lock"), "fairyc-language/22") || !strings.Contains(read("src/main.fy"), "export answer() -> i32") {
		t.Fatal("inconsistent migration")
	}
	if code, _, err := runForTest([]string{"test", "--locked"}, root); code != 0 {
		t.Fatal(err)
	}
}

func TestV2LowLevelAndControlFlow(t *testing.T) {
	parent := t.TempDir()
	if code, _, err := runForTest([]string{"new", "demo", "--uid", "example.demo", "--template", "v2"}, parent); code != 0 {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "demo")
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`var x: i32 = 0
    unsafe {
        p := (edit x) as *i32
        *p = 42
    }
    return x`, true},
		{`var x: i32 = 0
    p := edit x as *i32
    *p = 42
    return x`, false},
		{`var x: i32 = 0
    for i in 0..6 {
        x += 7
    }
    return x`, true},
		{`x := 1
    if x == 1 {
        x := 2
        return x
    }
    return x`, false},
	} {
		if err := os.WriteFile(filepath.Join(root, "src", "main.fy"), []byte("main() -> i32 {\n"+tc.body+"\n}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		code, _, diag := runForTest([]string{"check"}, root)
		if (code == 0) != tc.valid {
			t.Fatalf("unexpected result for %s: %d %s", tc.body, code, diag)
		}
	}
}
