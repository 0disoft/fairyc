// Command fairyc-brownie builds private engine inputs from the reviewed
// Brownie Linux SDK source snapshots. It never accepts C or bytecode.
package main

import (
	"crypto/sha256"
	"encoding/json"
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

func main() {
	if len(os.Args) == 7 && os.Args[1] == "--web" {
		if err := web(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 4 && (os.Args[1] == "--native" || os.Args[1] == "--native-o0" || os.Args[1] == "--reference") {
		if err := native(os.Args[2], os.Args[3], os.Args[1][2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: fairyc-brownie --web REVIEW SHA256 ENGINE_SOURCE BROWNIE_WEB OUTPUT_DIR\nfairyc-brownie [--native|--native-o0|--reference] ENGINE_SOURCE OUTPUT_DIR")
		os.Exit(2)
	}
	if err := generate(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func stage(root, tmp string, approved func(string) bool) (string, error) {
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
	if !approved(got) {
		return "", fmt.Errorf("unreviewed Brownie engine snapshot %s", got)
	}
	return got, nil
}

func generate(root, out string) error {
	return generateEngine(root, out, false)
}

func generateEngine(root, out string, approvedWeb bool) error {
	tmp, err := os.MkdirTemp("", "fairyc-engine-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	digest, err := stage(root, tmp, func(sum string) bool {
		if approvedWeb {
			return sum == nativeDigest || sum == migratedDigest
		}
		return reviewedVersion(sum) != ""
	})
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
	input, err = engineInput(input, w.SDKVersion())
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
	engine, err := cbackend.EmitBrownieEngine(r.MIR, hir.QualifiedModulePath(id, ""))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "engine.c"), []byte(engine.Source), 0600); err != nil {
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
		if approvedWeb {
			locations, err := json.Marshal(engine.Locations)
			if err != nil {
				return err
			}
			if err = os.WriteFile(filepath.Join(out, "locations.json"), locations, 0600); err != nil {
				return err
			}
		}
		if err = writeEngineProfile(out, digest, key.String(), engine, approvedWeb); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, "abi5_runtime.c"), []byte(cbackend.ABI5RuntimeSource()), 0600)
	}
	return fmt.Errorf("missing engine SDK instance")
}

// The reviewed snapshots pin std::vec in main only for the native SDK.
// Remove that unused edge in the private graph, never from the staged bytes.
func engineInput(input semantic.PackageInput, version string) (semantic.PackageInput, error) {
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
	return workspaceloader.SelectBrowserSDK(input, version)
}
