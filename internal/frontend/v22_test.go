package frontend

import (
	"bytes"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

func TestV22ValueTemplates(t *testing.T) {
	src := `struct Buffer[T, const N: usize] {
    data: [N]T
}
main() {
    b: Buffer[i32, 2] = Buffer[i32, 2] { data: [1, 2] }
    when target.has(sse2) {
        assert(b.data[0] == 1)
    }
}
`
	analyze := func(text string) bool {
		input := []byte(text)
		r, _, err := AnalyzeEditorSyntax(source.NewFile("main.fy", input), source.DefaultLimits(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if data, ok := r.Tree.Reconstruct(); !ok || !bytes.Equal(data, input) {
			t.Fatal("lost bytes")
		}
		if r.AST == nil {
			return false
		}
		if len(r.AST.Structs) != 1 || len(r.AST.Structs[0].TypeParameters) != 0 {
			t.Fatal("expected one concrete type")
		}
		return true
	}
	if !analyze(src) {
		t.Fatal("valid template rejected")
	}
	for _, bad := range []string{"i32, 0", "i32, 4097", "i32", "i32, bool", "i32, 2, 3", "2, 2"} {
		if analyze(strings.ReplaceAll(src, "i32, 2", bad)) {
			t.Errorf("accepted %s", bad)
		}
	}
	if analyze(strings.Replace(src, "sse2", "sse_typo", 1)) {
		t.Error("accepted unknown feature")
	}
}

func TestV22RetargetSameTree(t *testing.T) {
	input := []byte(`main() -> i32 {
    when target.os == linux {
        when target.has(rv64gc) {
            return 64
        } else {
            return 42
        }
    } else {
        return 1
    }
}
`)
	r, _, err := AnalyzeEditorSyntax(source.NewFile("main.fy", input), source.DefaultLimits(), nil)
	if err != nil || r.AST == nil {
		t.Fatalf("parse %v %v", err, r.Tree.Diagnostics)
	}
	for _, tc := range []struct {
		id   target.ID
		want string
	}{
		{"riscv64-linux-gnu", "64"}, {"x86_64-linux-gnu", "42"}, {"x86_64-windows-msvc", "1"}, {"riscv64-linux-gnu", "64"},
	} {
		spec, ok := target.Lookup(tc.id)
		if !ok {
			t.Fatal(tc.id)
		}
		m, err := ast.LowerForTarget(r.Tree, spec)
		if err != nil {
			t.Fatal(err)
		}
		stmts := m.Functions[0].Body.Statements
		if len(stmts) != 1 || stmts[0].Expression.Text != tc.want {
			t.Errorf("%s: %+v", tc.id, stmts)
		}
	}
}
