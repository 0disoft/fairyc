package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/ast"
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
	got, err := engineInput(input)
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
	if _, err := engineInput(input); err == nil || !strings.Contains(err.Error(), "std::vec") {
		t.Fatal(err)
	}
}
