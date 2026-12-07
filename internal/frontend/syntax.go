// Package frontend composes the Stage 0 syntax pipeline behind one compiler-facing boundary.
package frontend

import (
	"errors"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/syntax"
)

// SyntaxResult contains the lossless syntax tree and, for diagnostic-free input, its lowered AST.
type SyntaxResult struct {
	Tree *syntax.Tree
	AST  *ast.Module
}

// AnalyzeSyntax parses one immutable source, verifies lossless reconstruction, and lowers clean syntax.
func AnalyzeSyntax(file source.File, limits source.Limits) (SyntaxResult, error) {
	return lowerSyntax(file, syntax.Parse(file, limits))
}

// AnalyzeFormattingSyntax checks one file without binding its module to a path.
func AnalyzeFormattingSyntax(file source.File, limits source.Limits) (SyntaxResult, error) {
	return lowerSyntax(file, syntax.ParseForFormatting(file, limits))
}

// AnalyzeEditorSyntax produces the same syntax and AST as a fresh parse while
// retaining eligible top-level prefix checkpoints for the next editor version.
func AnalyzeEditorSyntax(file source.File, limits source.Limits, previous *syntax.EditorParseSnapshot) (SyntaxResult, *syntax.EditorParseSnapshot, error) {
	tree, snapshot := syntax.ParseEditor(file, limits, previous)
	result, err := lowerSyntax(file, tree)
	if err != nil {
		snapshot = nil
	}
	return result, snapshot, err
}

func lowerSyntax(file source.File, tree *syntax.Tree) (SyntaxResult, error) {
	if !tree.MatchesSource(file.Bytes) {
		return SyntaxResult{}, errors.New("lossless syntax reconstruction failed")
	}
	result := SyntaxResult{Tree: tree}
	if !tree.ErrorFree() {
		return result, nil
	}
	module, err := ast.Lower(tree)
	if err != nil {
		return SyntaxResult{}, errors.New("lower diagnostic-free syntax tree")
	}
	result.AST = module
	return result, nil
}
