// Command language22 creates a standalone language 22 example with its native fixtures.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	if len(os.Args) != 3 || !slices.Contains([]string{"file_search", "sqlite_index", "sqlite_resource"}, os.Args[1]) {
		panic("expected file_search|sqlite_index|sqlite_resource DEST")
	}
	name, dest := os.Args[1], os.Args[2]
	base := filepath.Join("examples", name)
	from := filepath.Join(base, "language22")
	check(os.MkdirAll(filepath.Dir(dest), 0755))
	check(os.Mkdir(dest, 0755))
	copyFile := func(src, key string) error {
		b, e := os.ReadFile(filepath.Join(src, key))
		if e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(dest, key), b, 0644)
	}
	check(filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		key, e := filepath.Rel(from, path)
		if e != nil {
			return e
		}
		if d.Name() == "build" || d.Name() == ".fairyc" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dest, key), 0755)
		}
		return copyFile(from, key)
	}))
	if name == "file_search" {
		check(copyFile(base, "sample.txt"))
	} else {
		check(os.CopyFS(filepath.Join(dest, "native"), os.DirFS(filepath.Join(base, "native"))))
		check(copyFile(base, "fairy.linux.json"))
	}
	fmt.Println(dest)
}
