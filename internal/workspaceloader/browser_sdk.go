package workspaceloader

import (
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
)

// SelectBrowserSDK projects the resolved SDK onto the reviewed browser modules.
// Admission of application code belongs to the caller. Never alter the original
// source graph, which is also used for native builds and lock verification.
func SelectBrowserSDK(input semantic.PackageInput, version string) (semantic.PackageInput, error) {
	var sdk hir.PackageID
	for _, f := range input.Files {
		if f.BundledSDK {
			sdk = f.Package
			break
		}
	}
	if sdk == 0 {
		return input, nil
	}
	nameFirst := version == sdkstdlib.NameFirstVersion
	allowed := []string{"std::num"}
	if nameFirst {
		allowed = append(allowed, "std::engine")
		for _, f := range input.Files {
			if !f.BundledSDK && f.ExecutionContracts {
				allowed = append(allowed, "std::bytes", "std::text")
				break
			}
		}
	}
	if !nameFirst {
		if version != sdkstdlib.Version {
			return semantic.PackageInput{}, fmt.Errorf("unsupported wasm32 SDK %s", version)
		}
		allowed = append(allowed, "std::bytes", "std::text")
	}
	var selected semantic.PackageInput
	imports := map[string]bool{}
	for _, f := range input.Files {
		if f.BundledSDK {
			if !slices.Contains(allowed, f.Module.Path) {
				continue
			}
			if f.Module.V2 != nameFirst {
				return semantic.PackageInput{}, fmt.Errorf("wrong SDK language for wasm32 %s", f.Path)
			}
			if f.Path == "std/num.fy" {
				m, err := sdkstdlib.WasmNum(version)
				if err != nil {
					return semantic.PackageInput{}, err
				}
				f.Module = m
			}
			for _, imp := range f.Module.Imports {
				imports[imp.Path] = true
			}
		}
		selected.Files = append(selected.Files, f)
	}
	for _, edge := range input.Imports {
		if edge.FromPackage == sdk && !imports[edge.ImportPath] {
			continue
		}
		if edge.ToPackage == sdk && !slices.Contains(allowed, edge.ImportPath) {
			return semantic.PackageInput{}, &LoadError{Path: edge.ImportPath, Reason: "browser target", Detail: "unsupported wasm32 SDK import " + edge.ImportPath}
		}
		selected.Imports = append(selected.Imports, edge)
	}
	return selected, nil
}
