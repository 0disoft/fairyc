package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// MSVC profiles run sequentially. Share observations across all four links,
// but start a fresh digest for every profile and trap mode.
type msvcInputs struct {
	files map[string][32]byte
}
type msvcCapture struct {
	lock    *NativeLock
	dir     string
	h       hash.Hash
	seen    map[string]bool
	exports string
}

func (l *NativeLock) beginMSVC(ctx context.Context, tc WindowsHostToolchain, dir string, resources bool) (*msvcCapture, error) {
	l.Digest = ""
	if tc.SDKVersion == "" || tc.Version == "" {
		return nil, fmt.Errorf("MSVC lock requires resolved compiler and Windows SDK versions")
	}
	if l.msvc == nil {
		l.msvc = &msvcInputs{files: make(map[string][32]byte)}
	}
	c := &msvcCapture{lock: l, dir: dir, h: sha256.New(), seen: make(map[string]bool)}
	fmt.Fprintf(c.h, "msvc-v1 %q %q %q %q %q\n", l.Inputs, tc.Version, tc.SDKVersion, environmentValue(tc.Environment, "INCLUDE"), environmentValue(tc.Environment, "LIB"))
	bin := filepath.Dir(tc.Path)
	tools := []string{tc.Path, filepath.Join(bin, "link.exe"), filepath.Join(bin, "c1.dll"), filepath.Join(bin, "c2.dll")}
	if resources {
		paths := filepath.SplitList(environmentValue(tc.Environment, "PATH"))
		if len(paths) < 2 || !filepath.IsAbs(paths[1]) {
			return nil, fmt.Errorf("missing Windows SDK tool directory")
		}
		tools = append(tools, filepath.Join(paths[1], "rc.exe"))
	}
	for _, name := range tools {
		if err := c.add(ctx, "tool", name); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (c *msvcCapture) add(ctx context.Context, kind, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !filepath.IsAbs(name) {
		return fmt.Errorf("unresolved MSVC %s %q", kind, name)
	}
	name = filepath.Clean(name)
	if kind == "exports" {
		c.exports = name
	}
	label := name
	staged := withinNativeRoot(c.dir, name)
	if staged {
		relative, err := filepath.Rel(c.dir, name)
		if err != nil {
			return err
		}
		label = filepath.Join("$build", relative)
	}
	fmt.Fprintf(c.h, "%s %q\n", kind, label)
	if c.seen[name] {
		return nil
	}
	sum, err := nativeFileHash(name)
	if err != nil {
		return err
	}
	if !staged {
		if prev, ok := c.lock.msvc.files[name]; ok && prev != sum {
			return fmt.Errorf("MSVC input changed between profiles: %q", name)
		}
		c.lock.msvc.files[name] = sum
	}
	c.seen[name] = true
	fmt.Fprintf(c.h, "%x\n", sum)
	return nil
}

// RecheckMSVC verifies even inputs used only by an earlier profile before
// publishing a lock. Temporary generated and verified copies are already gone.
func (l *NativeLock) RecheckMSVC(ctx context.Context) error {
	if l.msvc == nil {
		return nil
	}
	for name, prior := range l.msvc.files {
		if err := ctx.Err(); err != nil {
			return err
		}
		current, err := nativeFileHash(name)
		if err != nil {
			return err
		}
		if current != prior {
			return fmt.Errorf("MSVC input changed during build: %q", name)
		}
	}
	return ctx.Err()
}

func (c *msvcCapture) command(args []string) {
	for _, arg := range args {
		fmt.Fprintf(c.h, " %q", strings.ReplaceAll(arg, c.dir+string(os.PathSeparator), "$build/"))
	}
	fmt.Fprintln(c.h)
}

const msvcLinkReport = "fy_link_inputs.rsp"

// /LINKREPROFULLPATHRSP can omit default libraries selected by object
// directives. /VERBOSE:LIB identifies those inputs even for a plain /MT link.
func (c *msvcCapture) finish(ctx context.Context, objects []string, trace string) error {
	data, err := nativeDependencyReport(filepath.Join(c.dir, msvcLinkReport))
	if err != nil {
		return fmt.Errorf("MSVC native lock requires /LINKREPROFULLPATHRSP (Visual Studio 2022 17.11 or later): %w", err)
	}
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) {
		if len(data)%2 != 0 {
			return fmt.Errorf("truncated MSVC link report")
		}
		units := make([]uint16, len(data)/2-1)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(data[2+i*2:])
		}
		data = []byte(string(utf16.Decode(units)))
	}
	if !utf8.Valid(data) {
		return fmt.Errorf("unsupported MSVC link report encoding")
	}
	pending := map[string]bool{}
	for _, name := range objects {
		pending[strings.ToLower(filepath.Join(c.dir, name))] = true
	}
	def := c.exports
	libs := 0
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) < 3 || line[0] != '"' || line[len(line)-1] != '"' {
			return fmt.Errorf("malformed MSVC link report")
		}
		arg := line[1 : len(line)-1]
		if len(arg) >= 5 && strings.EqualFold(arg[:5], "/def:") {
			if def == "" || !strings.EqualFold(arg[5:], def) {
				return fmt.Errorf("unexpected MSVC definition input %q", arg)
			}
			def = ""
			continue
		}
		name := filepath.Clean(arg)
		key := strings.ToLower(name)
		if pending[key] {
			delete(pending, key)
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".lib") || withinNativeRoot(c.dir, name) {
			return fmt.Errorf("unexpected MSVC linker input %q", name)
		}
		if err := c.add(ctx, "library", name); err != nil {
			return err
		}
		libs++
	}
	for line := range strings.SplitSeq(trace, "\n") {
		name, found := strings.CutPrefix(strings.TrimSpace(line), "Searching ")
		if !found || name == "libraries" {
			continue
		}
		name, ok := strings.CutSuffix(name, ":")
		name = filepath.Clean(name)
		if !ok || !filepath.IsAbs(name) || !strings.EqualFold(filepath.Ext(name), ".lib") || withinNativeRoot(c.dir, name) {
			return fmt.Errorf("invalid MSVC library search entry")
		}
		if !c.seen[name] {
			if err := c.add(ctx, "library", name); err != nil {
				return err
			}
			libs++
		}
	}
	if len(pending) > 0 || def != "" || libs == 0 {
		return fmt.Errorf("incomplete MSVC link report")
	}
	if err := c.lock.RecheckMSVC(ctx); err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", c.h.Sum(nil))
	if c.lock.Expected != "" && c.lock.Expected != digest {
		return fmt.Errorf("native inputs differ from fairy.lock, review changes before running fairyc lock --native")
	}
	c.lock.Digest = digest
	return nil
}
