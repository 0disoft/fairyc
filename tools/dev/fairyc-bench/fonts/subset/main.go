// Command subset rebuilds the pinned Noto report subsets with HarfBuzz.
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"golang.org/x/image/font/sfnt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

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
func read(name string) []byte { b, e := os.ReadFile(name); check(e); return b }

var be = binary.BigEndian

func sum(b []byte) uint32 {
	var s uint32
	for len(b) >= 4 {
		s += be.Uint32(b)
		b = b[4:]
	}
	var tail [4]byte
	copy(tail[:], b)
	return s + be.Uint32(tail[:])
}
func pad(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// HarfBuzz emits format 0 Unicode name records. Preserve all non-branding
// records, particularly license and copyright strings.
func rename(b []byte, family string) []byte {
	b = pad(b)
	var record []byte
	head := 0
	for i := range int(be.Uint16(b[4:])) {
		d := b[12+16*i:][:16]
		switch string(d[:4]) {
		case "fvar":
			panic("font axes not pinned")
		case "head":
			start := int(be.Uint32(d[8:]))
			head = start + 8
		case "name":
			record = d
		}
	}
	require(head != 0 && record != nil, "missing font tables")
	off, n := int(be.Uint32(record[8:])), int(be.Uint32(record[12:]))
	names := b[off : off+n]
	require(be.Uint16(names) == 0, "expected format 0 names")
	count, base := int(be.Uint16(names[2:])), int(be.Uint16(names[4:]))
	require(base == 6+count*12, "invalid name records")
	out := bytes.Clone(names[:base])
	for i := range count {
		d := out[6+i*12:][:12]
		start := base + int(be.Uint16(d[10:]))
		data := names[start : start+int(be.Uint16(d[8:]))]
		value := ""
		switch be.Uint16(d[6:]) {
		case 1, 3, 4, 6, 16, 25:
			value = family
		case 2, 17:
			value = "Regular"
		}
		if value != "" {
			require(be.Uint16(d) == 0 || be.Uint16(d) == 3, "expected Unicode platform")
			data = nil
			for _, c := range value {
				data = be.AppendUint16(data, uint16(c))
			}
		}
		require(len(out)-base+len(data) <= 65535, "font names exceed 64 KiB")
		be.PutUint16(d[8:], uint16(len(data)))
		be.PutUint16(d[10:], uint16(len(out)-base))
		out = append(out, data...)
	}
	clear(names)
	clear(b[head : head+4])
	be.PutUint32(record[4:], sum(out))
	be.PutUint32(record[8:], uint32(len(b)))
	be.PutUint32(record[12:], uint32(len(out)))
	b = pad(append(b, out...))
	be.PutUint32(b[head:], 0xb1b0afba-sum(b))
	font, e := sfnt.Parse(b)
	check(e)
	name, e := font.Name(nil, sfnt.NameIDFamily)
	check(e)
	require(name == family && sum(b) == 0xb1b0afba, "font verification failed")
	return b
}

const root = "tools/dev/fairyc-bench"

func unicodeSet() string {
	files, e := filepath.Glob(root + "/locales/*.json")
	check(e)
	require(len(files) > 0, "run from repository root")
	chars := map[rune]bool{}
	for _, p := range files {
		var entries map[string]string
		check(json.Unmarshal(read(p), &entries))
		for _, v := range entries {
			for _, r := range v {
				chars[r] = true
			}
		}
	}
	codes := []string{"20-24F", "2000-206F"}
	for _, r := range slices.Sorted(maps.Keys(chars)) {
		codes = append(codes, fmt.Sprintf("%X", r))
	}
	return strings.Join(codes, ",")
}
func main() {
	dest := flag.String("output", root+"/fonts", "destination directory")
	flag.Parse()
	require(flag.NArg() == 1, "expected directory of original Noto fonts")
	codes := unicodeSet()
	check(os.MkdirAll(*dest, 0755))
	for _, f := range []struct {
		source, name string
		width        bool
	}{{"NotoSans", "BenchSans", true}, {"NotoSansDevanagari", "BenchDevanagari", true}, {"NotoSansSC", "BenchChinese", false}, {"NotoSansKR", "BenchKorean", false}} {
		axes := "wght=400"
		if f.width {
			axes += ",wdth=drop"
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		cmd := exec.CommandContext(ctx, "hb-subset", filepath.Join(flag.Arg(0), f.source+".ttf"), "--variations="+axes, "--name-IDs=*", "--layout-features=*", "--unicodes="+codes, "-o", "-")
		cmd.Stderr = os.Stderr
		b, e := cmd.Output()
		cancel()
		check(e)
		out := rename(b, f.name)
		path := filepath.Join(*dest, f.name+".ttf")
		check(os.WriteFile(path, out, 0644))
		fmt.Println(path, len(out))
	}
}
