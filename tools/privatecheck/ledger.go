package main

import (
	"bytes"
	"encoding/binary"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const identityPrefix = "fairyc.compiler-executable-sha256/v1:"

type decoder struct {
	b     []byte
	limit int
}

func (d *decoder) number() int {
	require(len(d.b) >= 8, "short ledger")
	v := binary.BigEndian.Uint64(d.b)
	d.b = d.b[8:]
	require(v <= uint64(d.limit), "ledger bound")
	return int(v)
}
func (d *decoder) field() string {
	n := d.number()
	require(n <= len(d.b), "short field")
	b := d.b[:n]
	d.b = d.b[n:]
	return string(b)
}
func (d *decoder) count(min, max int) int {
	n := d.number()
	require(n >= min && n <= max, "invalid ledger count")
	return n
}

var instance = regexp.MustCompile("^fypi1-sha256-[0-9a-f]{64}$")
var coordinate = regexp.MustCompile("^fypc1-sha256-[0-9a-f]{64}$")

func keys(b []byte, compiler string) obj {
	require(len(b) <= 4<<20 && bytes.HasPrefix(b, []byte("FYCKOUT1")), "invalid key ledger")
	d := decoder{b[8:], 2 << 20}
	require(d.field() == compiler, "compiler mismatch")
	count := d.count(1, 16)
	var rows []obj
	cases := map[string]bool{}
	for range count {
		name := d.field()
		require(name != "" && utf8.ValidString(name) && !cases[name], "invalid case")
		cases[name] = true
		seen := map[string]bool{}
		for range d.count(1, 512) {
			id, coord := d.field(), d.field()
			require(instance.MatchString(id) && !seen[id] && coordinate.MatchString(coord), "invalid package")
			seen[id] = true
			row := obj{"case": name, "instance": id, "coordinate": coord}
			for i, prefix := range []string{"fycache5-sha256-", "fycacheg0-sha256-"} {
				canonical, key := d.field(), d.field()
				sha := digest([]byte(canonical))
				require(strings.Count(canonical, compiler) == 1 && key == prefix+sha, "key mismatch")
				row[[]string{"ordinary", "generic"}[i]] = obj{"bytes": len(canonical), "canonicalSHA256": sha, "key": key}
			}
			rows = append(rows, row)
		}
	}
	require(len(d.b) == 0, "trailing key ledger")
	return obj{"compiler": compiler, "cases": count, "packages": len(rows), "rows": rows}
}
func lookup(b []byte, compiler string) obj {
	require(len(b) <= 16<<20 && bytes.HasPrefix(b, []byte("FYLOOK00")), "invalid lookup ledger")
	d := decoder{b[8:], 16 << 20}
	require(d.number() == 9, "lookup count")
	byName := map[string]obj{}
	var rows []obj
	for range 9 {
		name, canonical, key := d.field(), d.field(), d.field()
		require(utf8.ValidString(name) && byName[name] == nil, "invalid case")
		raw, ok := strings.CutPrefix(canonical, "fairyc.candidate-project-lookup\x00\x00")
		require(ok && key == "fylookup0-sha256-"+digest([]byte(canonical)), "lookup hash")
		entry := decoder{[]byte(raw), 16 << 20}
		require(entry.field() == compiler, "lookup image")
		normalized := digest(entry.b)
		for range 7 {
			require(entry.field() != "", "empty lookup field")
		}
		require(entry.field() == "x86_64-windows-msvc" && instance.MatchString(entry.field()), "target")
		root, n := entry.field(), entry.count(1, 512)
		var ids, targets []string
		sdk := 0
		for range n {
			id := entry.field()
			require(instance.MatchString(id) && (len(ids) == 0 || id > ids[len(ids)-1]), "package order")
			ids = append(ids, id)
			sdk += entry.count(0, 1)
			prev := ""
			for range entry.count(1, 4096) {
				module, path := entry.field(), entry.field()
				require(module > prev && path != "" && !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "\\") && !strings.Contains(path, ":"), "module order or path")
				prev = module
			}
			prev = ""
			for range entry.count(0, 4096) {
				binding, target := entry.field(), entry.field()
				require(binding > prev, "binding order")
				prev = binding
				targets = append(targets, target)
			}
		}
		require(slices.Contains(ids, root) && sdk <= 1 && len(entry.b) == 0, "invalid graph")
		for _, target := range targets {
			_, found := slices.BinarySearch(ids, target)
			require(found, "unknown target")
		}
		row := obj{"case": name, "root": root, "packages": n, "sdkPackages": sdk, "canonicalBytes": len(canonical), "key": key, "normalizedSHA256": normalized}
		byName[name] = row
		rows = append(rows, row)
	}
	require(len(d.b) == 0, "trailing lookup bytes")
	for _, group := range [][]string{{"Plain", "PrivateEdit", "State", "Vec", "InvalidBody"}, {"Aliases", "BindingEdit", "FeatureEdit"}} {
		seen := map[any]bool{}
		for _, name := range group {
			k := byName[name]["key"]
			require(k != nil && !seen[k], "duplicate lookup key")
			seen[k] = true
		}
	}
	a := byName["Aliases"]
	require(a["key"] == byName["Reordered"]["key"] && a["key"] != byName["PrivateEdit"]["key"], "lookup invalidation")
	for _, name := range []string{"PrivateEdit", "BindingEdit", "FeatureEdit"} {
		require(a["root"] == byName[name]["root"], "root changed")
	}
	require(byName["Vec"]["sdkPackages"] == 1 && byName["Plain"]["sdkPackages"] == 0, "SDK binding")
	return obj{"compiler": compiler, "rows": rows}
}
