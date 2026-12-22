package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
)

func TestRejectUnreviewedEngine(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"fairy.toml", "src/main.fy"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("unreviewed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := generate(root, out); err == nil || !strings.Contains(err.Error(), "unreviewed Brownie engine snapshot") {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(out); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestReviewedSDKProjection(t *testing.T) {
	main := &ast.Module{Path: "main", Imports: []ast.Import{{Path: "std::vec", Alias: "vec"}, {Path: "std::num", Alias: "num"}}}
	input := semantic.PackageInput{
		Files: []semantic.File{
			{Path: "main.fy", Package: 1, Module: main},
			{Path: "std/num.fy", Package: 2, BundledSDK: true, Module: &ast.Module{Path: "std::num"}},
			{Path: "std/vec.fy", Package: 2, BundledSDK: true, Module: &ast.Module{Path: "std::vec"}},
		},
		Imports: []semantic.PackageImport{{FromPackage: 1, ToPackage: 2, ImportPath: "std::vec"}, {FromPackage: 1, ToPackage: 2, ImportPath: "std::num"}},
	}
	got, err := engineInput(input, sdkstdlib.Version)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 2 || len(got.Files[0].Module.Imports) != 1 || len(got.Imports) != 1 || got.Imports[0].ImportPath != "std::num" || len(got.Files[1].Module.Functions) == 0 {
		t.Fatal(got)
	}
	if len(main.Imports) != 2 || main.TargetID != "" || input.Imports[0].ImportPath != "std::vec" {
		t.Fatal("mutated native input")
	}
	input.Files = append(input.Files, semantic.File{Path: "other.fy", Package: 1, Module: &ast.Module{Imports: main.Imports}})
	if _, err := engineInput(input, sdkstdlib.Version); err == nil || !strings.Contains(err.Error(), "std::vec") {
		t.Fatal(err)
	}
}

func TestReviewedLinkProfile(t *testing.T) {
	for digest, version := range map[string]string{
		"3a1b80856915f5641a492492c843483a49a17237b4184ccfae420fffcf056f33": "3.27.0",
		"38975a95985b379b489edbe7e68e4c362192150d861417d70e348af1a00e93e8": "3.27.0",
		"8cccdf55bd562df7d41eabcc0d9bd8b06e8986cdb30af1c13c1e550fec1b5ed1": "3.30.0",
	} {
		if reviewedVersion(digest) != version || reviewedVersion(digest+"0") != "" || reviewedVersion(digest[:63]) != "" {
			t.Fatal(digest)
		}
	}
	out := t.TempDir()
	if err := writeProfile(out, "8cccdf55bd562df7d41eabcc0d9bd8b06e8986cdb30af1c13c1e550fec1b5ed1", "test", cbackend.BrownieEngine{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "engine-profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Sources []string
		Inputs  map[string]string
	}
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Sources, []string{"host.c", "abi5_runtime.c", "stage0_text_view.c"}) || len(p.Inputs) != 4 {
		t.Fatal(p)
	}
	for name, path := range map[string]string{"host.c": "../../../examples/brownie_engine/host.c", "stage0_text_view.c": "../../../internal/cstdlib/stage0_text_view.c", "abi5_runtime.c": ""} {
		b := []byte(cbackend.ABI5RuntimeSource())
		if path != "" {
			b, err = os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
		}
		if fmt.Sprintf("%x", sha256.Sum256(b)) != p.Inputs[name] {
			t.Fatal("review host input", name)
		}
	}
}

func TestNativeProfileIsSeparate(t *testing.T) {
	if reviewedVersion(nativeDigest) != "" {
		t.Fatal("native digest admitted for Wasm")
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fairy.toml"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"native", "reference"} {
		dir := filepath.Join(root, profile)
		if err := native(root, dir, profile); err == nil || !strings.Contains(err.Error(), "unreviewed") {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("published rejected input")
		}
	}
	for _, private := range []string{"fy_fn_", "fy_b_", "fy_struct", "__typeof__", "engine_instruction", "engine_function"} {
		if strings.Contains(string(nativeHeader), private) {
			t.Fatal(private)
		}
	}
	if !strings.HasSuffix(cbackend.ABI5RuntimeSource(), "uint32_t bc5_width(void) { return 1; }\n") ||
		strings.Contains(cbackend.ABI5CellRuntimeSource(), "bc5_width") {
		t.Fatal("lane dispatch belongs to the host on Linux only")
	}
}
