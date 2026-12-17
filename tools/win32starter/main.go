// Command win32starter creates a standalone project or the compiler's deterministic starter archive.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/0disoft/fairyc/internal/desktopapp"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func main() {
	defer func() {
		if e := recover(); e != nil {
			json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": false, "error": fmt.Sprint(e)})
			os.Exit(1)
		}
	}()
	bundle := flag.Bool("bundle", false, "generate compiler assets from internal/projectscaffold")
	name := flag.String("name", "", "package name")
	uid := flag.String("uid", "", "package UID")
	title := flag.String("title", "My Utility", "window title")
	company := flag.String("company", "", "company")
	icon := flag.String("icon", "", "custom icon")
	dest := ""
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		dest = os.Args[1]
		os.Args = os.Args[1:]
	}
	flag.Parse()
	if flag.NArg() != 0 || (*bundle == (dest != "")) {
		panic("supply destination --name NAME --uid UID or --bundle")
	}
	if *bundle {
		check(os.Chdir("../.."))
		*name = "fairyc-template-name"
		*uid = "example.fairyc-template-uid"
		*title = "FAIRYC_TEMPLATE_TITLE"
	}
	segment := "[a-z][a-z0-9]*(?:-[a-z0-9]+)*"
	if !regexp.MustCompile("^"+segment+"$").MatchString(*name) || regexp.MustCompile("^(con|prn|aux|nul|com[1-9]|lpt[1-9])$").MatchString(*name) || !regexp.MustCompile("^"+segment+"(?:[.]"+segment+")+$").MatchString(*uid) {
		panic("invalid package name or UID")
	}
	parent := filepath.Dir(dest)
	if !*bundle {
		if _, err := os.Lstat(dest); !os.IsNotExist(err) {
			panic("destination already exists or is inaccessible")
		}
	} else {
		parent = ""
	}
	dir, err := os.MkdirTemp(parent, "fairy-starter-")
	check(err)
	defer os.RemoveAll(dir)
	inputs := map[string]string{}
	files := map[string][]byte{}
	load := func(path string) []byte {
		data, err := os.ReadFile(path)
		check(err)
		if filepath.Ext(path) != ".ico" {
			data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		}
		inputs[filepath.ToSlash(path)] = digest(data)
		return data
	}
	for _, base := range []string{"templates/win32_desktop", "modules/win32_jobs", "modules/win32_ui"} {
		check(filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "__pycache__" {
					return fs.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(base, path)
			if err != nil {
				return err
			}
			data := load(path)
			if rel == "README.md" && base != "templates/win32_desktop" {
				return nil
			}
			files[filepath.ToSlash(rel)] = data
			return nil
		}))
	}
	for _, f := range []string{"ime.c", "ime.h"} {
		files["native/"+f] = load("examples/win32_minimal/native/" + f)
	}
	if *icon == "" {
		*icon = "examples/win32_hash/native/app.ico"
	}
	files["native/app.ico"] = load(*icon)
	files["LICENSE"] = load("LICENSE")
	files["fairy.desktop.json"] = []byte("{\"schema\":\"fairyc.desktop-tools/v1\"}\n")
	files["fairy.toml"] = fmt.Appendf(nil, `schema = "fairyc.manifest/v1"
[package]
uid = %q
name = %q
version = "0.1.0"
language = "fairyc-language/21"
source = "src"
`, *uid, *name)
	files["app.toml"] = fmt.Appendf(nil, `[app]
product_name = %q
company_name = %q
description = %q
executable_name = %q
package_name = %q
assembly_name = %q
icon = "native/app.ico"
`, *title, *company, *title+" desktop app", *name+".exe", *name, *uid)
	files["README.md"] = []byte(strings.NewReplacer("@PRODUCT@", *title, "@PACKAGE@", *name).Replace(string(files["README.md"])))
	for path, data := range files {
		path = filepath.Join(dir, path)
		check(os.MkdirAll(filepath.Dir(path), 0755))
		check(os.WriteFile(path, data, 0644))
	}
	root, err := os.OpenRoot(dir)
	check(err)
	err = desktopapp.PrepareResources(root)
	check(root.Close())
	check(err)
	if !*bundle {
		check(os.Rename(dir, dest))
		check(json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": true, "project": dest, "name": *name, "uid": *uid, "guiLaunched": false, "inputInjected": false, "published": false}))
		return
	}
	files["native/app.rc"], err = os.ReadFile(filepath.Join(dir, "native/app.rc"))
	check(err)
	load("tools/win32starter/main.go")
	load("internal/desktopapp/builtin.go")
	replace := strings.NewReplacer(*name, "@@NAME@@", *uid, "@@UID@@", *title, "@@TITLE@@")
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, path := range slices.Sorted(maps.Keys(files)) {
		data := files[path]
		switch path {
		case "app.toml", "fairy.toml", "native/app.rc", "README.md":
			data = []byte(replace.Replace(string(data)))
		}
		header := zip.FileHeader{Name: path, Method: zip.Deflate, ModifiedDate: 33}
		header.SetMode(0644)
		file, err := writer.CreateHeader(&header)
		check(err)
		_, err = file.Write(data)
		check(err)
	}
	check(writer.Close())
	receipt, err := json.MarshalIndent(map[string]any{"version": "0.1.0", "language": "fairyc-language/21", "bundleSha256": digest(buf.Bytes()), "inputs": inputs}, "", "  ")
	check(err)
	const prefix = "internal/projectscaffold/assets/win32"
	check(os.WriteFile(prefix+".zip", buf.Bytes(), 0644))
	check(os.WriteFile(prefix+".inputs.json", append(receipt, '\n'), 0644))
}
