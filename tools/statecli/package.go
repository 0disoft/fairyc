package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed package.txt
var guide []byte

func validatePE(b []byte) {
	require(len(b) >= 64 && string(b[:2]) == "MZ", "expected PE image")
	short := func(i int) int { return int(binary.LittleEndian.Uint16(b[i:])) }
	word := func(i int) int { return int(binary.LittleEndian.Uint32(b[i:])) }
	pe := word(60)
	require(pe >= 64 && pe+24 <= len(b) && string(b[pe:pe+4]) == "PE\x00\x00", "PE signature")
	n, size, flags := short(pe+6), short(pe+20), short(pe+22)
	opt := pe + 24
	table := opt + size
	require(short(pe+4) == 0x8664 && n >= 1 && n <= 96 && size >= 112 && flags&2 != 0 && flags&0x2000 == 0 && table+40*n <= len(b), "PE file header")
	entry, mem, headers := word(opt+16), word(opt+56), word(opt+60)
	require(short(opt) == 0x20b && short(opt+68) == 3 && mem > 0 && table+40*n <= headers && headers <= len(b) && 112+word(opt+108)*8 <= size, "PE optional header")
	found := false
	for i := range n {
		at := table + 40*i
		v, rva, length, start := word(at+8), word(at+12), word(at+16), word(at+20)
		require(length == 0 || start >= headers && start+length <= len(b), "PE file bounds")
		require(rva+max(v, length) <= mem, "PE memory bounds")
		if word(at+36)&0x20000000 != 0 && rva <= entry && entry < rva+length {
			found = true
		}
	}
	require(found, "PE executable entry")
}
func parse(b []byte) obj {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var value obj
	require(json.Valid(b), "invalid JSON")
	check(d.Decode(&value))
	return value
}
func same(a, b any) bool { return bytes.Equal(encode(a), encode(b)) }
func (s *snapshot) payload(manifest, record obj, b []byte) tree {
	for k, expected := range s.manifest {
		if k != "snapshot" && k != "buildPolicy" {
			require(same(manifest[k], expected), "manifest mismatch: "+k)
		}
	}
	profile := ""
	for _, p := range profiles {
		if same(record["argv"], argv(s.bootstrap, p)) {
			profile = p
		}
	}
	_, ok := record["stdout"].(string)
	require(profile != "" && record["cwd"] == s.workspace && same(record["exit"], 0) && record["stderr"] == "" && ok, "invalid build record")
	for k, v := range map[string]string{"profile": profile, "output": image} {
		if got, present := record[k]; present {
			require(got == v, "build record mismatch "+k)
		}
	}
	require(same(record["image"], id(b)), "binary identity mismatch")
	validatePE(b)
	payload := tree{"fairyc-state.exe": b, "README.md": guide, "LICENSE": read("LICENSE")}
	for p, raw := range s.packed {
		payload[filepath.Base(p)] = raw
	}
	metadata := obj{"schema": "fairyc.private-state-cli-zip/v1", "scope": "local-only private Windows developer snapshot", "target": target, "profile": profile, "snapshot": "Exact current authored bytes; source hashes are not a commit claim", "inputs": manifest["inputs"], "copiedFiles": manifest["copiedFiles"], "bootstrap": id(s.compiler),
		"build": obj{"argv": argv("bootstrap.exe", profile), "cwd": ".", "pathPolicy": "Bootstrap identity only; workspace cwd is relative, no local paths retained", "exit": 0, "stderr": "", "image": record["image"]},
		"files": rows(payload), "acceptance": obj{"imageExecutedByPackager": false, "cleanMachine": false, "installed": false, "linuxNative": false, "hosted": false, "publicRelease": false}}
	payload["metadata.json"] = encode(metadata)
	var sums strings.Builder
	for _, name := range slices.Sorted(maps.Keys(payload)) {
		fmt.Fprintf(&sums, "%s  %s\n", hash(payload[name]), name)
	}
	payload["SHA256SUMS"] = []byte(sums.String())
	return payload
}
func archive(payload tree) []byte {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, n := range slices.Sorted(maps.Keys(payload)) {
		h := zip.FileHeader{Name: n, Method: zip.Store, ModifiedDate: 33}
		h.SetMode(0644)
		w, e := z.CreateHeader(&h)
		check(e)
		_, e = w.Write(payload[n])
		check(e)
	}
	check(z.Close())
	return out.Bytes()
}
func bundle(workspace, record, output string) {
	workspace = cache(workspace)
	record = safe(record)
	output = cache(output)
	require(strings.EqualFold(filepath.Ext(output), ".zip") && !below(workspace, output), "expected external .zip")
	fresh(output)
	path := filepath.Join(workspace, "prepare-manifest.json")
	imagePath := filepath.Join(workspace, image)
	raw, r, b := read(path), read(record), read(imagePath)
	m := parse(raw)
	bootstrap := m["bootstrap"].(obj)["path"].(string)
	require(filepath.IsAbs(bootstrap), "absolute bootstrap required")
	s := capture(workspace, safe(bootstrap))
	s.validate()
	files := s.payload(m, parse(r), b)
	zipData := archive(files)
	s.validate()
	require(bytes.Equal(read(path), raw) && bytes.Equal(read(record), r) && bytes.Equal(read(imagePath), b) && bytes.Equal(read("LICENSE"), files["LICENSE"]), "inputs changed during packaging")
	write(output, zipData)
}
