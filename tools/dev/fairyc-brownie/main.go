// Command fairyc-brownie builds private engine inputs from the reviewed
// Brownie 3.27 Linux SDK source snapshot. It never accepts C or bytecode.
package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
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
		// This unused native import only pins the Linux SDK module set.
		if name == "src/main.fy" {
			data = []byte(strings.Replace(string(data), "import std::vec as vec;\n", "", 1))
		}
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
	for i := range input.Files {
		f := &input.Files[i]
		if f.BundledSDK && f.Path == "std/num.fy" {
			// Every wasm32 usize fits i64. The SDK 2.0 LP64 guard itself is
			// unrepresentable on ILP32. Specialize only the private SDK copy.
			b, err := sdkstdlib.ReadSource(sdkstdlib.Version, f.Path)
			if err != nil {
				return err
			}
			const guard = "    if (value > 9223372036854775807) {\n        return .err(.OutOfRange);\n    }\n"
			if strings.Count(string(b), guard) != 1 {
				return fmt.Errorf("unexpected SDK usize conversion")
			}
			s := strings.Replace(string(b), guard, "", 1)
			a, err := frontend.AnalyzeSyntax(source.NewFile(f.Path, []byte(s)), source.DefaultLimits())
			if err != nil {
				return err
			}
			if a.AST == nil {
				return fmt.Errorf("invalid wasm32 SDK conversion")
			}
			f.Module = a.AST
		}
		f.Module.TargetID = string(target.Wasm32Emscripten)
	}
	r, err := compiler.CheckPackages(input)
	if err != nil {
		return err
	}
	if !r.Verified {
		return fmt.Errorf("engine verification failed: %v %v", r.Semantic.Diagnostics, r.Semantic.Unsupported)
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
	return os.WriteFile(filepath.Join(out, "abi5_runtime.c"), []byte(cbackend.ABI5RuntimeSource()), 0600)
}
