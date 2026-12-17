package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func reject(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected rejection")
		}
	}()
	f()
}

const workspace = ".cache/fresh/workspace"
const compiler = "compiler with spaces.exe"

func setup(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for _, p := range append(slices.Clone(assets), project+"src/module_state_graph_native_asset_pin.fy", project+"src/module_state_graph_frame_pin.fy") {
		b, e := os.ReadFile(filepath.Join("../..", p))
		check(e)
		write(filepath.Join(root, p), b)
	}
	t.Chdir(root)
	for p, v := range map[string]string{"LICENSE": "sample", compiler: "never executed", project + "fairy.toml": "schema='fairyc.manifest/v1'\n[package]\nsource='src'\n", project + "src/main.fy": "module old;\r\n", project + "src/nested/owner.fy": "module owner;\r\n", project + "fairy.lock": "never copied", entry: "module main;\r\n"} {
		write(p, []byte(v))
	}
}
func peFixture() []byte {
	b := make([]byte, 1024)
	copy(b, "MZ")
	copy(b[128:], "PE")
	for at, n := range map[int]uint16{132: 0x8664, 134: 1, 148: 240, 150: 0x22, 152: 0x20b, 220: 3} {
		binary.LittleEndian.PutUint16(b[at:], n)
	}
	for at, n := range map[int]uint32{60: 128, 168: 4096, 184: 4096, 188: 512, 208: 8192, 212: 512, 260: 16, 400: 1, 404: 4096, 408: 512, 412: 512, 428: 0x60000020} {
		binary.LittleEndian.PutUint32(b[at:], n)
	}
	binary.LittleEndian.PutUint64(b[176:], 0x140000000)
	copy(b[392:], ".text")
	b[512] = 0xc3
	return b
}
func TestPE(t *testing.T) {
	b := peFixture()
	validatePE(b)
	reject(t, func() { validatePE([]byte("not PE")) })
	for offset, value := range map[int]uint32{60: 99999, 132: 0x1014c, 152: 0x10b, 150: 0x20b2002, 220: 2, 412: 99999, 168: 0x4000, 208: 4096, 260: 30} {
		bad := bytes.Clone(b)
		binary.LittleEndian.PutUint32(bad[offset:], value)
		reject(t, func() { validatePE(bad) })
	}
}
func TestLocalPackage(t *testing.T) {
	setup(t)
	m := parse(read(prepare(workspace, compiler)))
	require(m["status"] == "prepared-not-built" && m["sourceRewrites"] == false && m["lockCopied"] == false, "manifest")
	if _, e := os.Stat(workspace + "/fairy.lock"); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	require(bytes.Equal(read(entry), read(workspace+"/src/main.fy")), "entry")
	require(bytes.Equal(read(project+"src/nested/owner.fy"), read(workspace+"/src/nested/owner.fy")), "CRLF")
	reject(t, func() { prepare(workspace, compiler) })
	b := peFixture()
	write(workspace+"/"+image, b)
	record := obj{"cwd": safe(workspace), "argv": argv(safe(compiler), "low"), "profile": "low", "output": image, "exit": 0, "stdout": "LOCAL ONLY", "stderr": "", "image": id(b)}
	write("record.json", encode(record))
	for _, p := range []string{".cache/a.zip", ".cache/b.zip"} {
		bundle(workspace, "record.json", p)
	}
	first := read(".cache/a.zip")
	require(bytes.Equal(first, read(".cache/b.zip")), "nondeterministic package")
	reject(t, func() { bundle(workspace, "record.json", ".cache/a.zip") })
	z, e := zip.NewReader(bytes.NewReader(first), int64(len(first)))
	check(e)
	files := tree{}
	prev := ""
	for _, f := range z.File {
		require(f.Name > prev && f.Mode().Perm() == 0644 && f.Method == zip.Store && f.ModifiedDate == 33, "ZIP properties")
		prev = f.Name
		r, e := f.Open()
		check(e)
		files[f.Name], e = io.ReadAll(r)
		check(e)
		check(r.Close())
	}
	require(len(files) == 7 && bytes.Equal(files["fairyc-state.exe"], b) && bytes.Equal(files["LICENSE"], read("LICENSE")) && bytes.Equal(files["README.md"], guide), "ZIP members")
	for _, k := range names {
		require(bytes.Equal(files[k], read(workspace+"/build/"+k)), "pack bytes")
	}
	meta := files["metadata.json"]
	require(!bytes.Contains(meta, []byte("LOCAL ONLY")) && !bytes.Contains(meta, []byte(compiler)) && parse(meta)["profile"] == "low", "local metadata leak")
	var sums strings.Builder
	for _, n := range slices.Sorted(maps.Keys(files)) {
		if n != "SHA256SUMS" {
			fmt.Fprintf(&sums, "%s  %s\n", hash(files[n]), n)
		}
	}
	require(string(files["SHA256SUMS"]) == sums.String(), "checksums")
	s := capture(safe(workspace), safe(compiler))
	for _, k := range strings.Fields("schema workspace repository target status sourceRewrites lockCopied entrySource entryDestination profiles profilesAreAlternatives stdlib inputs copiedFiles packs bootstrap buildCommands") {
		bad := maps.Clone(m)
		bad[k] = "invalid"
		reject(t, func() { s.payload(bad, record, b) })
	}
	for k, v := range (obj{"cwd": ".", "argv": argv("other", "low"), "profile": "optimized", "output": "other", "exit": false, "stderr": "warning", "stdout": nil, "image": id(nil)}) {
		bad := maps.Clone(record)
		bad[k] = v
		reject(t, func() { s.payload(m, bad, b) })
	}
	bad := maps.Clone(record)
	bad["argv"] = argv("other", "low")
	changed := parse(encode(m))
	changed["buildCommands"].([]any)[0].(obj)["argv"] = bad["argv"]
	reject(t, func() { s.payload(changed, bad, b) })
	record["profile"] = "optimized"
	record["argv"] = argv(safe(compiler), "optimized")
	require(parse(s.payload(m, record, b)["metadata.json"])["profile"] == "optimized", "optimized profile")
	for _, p := range []string{compiler, entry, script, project + "src/main.fy", workspace + "/src/main.fy", workspace + "/build/" + names[0], workspace + "/build/" + names[1]} {
		orig := read(p)
		check(os.WriteFile(p, []byte("modified"), 0644))
		reject(t, s.validate)
		check(os.WriteFile(p, orig, 0644))
	}
	for _, p := range []string{project + "src/x", workspace + "/src/extra"} {
		write(p, nil)
		reject(t, s.validate)
		check(os.Remove(p))
	}
	check(os.Remove(project + "src/main.fy"))
	reject(t, s.validate)
}
func TestIsolation(t *testing.T) {
	setup(t)
	for _, p := range []string{".cache", ".cache/../file", "file", entry, ".cache/a/../b"} {
		reject(t, func() { cache(p) })
	}
	write(".cache/taken", nil)
	reject(t, func() { prepare(".cache/taken", compiler) })
	for _, p := range []string{workspace + "/bad.zip", ".cache/z.txt", "out.zip"} {
		reject(t, func() { bundle(workspace, "record", p) })
	}
	for _, n := range []string{"module_state_graph_frame_pin.fy", "module_state_graph_native_asset_pin.fy"} {
		p := project + "src/" + n
		orig := read(p)
		check(os.WriteFile(p, append(orig, []byte("// changed pin\n")...), 0644))
		reject(t, func() { prepare(workspace, compiler) })
		fresh(workspace)
		check(os.WriteFile(p, orig, 0644))
	}
	if os.Symlink(safe(project+"src"), ".cache/linked") == nil {
		reject(t, func() { cache(".cache/linked/out") })
		reject(t, func() { read(".cache/linked/main.fy") })
	}
	for _, v := range []string{"[dependencies]", "[workspace]", "[package]\nsource='other'"} {
		check(os.WriteFile(project+"fairy.toml", []byte("schema='fairyc.manifest/v1'\n"+v), 0644))
		reject(t, func() { inventory() })
	}
}
