package frontend

import (
	"testing"

	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/syntax"
)

func TestAnalyzeSyntaxLowersDiagnosticFreeInput(t *testing.T) {
	t.Parallel()
	input := []byte("module main;\nfn i32 main() { return 0; }\n")
	result, err := AnalyzeSyntax(source.NewFile("main.fy", input), source.DefaultLimits())
	if err != nil {
		t.Fatalf("AnalyzeSyntax() error = %v", err)
	}
	if result.Tree == nil || !result.Tree.ErrorFree() {
		t.Fatalf("AnalyzeSyntax() tree = %+v, want diagnostic-free tree", result.Tree)
	}
	if result.AST == nil || result.AST.Path != "main" {
		t.Fatalf("AnalyzeSyntax() AST = %+v, want module main", result.AST)
	}
}

func TestAnalyzeSyntaxKeepsDiagnosticTreeWithoutAST(t *testing.T) {
	t.Parallel()
	input := []byte("module main\n")
	result, err := AnalyzeSyntax(source.NewFile("main.fy", input), source.DefaultLimits())
	if err != nil {
		t.Fatalf("AnalyzeSyntax() error = %v", err)
	}
	if result.Tree == nil || len(result.Tree.Diagnostics) == 0 {
		t.Fatalf("AnalyzeSyntax() tree = %+v, want diagnostics", result.Tree)
	}
	if result.AST != nil {
		t.Fatalf("AnalyzeSyntax() AST = %+v, want nil", result.AST)
	}
}

func TestLowerSyntaxRequiresExactSourceCoverage(t *testing.T) {
	t.Parallel()
	input := source.NewFile("main.fy", []byte("module main;\n"))
	t.Run("different bytes", func(t *testing.T) {
		tree := syntax.Parse(input, source.DefaultLimits())
		expected := source.NewFile("main.fy", []byte("module test;\n"))
		if _, err := lowerSyntax(expected, tree); err == nil || err.Error() != "lossless syntax reconstruction failed" {
			t.Fatalf("lowerSyntax() error = %v, want lossless reconstruction failure", err)
		}
	})
	t.Run("missing first token", func(t *testing.T) {
		tree := syntax.Parse(input, source.DefaultLimits())
		tree.Tokens = tree.Tokens[1:]
		if _, err := lowerSyntax(input, tree); err == nil || err.Error() != "lossless syntax reconstruction failed" {
			t.Fatalf("lowerSyntax() error = %v, want lossless reconstruction failure", err)
		}
	})
	t.Run("missing final source byte", func(t *testing.T) {
		tree := syntax.Parse(input, source.DefaultLimits())
		tree.Tokens = tree.Tokens[:len(tree.Tokens)-2]
		if _, err := lowerSyntax(input, tree); err == nil || err.Error() != "lossless syntax reconstruction failed" {
			t.Fatalf("lowerSyntax() error = %v, want lossless reconstruction failure", err)
		}
	})
}
