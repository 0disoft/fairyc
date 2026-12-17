// Command candidategolden independently encodes the candidate artifact oracles.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type obj = map[string]any
type table struct {
	name  string
	width int
	rows  [][]int
}
type wire []byte

func (w *wire) numbers(values ...int) {
	for _, v := range values {
		*w = binary.BigEndian.AppendUint64(*w, uint64(v))
	}
}
func (w *wire) blob(b []byte) { w.numbers(len(b)); *w = append(*w, b...) }
func (w *wire) words(d [32]byte) {
	for i := 0; i < 32; i += 4 {
		w.numbers(int(binary.BigEndian.Uint32(d[i:])))
	}
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool) {
	if !ok {
		panic("unexpected artifact layout or workspace")
	}
}
func digest(b []byte) string  { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func read(name string) []byte { b, e := os.ReadFile(name); check(e); return b }

const alloc = "internal/sdkstdlib/sources/std/alloc.fy"
const ioPath = "internal/sdkstdlib/sources/std/io.fy"

func encode(kind, workspace string) (wire, obj) {
	r := obj{"schema": "fairyc.candidate-" + kind + "-golden/v0", "independentEncoding": "Go big-endian uint64 with explicit expected records"}
	var w wire
	switch kind {
	case "body", "cleanup", "metadata":
		switch kind {
		case "body":
			w = wire("FYBODY00")
			w.numbers(1, 3, 10, 0, 10)
		case "cleanup":
			w = wire("FYCLEAN0")
			w.numbers(0)
		case "metadata":
			w = wire("FYMETA00")
			w.numbers(2, 6)
		}
		var rows []obj
		for _, t := range tables[kind] {
			if t.name != "glues" {
				w.numbers(len(t.rows))
			}
			rows = append(rows, obj{"table": t.name, "firstRowOffset": len(w), "rows": len(t.rows), "rowBytes": t.width})
			for _, row := range t.rows {
				require(len(row)*8 == t.width)
				w.numbers(row...)
			}
		}
		r["rows"] = rows
		switch kind {
		case "metadata":
			w.blob([]byte("SxyRnforeign_number"))
			require(len(w) == 763)
		case "cleanup":
			require(len(w) == 1104)
		case "body":
			w.blob([]byte("42"))
			require(len(w) == 754)
			a := read(alloc)
			r["allocatorSource"] = alloc
			r["allocatorSHA256"] = digest(a)
			return fixture(r, "FYBGOLD0", "body", w, a)
		}
	case "sdk":
		a, b := read(alloc), read(ioPath)
		w = wire("FYSDK000")
		w.numbers(4, 2, 1, 1, 0, len(a), 3, 4, len(a), len(a)+len(b))
		w.blob(append(slices.Clone(a), b...))
		r["sources"] = []obj{{"path": alloc, "bytes": len(a), "sha256": digest(a)}, {"path": ioPath, "bytes": len(b), "sha256": digest(b)}}
		return fixture(r, "FYSGOLD0", "payload", w, a, b)
	case "identity":
		require(workspace != "")
		root, e := filepath.Abs(workspace)
		check(e)
		root, e = filepath.EvalSymlinks(root)
		check(e)
		for _, n := range []string{"fairy.toml", "fairy.lock"} {
			st, e := os.Stat(filepath.Join(root, n))
			check(e)
			require(st.Mode().IsRegular())
		}
		var inputs []obj
		check(filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && (strings.HasSuffix(path, ".fy") || d.Name() == "fairy.toml" || d.Name() == "fairy.lock") {
				rel, e := filepath.Rel(root, path)
				check(e)
				inputs = append(inputs, obj{"path": filepath.ToSlash(rel), "sha256": digest(read(path))})
			}
			return nil
		}))
		root = filepath.ToSlash(root)
		r["workspace"] = root
		r["workspaceInputs"] = inputs
		r["types"] = 3
		r["frames"] = 3
		return fixture(r, "FYIDFIX0", "golden", identity(), []byte(root))
	case "state":
		w = state(r)
	case "source":
		w = source(r)
	default:
		panic("expected body, cleanup, metadata, sdk, identity, state or source")
	}
	r["bytes"] = len(w)
	r["sha256"] = digest(w)
	return w, r
}
func fixture(r obj, tag, name string, payload wire, other ...[]byte) (wire, obj) {
	w := wire(tag)
	w.blob(payload)
	for _, b := range other {
		w.blob(b)
	}
	r[name+"Bytes"] = len(payload)
	r[name+"SHA256"] = digest(payload)
	r["fixtureBytes"] = len(w)
	r["fixtureSHA256"] = digest(w)
	return w, r
}
func identity() wire {
	a, b := "g0_"+strings.Repeat("a", 64), "g0_"+strings.Repeat("b", 64)
	w := wire("FYIDS000")
	w.numbers(3, 0, 0, 0, 0, 0, 0, 17, 0, 67, 3, 23, 67, 134, 17, 134, 201, 0, 0, 0)
	w.blob([]byte(a + b + a))
	require(len(w) == 377)
	return w
}
func source(r obj) wire {
	sources := []string{"module root;import common as a;import common as a0;pub fn T id<T>(T value){return value;}", "module common;pub fn T first<T>(T value){return value;}", "module common;pub fn T second<T>(T value){return value;}"}
	var names string
	var digests []string
	w := wire("FYPROV00")
	w.numbers(len(sources))
	for i, s := range sources {
		start := len(names)
		names += "package_coordinate_v1_" + strings.Repeat(fmt.Sprint(i+1), 64)
		mid := len(names)
		first, count := 2, 0
		if i == 0 {
			names += "root"
			first, count = 0, 2
		} else {
			names += "common"
		}
		w.numbers(i, start, mid, mid, len(names), first, count, len(s))
		w.words(sha256.Sum256([]byte(s)))
		digests = append(digests, digest([]byte(s)))
	}
	var rows [][]int
	for i, a := range []string{"a", "a0"} {
		start := len(names)
		names += a
		mid := len(names)
		names += a + "=package_coordinate_v1_" + strings.Repeat("2", 64) + "::common"
		rows = append(rows, []int{0, i + 2, 1, start, mid, mid, len(names)})
	}
	w.numbers(2)
	w.numbers(rows[1]...)
	w.numbers(rows[0]...)
	w.blob([]byte(names))
	r["modules"] = 3
	r["imports"] = 2
	r["sourceDigests"] = digests
	return w
}
func state(r obj) wire {
	codecs := []string{"", "bool/v1", "u32/be/v1", "u64/be/v1", "bytes20/v1", "bytes32/v1"}
	fields := []struct {
		name                         string
		kind, key, value, start, end int
	}{{"total_supply", 1, 0, 3, 20, 30}, {"balances", 2, 4, 3, 40, 50}, {"paused", 1, 0, 1, 60, 70}, {"count", 1, 0, 2, 80, 90}, {"root", 1, 0, 5, 100, 110}}
	const uid = "example.token"
	names := uid
	layout := wire("fairyc-contract-state-layout/v1")
	layout.blob([]byte(uid))
	layout = binary.BigEndian.AppendUint32(layout, uint32(len(fields)))
	var rows wire
	var prefixes []string
	for i, f := range fields {
		id := wire(binary.BigEndian.AppendUint32(nil, uint32(i)))
		id = append(id, byte(f.kind))
		id.blob([]byte(f.name))
		id.blob([]byte(codecs[f.key]))
		id.blob([]byte(codecs[f.value]))
		p := wire("fairyc-contract-state-field/v1")
		p.blob([]byte(uid))
		prefix := sha256.Sum256(append(p, id...))
		prefixes = append(prefixes, fmt.Sprintf("%x", prefix))
		layout = append(layout, id...)
		layout = append(layout, prefix[:]...)
		start := len(names)
		names += f.name
		rows.numbers(f.kind, f.key, f.value, start, len(names), f.start, f.end)
		rows.words(prefix)
	}
	w := wire("FYSTATE0")
	w.numbers(1, 7, 2, 3, 10, 150, 0, len(uid), 0, len(fields))
	w.words(sha256.Sum256(layout))
	w.numbers(len(fields))
	w = append(w, rows...)
	w.blob([]byte(names))
	require(len(w) == 816)
	r["fieldPrefixes"] = prefixes
	r["layoutDigest"] = digest(layout)
	return w
}
func main() {
	kind := flag.String("kind", "", "artifact name")
	out := flag.String("output", "", "fixture path")
	workspace := flag.String("workspace", "", "locked identity workspace")
	flag.Parse()
	require(*out != "" && flag.NArg() == 0)
	b, r := encode(*kind, *workspace)
	check(os.MkdirAll(filepath.Dir(*out), 0755))
	check(os.WriteFile(*out, b, 0644))
	check(json.NewEncoder(os.Stdout).Encode(r))
}
