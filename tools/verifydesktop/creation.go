package main

import (
	"bytes"
	"crypto/sha256"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

type cliCommand func(dir, exe, path string, code int, args ...string) []byte

func snapshot(root string) map[string][32]byte {
	m := map[string][32]byte{}
	check(filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return e
		}
		name, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		m[name] = sha256.Sum256(read(path))
		return nil
	}))
	return m
}
func verifyCreation(command cliCommand, parent, binary, project string) {
	isolated := func(code int, args ...string) []byte { return command(parent, binary, "", code, args...) }
	create := []string{"new", "my-tool", "--uid", "example.my-tool", "--template", "win32"}
	require(string(isolated(0, create...)) == "created Fairy C package \"my-tool\" at my-tool\n", "creation output")
	_, err := os.Stat(filepath.Join(project, "fairy.lock"))
	require(os.IsNotExist(err), "fabricated lock")
	files := snapshot(project)
	for name := range files {
		require(filepath.Ext(name) != ".py", "unexpected interpreter script")
	}
	require(len(read(filepath.Join(project, "verify.go"))) > 0, "missing verifier")
	isolated(7, create...)
	require(maps.Equal(snapshot(project), files), "duplicate creation changed files")
	for _, a := range [][]string{
		{"bad", "--uid", "example.bad", "--template", "unknown"}, {"bad", "--template", "win32"}, {"bad", "--uid", "example.bad", "--template"}, {"bad", "--uid", "example.bad", "--uid", "example.other"}, {"bad", "--uid", "example.bad", "--template", ""}, {"../escape", "--uid", "example.bad", "--template", "win32"}, {"con", "--uid", "example.bad", "--template", "win32"}, {"bad", "--uid", "invalid", "--template", "win32"}, {strings.Repeat("a", 128), "--uid", "example.bad", "--template", "win32"},
	} {
		isolated(2, append([]string{"new"}, a...)...)
	}
	entries, e := os.ReadDir(parent)
	check(e)
	require(len(entries) == 2, "unexpected output from invalid creation")
	require(bytes.Contains(isolated(0, "new", "--help"), []byte("--template <console|win32>")), "missing help")
	dirs := []string{filepath.Join(parent, "default"), filepath.Join(parent, "explicit")}
	for i, d := range dirs {
		check(os.Mkdir(d, 0700))
		args := []string{"new", "basic", "--uid", "example.basic"}
		if i == 1 {
			args = append(args, "--template", "console")
		}
		command(d, binary, "", 0, args...)
	}
	basic := filepath.Join(dirs[0], "basic")
	require(maps.Equal(snapshot(basic), snapshot(filepath.Join(dirs[1], "basic"))), "console starter changed")
	command(basic, binary, os.Getenv("PATH"), 0, "check")
	command(basic, binary, os.Getenv("PATH"), 0, "lock")
	command(basic, binary, os.Getenv("PATH"), 0, "test", "--locked")
}
