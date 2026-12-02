package cli

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/syntax"
)

func TestWindowsFairyParserRecoversAfterUnsafeDeclaration(t *testing.T) {
	var program strings.Builder
	program.WriteString("fn i32 main() {\n")
	for _, decl := range []string{
		"unsafe struct Bad { i32 value; }",
		"pub unsafe const i32 bad = 1;",
		"unsafe enum Bad { A; }",
		"unsafe resource Bad { cleanup {} }",
	} {
		input := "module main; " + decl + " pub fn i32 kept() { return 42; }"
		parsed, err := frontend.AnalyzeSyntax(source.NewFile("main.fy", []byte(input)), source.DefaultLimits())
		if err != nil || parsed.Tree == nil || len(parsed.Tree.Diagnostics) != 1 || parsed.AST != nil {
			t.Fatalf("expected one syntax diagnostic and no AST for %q: %v", decl, err)
		}
		root, _ := parsed.Tree.Node(parsed.Tree.Root)
		last, ok := parsed.Tree.Node(root.Children[len(root.Children)-1])
		if !ok || last.Kind != syntax.KindFunction || last.Text != "kept" || last.Span.EndByte != len(input) {
			t.Fatalf("missing recovered function after %q: %+v", decl, last)
		}
		fmt.Fprintf(&program, `{
			let i32 result = switch(make(b%s)) {
				case .ok(parsed): {
					assert(syntax::problem_count(ref parsed) == 1);
					let usize count = syntax::declaration_count(ref parsed);
					assert(count >= 2);
					let syntax::Declaration kept = syntax::declaration_at(ref parsed,count-1);
					assert(kept.kind == 3 && kept.public && kept.name_start == %d && kept.name_end == %d && kept.end == %d);
					0
				}
				case .err(_): { 1 }
			};
			assert(result == 0);
		}
`, strconv.Quote(input), last.NameSpan.StartByte, last.NameSpan.EndByte, last.Span.EndByte)
	}
	program.WriteString("return 0; }")
	runParserProbe(t, program.String())
}
