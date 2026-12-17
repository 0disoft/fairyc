package main

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const project = "examples/lexer_candidate"

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func read(p string) []byte { b, e := os.ReadFile(p); check(e); return b }
func write(p string, b []byte) {
	check(os.MkdirAll(filepath.Dir(p), 0755))
	check(os.WriteFile(p, b, 0644))
}
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func hash(p string) string   { return digest(read(p)) }
func abs(p string) string    { a, e := filepath.Abs(p); check(e); return a }
func rel(p string) string {
	r, e := filepath.Rel(abs("."), abs(p))
	check(e)
	require(filepath.IsLocal(r), "outside repository "+r)
	return filepath.ToSlash(r)
}
func sources(root string) []string {
	var files []string
	check(filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() && strings.HasSuffix(p, ".fy") {
			files = append(files, abs(p))
		}
		return nil
	}))
	return files
}

var leaf = regexp.MustCompile("^[a-z][a-z0-9_]*$")
var tests = regexp.MustCompile(`@test\s+(?:@effects\(([^\n)]+)\)\s+)?fn void (\w+)\(`)
var module = regexp.MustCompile(`^module\s+([\w:]+);`)
var imports = regexp.MustCompile(`(?m)^import\s+([\w:]+)`)
var annotation = regexp.MustCompile(`(?m)^(\s*)@test\b\s*`)

func (w *work) wrapper() []string {
	require(leaf.MatchString(w.module) && len(w.names) > 0, "module and tests required")
	source := project + "/tests/" + w.module + ".fy"
	text := strings.ReplaceAll(string(read(source)), "\r\n", "\n")
	prefix := "module tests::" + w.module + ";"
	require(strings.HasPrefix(text, prefix), "wrong module")
	effects := []string{"filesystem", "console"}
	authored := tests.FindAllStringSubmatch(text, -1)
	var names []string
	for _, m := range authored {
		names = append(names, m[2])
		if slices.Contains(w.names, m[2]) {
			for _, s := range strings.Split(m[1], ",") {
				s = strings.TrimSpace(s)
				if s != "" && !slices.Contains(effects, s) {
					effects = append(effects, s)
				}
			}
		}
	}
	for i, name := range w.names {
		require(leaf.MatchString(name) && slices.Contains(names, name) && !slices.Contains(w.names[:i], name), "unknown or duplicate test "+name)
	}
	mode := "all-authored"
	if w.subset {
		mode = "explicit-subset"
	} else {
		require(len(names) == len(w.names), "select all authored tests")
	}
	w.result["selection"] = obj{"mode": mode, "authoredTests": len(names), "selectedTests": len(w.names)}
	w.result["wrapperEffects"] = effects
	text = annotation.ReplaceAllString(strings.Replace(text, prefix, "module main;", 1), "$1")
	text += "\n@effects(" + strings.Join(effects, ",") + ") fn i32 main(){" + strings.Join(w.names, "();") + "();return 0;}\n"
	main := w.file("main.fy")
	write(main, []byte(text))
	modules := map[string]string{}
	for _, base := range []string{project + "/src", project + "/tests", "internal/sdkstdlib/sources"} {
		for _, p := range sources(base) {
			match := module.FindSubmatch(read(p))
			require(match != nil && modules[string(match[1])] == "", "missing or duplicate module "+p)
			modules[string(match[1])] = p
		}
	}
	modules["main"] = main
	seen := map[string]bool{"main": true}
	queue := []string{"main"}
	for i := 0; i < len(queue); i++ {
		for _, m := range imports.FindAllSubmatch(read(modules[queue[i]]), -1) {
			name := string(m[1])
			if !seen[name] {
				seen[name] = true
				queue = append(queue, name)
			}
		}
	}
	slices.Sort(queue[1:])
	paths := []string{main}
	for _, n := range queue[1:] {
		w.input(modules[n])
		paths = append(paths, modules[n])
	}
	w.input(source)
	for _, name := range []string{"main", "source", "ledger", "native"} {
		w.input("tools/privatecheck/" + name + ".go")
	}
	return paths
}
func (w *work) isolate(paths []string) (string, []obj) {
	manifest := project + "/fairy.toml"
	w.input(manifest)
	data := read(manifest)
	originals := []string{abs(project + "/tests/" + w.module + ".fy")}
	if w.program {
		originals[0] = paths[0]
	}
	for _, p := range paths[1:] {
		if strings.HasPrefix(rel(p), project+"/") {
			originals = append(originals, p)
		}
	}
	h := sha256.New()
	h.Write(data)
	var names []string
	for _, path := range originals {
		n := strings.TrimPrefix(rel(path), project+"/")
		if path == paths[0] {
			n = "src/main.fy"
		} else if w.program && strings.HasPrefix(n, "tests/") {
			n = "src/" + n
		}
		names = append(names, n)
		h.Write([]byte(filepath.FromSlash(n)))
		sha := sha256.Sum256(read(path))
		h.Write(sha[:])
	}
	fp := fmt.Sprintf("%x", h.Sum(nil))
	root := w.file("native-project-" + fp[:20])
	var copies []obj
	put := func(name string, b []byte) {
		p := filepath.Join(root, name)
		write(p, b)
		copies = append(copies, obj{"path": p, "sha256": digest(b)})
	}
	put("fairy.toml", data)
	for i, n := range names {
		put(n, read(originals[i]))
	}
	if !w.program {
		require(!slices.Contains(names, "src/main.fy"), "duplicate main")
		put("src/main.fy", []byte("module main;fn i32 main(){return 0;}\n"))
	}
	require(len(sources(root)) == len(copies)-1, "unexpected isolated files")
	w.run(root, 600, w.tools["compiler"], "check")
	w.result["nativeIsolation"] = obj{"path": root, "localSourceFiles": len(copies) - 2, "inputFingerprint": fp, "copiedInputs": copies}
	return root, copies
}
