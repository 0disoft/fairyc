// Command fairyc-brownie builds private engine inputs from the reviewed
// Brownie 3.27 Linux SDK source snapshot. It never accepts C or bytecode.
package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const reviewed = "3a1b80856915f5641a492492c843483a49a17237b4184ccfae420fffcf056f33"
const lineBoundEngine = "38975a95985b379b489edbe7e68e4c362192150d861417d70e348af1a00e93e8"

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: fairyc-brownie ENGINE_SOURCE OUTPUT_DIR")
		os.Exit(2)
	}
	if err := generate(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func stage(root, tmp string) (string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "src"))
	if err != nil {
		return "", err
	}
	names := []string{"fairy.toml"}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".fy") {
			names = append(names, "src/"+entry.Name())
		}
	}
	if err := os.Mkdir(filepath.Join(tmp, "src"), 0700); err != nil {
		return "", err
	}
	h := sha256.New()
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%x  %s\n", sha256.Sum256(data), name)
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
			return "", err
		}
	}
	got := fmt.Sprintf("%x", h.Sum(nil))
	if got != reviewed && got != lineBoundEngine {
		return "", fmt.Errorf("unreviewed Brownie engine snapshot %s", got)
	}
	return got, nil
}

func generate(root, out string) error {
	tmp, err := os.MkdirTemp("", "fairyc-engine-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	digest, err := stage(root, tmp)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "engine.sha256"), []byte(digest+"\n"), 0600); err != nil {
		return err
	}
	w, err := workspaceloader.Load(tmp)
	if err != nil {
		return err
	}
	input, err := w.SemanticInput()
	if err != nil {
		return err
	}
	input, err = engineInput(input)
	if err != nil {
		return err
	}
	r, err := compiler.CheckPackages(input)
	if err != nil {
		return err
	}
	if !r.Verified {
		return fmt.Errorf("engine verification failed (std::vec is unavailable in this wasm32 profile): %v %v", r.Semantic.Diagnostics, r.Semantic.Unsupported)
	}
	id, err := w.RootPackageID()
	if err != nil {
		return err
	}
	src, err := cbackend.EmitBrownieEngine(r.MIR, hir.QualifiedModulePath(id, ""))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "engine.c"), []byte(src), 0600); err != nil {
		return err
	}
	packages, err := w.SemanticPackages()
	if err != nil {
		return err
	}
	for _, pkg := range packages {
		if pkg.Path != sdkstdlib.PackagePath {
			continue
		}
		key, err := sdkstdlib.CompilationInstance(pkg.Instance, pkg.Version, target.Wasm32Emscripten)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(out, "sdk.instance"), []byte(key.String()+"\n"), 0600); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, "abi5_runtime.c"), []byte(cbackend.ABI5RuntimeSource()), 0600)
	}
	return fmt.Errorf("missing engine SDK instance")
}

// Both reviewed snapshots pin std::vec in main only for the native SDK.
// Remove that unused edge in the private graph, never from the staged bytes.
func engineInput(input semantic.PackageInput) (semantic.PackageInput, error) {
	input.Files = slices.Clone(input.Files)
	var root hir.PackageID
	for i, f := range input.Files {
		m := *f.Module
		m.TargetID = string(target.Wasm32Emscripten)
		for _, imp := range m.Imports {
			if imp.Path != "std::vec" {
				continue
			}
			if f.BundledSDK || f.Path != "main.fy" || imp.Alias != "vec" || root != 0 {
				return semantic.PackageInput{}, fmt.Errorf("%s requires unsupported wasm32 SDK import std::vec", f.Path)
			}
			root = f.Package
			m.Imports = slices.DeleteFunc(slices.Clone(m.Imports), func(v ast.Import) bool { return v.Path == "std::vec" })
		}
		input.Files[i].Module = &m
	}
	if root == 0 {
		return semantic.PackageInput{}, fmt.Errorf("missing reviewed main.fy std::vec pin")
	}
	input.Imports = slices.DeleteFunc(slices.Clone(input.Imports), func(v semantic.PackageImport) bool { return v.FromPackage == root && v.ImportPath == "std::vec" })
	return workspaceloader.SelectBrowserSDK(input, sdkstdlib.Version)
}
