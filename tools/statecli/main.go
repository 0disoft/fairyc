// Command statecli prepares and packages a local-only Windows developer build.
// Neither the bootstrap nor the prepared image is executed by this command.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type obj = map[string]any
type tree = map[string][]byte

const target = "x86_64-windows-msvc"
const image = "build/fairyc-state.exe"
const project = "examples/lexer_candidate/"
const entry = "tools/dev/fairyc-state/main.fy"
const script = "tools/runtimepack/main.go"

var assets = []string{"internal/cstdlib/stage0_contract_state_overlay.h", "internal/cstdlib/stage0_contract_state_overlay.c", "internal/cstdlib/stage0_contract_state_graph.h", "internal/cstdlib/stage0_contract_state_graph.c", "internal/cstdlib/stage0_contract_state_graph_key.c", "internal/contractstatenative/graph_native_c.go", script}
var names = []string{"fairyc-state-graph-runtime.pack", "fairyc-state-graph-frame.pack"}
var profiles = []string{"low", "optimized"}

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
func encode(v any) []byte         { b, e := json.MarshalIndent(v, "", "  "); check(e); return append(b, '\n') }
func hash(b []byte) string        { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func id(b []byte) obj             { return obj{"bytes": len(b), "sha256": hash(b)} }
func info(p string, b []byte) obj { r := id(b); r["path"] = p; return r }
func rows(t tree) []obj {
	a := []obj{}
	for _, p := range slices.Sorted(maps.Keys(t)) {
		a = append(a, info(p, t[p]))
	}
	return a
}
func safe(p string) string {
	require(p != "" && !slices.Contains(strings.Split(filepath.ToSlash(p), "/"), ".."), "missing path or parent traversal")
	p, e := filepath.Abs(p)
	check(e)
	for v := p; ; v = filepath.Dir(v) {
		st, e := os.Lstat(v)
		if !os.IsNotExist(e) {
			check(e)
			require(st.Mode()&os.ModeSymlink == 0 && !reparse(v), "links and reparse points forbidden: "+v)
		}
		if v == filepath.Dir(v) {
			break
		}
	}
	return p
}
func below(root, p string) bool {
	rel, e := filepath.Rel(root, p)
	return e == nil && rel != "." && filepath.IsLocal(rel)
}
func cache(p string) string {
	p = safe(p)
	require(below(safe(".cache"), p), "expected path strictly under .cache")
	return p
}
func fresh(p string) {
	_, e := os.Lstat(safe(p))
	require(os.IsNotExist(e), "output exists or is inaccessible")
}
func read(p string) []byte {
	p = safe(p)
	before, e := os.Stat(p)
	check(e)
	require(before.Mode().IsRegular(), "expected regular input")
	b, e := os.ReadFile(p)
	check(e)
	after, e := os.Stat(safe(p))
	check(e)
	require(os.SameFile(before, after) && before.Size() == int64(len(b)) && after.Size() == before.Size() && before.ModTime() == after.ModTime(), "input changed "+p)
	return b
}
func write(p string, b []byte) {
	safe(p)
	check(os.MkdirAll(filepath.Dir(p), 0755))
	f, e := os.OpenFile(safe(p), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	check(e)
	_, e = f.Write(b)
	closed := f.Close()
	check(e)
	check(closed)
}
func walk(root string) tree {
	t := tree{}
	check(filepath.WalkDir(safe(filepath.Join(root, "src")), func(p string, d fs.DirEntry, e error) error {
		check(e)
		safe(p)
		if !d.IsDir() {
			rel, e := filepath.Rel(safe(root), p)
			check(e)
			t[filepath.ToSlash(rel)] = read(p)
		}
		return nil
	}))
	return t
}
func inventory() tree {
	t := tree{}
	for n, b := range walk(project) {
		t[project+n] = b
	}
	require(len(t) > 0, "missing src tree")
	for _, n := range append(slices.Clone(assets), project+"fairy.toml", entry) {
		t[n] = read(n)
	}
	var m obj
	check(toml.Unmarshal(t[project+"fairy.toml"], &m))
	require(len(m) == 2 && m["schema"] == "fairyc.manifest/v1" && m["package"].(obj)["source"] == "src", "expected standalone source manifest")
	return t
}
func packs(t tree) tree {
	dir, e := os.MkdirTemp("", "state-packs-")
	check(e)
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "main.go")
	write(path, t[script])
	out := tree{}
	for i, k := range []string{"runtime", "frame"} {
		p := filepath.Join(dir, names[i])
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		cmd := exec.CommandContext(ctx, "go", "run", path, "--root", safe("."), "--kind", k, "--output", p)
		b, e := cmd.CombinedOutput()
		cancel()
		if e != nil {
			panic(fmt.Errorf("%s pack: %w %s", k, e, b))
		}
		out["build/"+names[i]] = read(p)
	}
	return out
}

type snapshot struct {
	workspace, bootstrap  string
	compiler              []byte
	inputs, files, packed tree
	manifest              obj
}

func capture(workspace, bootstrap string) *snapshot {
	s := &snapshot{workspace: workspace, bootstrap: bootstrap, compiler: read(bootstrap), inputs: inventory(), files: tree{}}
	s.packed = packs(s.inputs)
	var copied, packRows, commands []obj
	add := func(src, dst string) {
		b := s.inputs[src]
		s.files[dst] = b
		row := id(b)
		row["source"] = src
		row["destination"] = dst
		copied = append(copied, row)
	}
	add(project+"fairy.toml", "fairy.toml")
	for _, n := range slices.Sorted(maps.Keys(s.inputs)) {
		if strings.HasPrefix(n, project+"src/") && n != project+"src/main.fy" {
			add(n, strings.TrimPrefix(n, project))
		}
	}
	add(entry, "src/main.fy")
	for _, name := range names {
		p := "build/" + name
		packRows = append(packRows, info(p, s.packed[p]))
	}
	for _, profile := range profiles {
		commands = append(commands, obj{"profile": profile, "cwd": workspace, "executed": false, "argv": argv(bootstrap, profile)})
	}
	s.manifest = obj{
		"schema": "fairyc.prepared-state-cli/v1", "status": "prepared-not-built", "repository": safe("."), "workspace": workspace, "target": target,
		"profiles": profiles, "profilesAreAlternatives": true, "entrySource": entry, "entryDestination": "src/main.fy", "sourceRewrites": false, "lockCopied": false,
		"stdlib":   obj{"selection": "bootstrap embedded SDK; no manifest/source overlay", "nativeBuildVerified": false},
		"snapshot": "Exact bytes read, copied and reread unchanged during preparation; not a commit claim",
		"inputs":   rows(s.inputs), "copiedFiles": copied, "packs": packRows, "bootstrap": info(bootstrap, s.compiler), "buildCommands": commands,
		"buildPolicy": "Choose one profile. No --locked on this fresh lock-free workspace. Native integration is separate.",
	}
	return s
}
func argv(exe, profile string) []string {
	return []string{exe, "experimental", "build-workspace", "--target", target, "--profile", profile, "--output", image}
}
func (s *snapshot) validate() {
	require(reflect.DeepEqual(s.inputs, inventory()) && bytes.Equal(read(s.bootstrap), s.compiler), "authored source or bootstrap changed")
	files := walk(s.workspace)
	files["fairy.toml"] = read(filepath.Join(s.workspace, "fairy.toml"))
	require(reflect.DeepEqual(files, s.files), "workspace copies changed")
	for p, b := range s.packed {
		require(bytes.Equal(read(filepath.Join(s.workspace, p)), b), "pack changed "+p)
	}
}
func prepare(output, bootstrap string) string {
	workspace := cache(output)
	fresh(workspace)
	s := capture(workspace, safe(bootstrap))
	check(os.MkdirAll(filepath.Dir(workspace), 0755))
	check(os.Mkdir(safe(workspace), 0755))
	for _, t := range []tree{s.files, s.packed} {
		for p, b := range t {
			write(filepath.Join(workspace, p), b)
		}
	}
	s.validate()
	path := filepath.Join(workspace, "prepare-manifest.json")
	write(path, encode(s.manifest))
	return path
}
func main() {
	bootstrap := flag.String("bootstrap", "", "compiler path")
	workspace := flag.String("workspace", "", "prepared project")
	record := flag.String("build-record", "", "successful build record")
	output := flag.String("output", "", "new workspace or archive")
	flag.Parse()
	require(flag.NArg() == 0, "unexpected arguments")
	if *workspace == "" {
		require(*record == "" && *bootstrap != "", "expected --bootstrap")
		fmt.Println(prepare(*output, *bootstrap))
		return
	}
	require(*bootstrap == "" && *record != "", "expected --build-record")
	bundle(*workspace, *record, *output)
	fmt.Println(*output)
}
