// Command check measures and prepares the minimal Win32 distribution.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type obj = map[string]any

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, s string) {
	if !ok {
		panic(s)
	}
}
func read(p string) []byte { b, e := os.ReadFile(p); check(e); return b }
func abs(p string) string  { v, e := filepath.Abs(p); check(e); return v }
func inspect(path string, b []byte) obj {
	require(bytes.HasPrefix(b, []byte("MZ")), "expected PE")
	f, e := pe.NewFile(bytes.NewReader(b))
	check(e)
	defer f.Close()
	h, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	require(ok && f.Machine == pe.IMAGE_FILE_MACHINE_AMD64, "expected AMD64 PE32+")
	raw, end := 0, int(h.SizeOfHeaders)
	sections := []obj{}
	sectionStart := int(binary.LittleEndian.Uint32(b[60:])) + 24 + int(f.SizeOfOptionalHeader)
	for i, s := range f.Sections {
		name := bytes.TrimRight(b[sectionStart+40*i:][:8], "\x00")
		n := int(s.Size)
		stop := n + int(s.Offset)
		require(stop <= len(b), "section exceeds file")
		raw += n
		end = max(end, stop)
		sections = append(sections, obj{"name": string(name), "fileBytes": n, "virtualBytes": s.VirtualSize, "alignmentPaddingBytes": max(0, n-int(s.VirtualSize)), "rva": s.VirtualAddress, "offset": s.Offset})
	}
	locate := func(v uint64) int {
		if v < uint64(h.SizeOfHeaders) {
			return int(v)
		}
		for _, s := range f.Sections {
			if d := v - uint64(s.VirtualAddress); d < uint64(s.Size) {
				return int(s.Offset) + int(d)
			}
		}
		panic("invalid import RVA")
	}
	str := func(v uint64) string {
		data := b[locate(v):]
		i := bytes.IndexByte(data, 0)
		require(i >= 0, "unterminated string")
		for _, c := range data[:i] {
			require(c < 128, "expected ASCII")
		}
		return string(data[:i])
	}
	imports := map[string][]string{}
	if v := h.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_IMPORT].VirtualAddress; v != 0 {
		at := locate(uint64(v))
		for i := 0; ; i++ {
			require(i < 256, "too many descriptors")
			d := b[at : at+20]
			at += 20
			if bytes.Equal(d, make([]byte, 20)) {
				break
			}
			start := binary.LittleEndian.Uint32(d)
			if start == 0 {
				start = binary.LittleEndian.Uint32(d[16:])
			}
			offset := locate(uint64(start))
			names := []string{}
			for j := 0; ; j++ {
				require(j < 65536, "too many imports")
				v := binary.LittleEndian.Uint64(b[offset:])
				offset += 8
				if v == 0 {
					break
				}
				if v>>63 != 0 {
					names = append(names, fmt.Sprintf("ordinal:%d", v&65535))
				} else {
					names = append(names, str(v+2))
				}
			}
			imports[str(uint64(binary.LittleEndian.Uint32(d[12:])))] = names
		}
	}
	return obj{"schema": "fairyc.win32-size/v1", "image": path, "sha256": fmt.Sprintf("%x", sha256.Sum256(b)), "fileBytes": len(b), "headersBytes": h.SizeOfHeaders, "sectionFileBytes": raw, "unassignedFileBytes": len(b) - int(h.SizeOfHeaders) - raw, "overlayBytes": len(b) - end, "mappedImageBytes": h.SizeOfImage, "subsystem": h.Subsystem, "coffSymbolCount": f.NumberOfSymbols, "sections": sections, "imports": imports, "attribution": "Section/import measurements; linked CRT and function sizes are not separately attributed."}
}
func build(compiler, out string, dev bool) obj {
	exe, e := exec.LookPath(compiler)
	check(e)
	exe = abs(exe)
	dir, e := os.MkdirTemp("", "fairyc-distribution-")
	check(e)
	defer os.RemoveAll(dir)
	for _, name := range []string{"src", "native"} {
		check(os.CopyFS(filepath.Join(dir, name), os.DirFS(name)))
	}
	for _, name := range []string{"fairy.toml", "fairy.lock"} {
		check(os.WriteFile(filepath.Join(dir, name), read(name), 0644))
	}
	var config obj
	check(json.Unmarshal(bytes.TrimPrefix(read("fairy.windows.json"), []byte("\xef\xbb\xbf")), &config))
	src := config["sources"].([]any)
	require(len(src) == 2 && src[0] == "native/window.c" && src[1] == "native/ime.c", "unexpected native sources")
	config["sources"] = []string{"native/window_distribution.c", "native/ime_distribution.c"}
	data, e := json.MarshalIndent(config, "", "  ")
	check(e)
	check(os.WriteFile(filepath.Join(dir, "fairy.windows.json"), append(data, '\n'), 0644))
	args := []string{"build", "--locked"}
	profile := "development"
	if !dev {
		args = append(args, "--release")
		profile = "release"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	output, e := cmd.CombinedOutput()
	if e != nil {
		panic(fmt.Sprintf("%v %s", e, output))
	}
	b := read(filepath.Join(dir, "build/win32-minimal.exe"))
	report := inspect(out, b)
	require(report["subsystem"] == uint16(2), "expected GUI")
	check(os.MkdirAll(filepath.Dir(out), 0755))
	tmp, e := os.CreateTemp(filepath.Dir(out), "*.tmp")
	check(e)
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(b)
	closed := tmp.Close()
	check(e)
	check(closed)
	check(os.Rename(tmp.Name(), out))
	return obj{"ok": true, "profile": profile, "diagnostics": false, "compiler": exe, "measurement": report}
}

var distribution func(string, string) obj

func main() {
	defer func() {
		if e := recover(); e != nil {
			json.NewEncoder(os.Stdout).Encode(obj{"ok": false, "error": fmt.Sprint(e)})
			os.Exit(1)
		}
	}()
	const defaultImage = "build/win32-minimal-distribution.exe"
	compiler := flag.String("compiler", "fairyc", "compiler")
	out := flag.String("output", defaultImage, "output")
	dev := flag.Bool("development", false, "development build")
	exe := flag.String("exe", defaultImage, "image")
	launch := flag.String("launch-flag", "", "smoke or automation-stdio")
	var mode string
	for _, k := range strings.Fields("verify verify-keyboard verify-focus verify-ime verify-resize verify-dpi verify-drag verify-desktop-close deny-escape deny-close mouse-target") {
		flag.BoolFunc(k, k, func(string) error { require(mode == "", "multiple modes"); mode = k; return nil })
	}
	require(len(os.Args) > 1, "select size, build or distribution")
	check(flag.CommandLine.Parse(os.Args[2:]))
	var r obj
	switch os.Args[1] {
	case "control":
		require(control != nil, "requires Windows AMD64")
		if *exe == defaultImage {
			*exe = "build/win32-minimal.exe"
		}
		r = control(abs(*exe), mode)
		if r == nil {
			return
		}
	case "size":
		require(flag.NArg() == 1, "expected image")
		r = inspect(flag.Arg(0), read(flag.Arg(0)))
	case "build":
		r = build(*compiler, abs(*out), *dev)
	case "distribution":
		require(distribution != nil, "requires Windows AMD64")
		r = distribution(abs(*exe), *launch)
	default:
		panic("unknown mode")
	}
	check(json.NewEncoder(os.Stdout).Encode(r))
}
