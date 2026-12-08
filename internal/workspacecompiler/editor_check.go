package workspacecompiler

import (
	"context"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

type editorModuleKey struct {
	pkg  hir.PackageID
	path string
}

// CheckEditorModuleContext checks an ordinary module with no importing modules,
// together with its dependencies. The caller proves that the edit was within
// a body and that the rest of the previously checked workspace is unchanged.
// A false result asks the caller to use the normal whole-workspace pipeline.
func (prepared PreparedWorkspace) CheckEditorModuleContext(ctx context.Context, pkg hir.PackageID, source string) (compiler.Result, bool, error) {
	input := prepared.input
	owners, err := prepared.workspace.SDKStorageOwners()
	if err != nil || classifySource(input, len(owners) != 0) != sourceOrdinary {
		return compiler.Result{}, false, err
	}
	files := make(map[editorModuleKey]semantic.File, len(input.Files))
	var edited editorModuleKey
	for _, file := range input.Files {
		key := editorModuleKey{file.Package, file.Module.Path}
		files[key] = file
		if file.Package == pkg && file.Path == source {
			edited = key
		}
	}
	if edited.path == "" {
		return compiler.Result{}, false, nil
	}
	imports := make(map[editorModuleKey]semantic.PackageImport, len(input.Imports))
	for _, item := range input.Imports {
		if (editorModuleKey{item.ToPackage, item.ImportPath}) == edited {
			return compiler.Result{}, false, nil
		}
		imports[editorModuleKey{item.FromPackage, item.ImportPath}] = item
	}
	visiting := []editorModuleKey{edited}
	included := map[editorModuleKey]bool{edited: true}
	bindings := make(map[editorModuleKey]bool)
	var subset semantic.PackageInput
	for len(visiting) != 0 {
		if err := ctx.Err(); err != nil {
			return compiler.Result{}, false, err
		}
		key := visiting[len(visiting)-1]
		visiting = visiting[:len(visiting)-1]
		file, found := files[key]
		if !found {
			return compiler.Result{}, false, nil
		}
		subset.Files = append(subset.Files, file)
		for _, item := range file.Module.Imports {
			from := editorModuleKey{file.Package, item.Path}
			binding, found := imports[from]
			if !found {
				return compiler.Result{}, false, nil
			}
			if !bindings[from] {
				subset.Imports = append(subset.Imports, binding)
				bindings[from] = true
			}
			to := editorModuleKey{binding.ToPackage, binding.ImportPath}
			if !included[to] {
				included[to] = true
				visiting = append(visiting, to)
			}
		}
	}
	if len(subset.Files) == len(input.Files) {
		return compiler.Result{}, false, nil
	}
	result, err := compiler.CheckPackagesContext(ctx, subset)
	return result, result.Verified && err == nil, err
}
