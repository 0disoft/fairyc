package workspaceloader

import (
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/syntax"
)

// parsePackageSource admits an already-read source to its package's module catalog.
func (budget *limits) parsePackageSource(file SourceFile, absolute string, modulePaths map[string]string, trees map[string]*syntax.Tree) (SourceFile, packagegraph.Module, *LoadError) {
	budget.bytes += int64(len(file.Bytes))
	if budget.bytes > MaxSourceBytes {
		return SourceFile{}, packagegraph.Module{}, &LoadError{Reason: ReasonSourceLimit, Detail: fmt.Sprintf("workspace exceeds %d source bytes", MaxSourceBytes)}
	}
	analysis, err := budget.syntax.analyze(absolute, file.Path, file.Bytes)
	if err != nil {
		return SourceFile{}, packagegraph.Module{}, &LoadError{Reason: ReasonSourceSyntax, Path: file.Path, Cause: err, Detail: err.Error()}
	}
	if analysis.AST == nil || len(analysis.Tree.Diagnostics) != 0 {
		failure := &LoadError{
			Reason: ReasonSourceSyntax, Path: file.Path,
			Detail: fmt.Sprintf("parser diagnostics: %+v", analysis.Tree.Diagnostics),
			Source: slices.Clone(file.Bytes), Diagnostics: slices.Clone(analysis.Tree.Diagnostics),
		}
		if absolute != "" {
			failure.AbsoluteSourcePath = absolute
			failure.RelativeSourcePath = file.Path
		}
		return SourceFile{}, packagegraph.Module{}, failure
	}

	module := analysis.AST
	if trees != nil && module.V2 {
		trees[file.Path] = analysis.Tree
	}
	if previous, duplicate := modulePaths[module.Path]; duplicate {
		return SourceFile{}, packagegraph.Module{}, &LoadError{
			Reason: ReasonDuplicateModule, Path: module.Path,
			Detail: fmt.Sprintf("declared by %q and %q", previous, file.Path),
		}
	}
	modulePaths[module.Path] = file.Path
	imports := make([]string, len(module.Imports))
	for index, imported := range module.Imports {
		imports[index] = imported.Path
	}
	file.Bytes, file.Module = slices.Clone(file.Bytes), module
	return file, packagegraph.Module{Path: module.Path, Imports: imports}, nil
}
