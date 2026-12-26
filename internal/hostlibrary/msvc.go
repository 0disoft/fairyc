package hostlibrary

import (
	"archive/zip"
	"bytes"
	"context"
	"debug/pe"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
)

func (p *Project) planMSVC(plan *Plan) {
	opt := "/Od"
	if plan.Release {
		opt = "/O2"
	}
	plan.Link = []string{"/NOLOGO", "/DLL", "/MACHINE:X64", "/INCREMENTAL:NO", "/Brepro", "/DEF:exports.def", "/OUT:fairyc_exports.dll", "/IMPLIB:fairyc_exports.lib"}
	for i, name := range append([]string{"engine.c"}, p.sources...) {
		obj := fmt.Sprintf("unit%d.obj", i)
		flags := []string{"/nologo", "/TC", "/std:c11", "/utf-8", "/MT", "/Brepro", opt}
		if i > 0 && p.StrictABI {
			flags = append(flags, "/FI"+importHeader, "/we4028", "/we4113", "/we4142")
		}
		plan.Units = append(plan.Units, Unit{name, append(slices.Clone(flags), "/EP", name), append(flags, "/c", name, "/Fo:"+obj, "/sourceDependencies", obj+".json")})
		plan.Link = append(plan.Link, obj)
	}
}

func (p *Project) buildMSVC(ctx context.Context, dir string, release bool) ([]byte, Observation, error) {
	plan, files := p.buildPlan(release)
	obs := Observation{Plan: plan, Preprocessed: map[string]string{}}
	seen := make(map[string]bool)
	for _, in := range plan.Inputs {
		key := strings.ToLower(in.Name)
		if seen[key] {
			return nil, obs, fmt.Errorf("duplicate Windows staging name %q", in.Name)
		}
		seen[key] = true
		if err := os.WriteFile(filepath.Join(dir, in.Name), files[in.Name], 0600); err != nil {
			return nil, obs, err
		}
	}
	// Keep the original v1 lock encoding. The manifest already binds both lists.
	lockPlan := plan
	lockPlan.Imports, lockPlan.Exports = nil, nil
	data, err := json.Marshal(lockPlan)
	if err != nil {
		return nil, obs, err
	}
	p.msvc.Inputs = Key(release) + ":" + digest(data)
	h, err := p.msvc.BeginHostMSVC(ctx, dir)
	if err != nil {
		return nil, obs, err
	}
	obs.Compiler = h.CompilerDigest()
	for i, u := range plan.Units {
		start := time.Now()
		text, err := h.Preprocess(ctx, u.Preprocess)
		obs.Preprocess.Calls++
		obs.Preprocess.ElapsedNS += time.Since(start).Nanoseconds()
		if err != nil {
			return nil, obs, err
		}
		obs.Preprocessed[u.Source] = digest([]byte(text))
		start = time.Now()
		err = h.Compile(ctx, u.Source, fmt.Sprintf("unit%d.obj", i), u.Compile)
		obs.Compile.Calls++
		obs.Compile.ElapsedNS += time.Since(start).Nanoseconds()
		if err != nil {
			return nil, obs, err
		}
	}
	start := time.Now()
	dll, lib, err := h.Link(ctx, p.imports, plan.Link)
	obs.Link = Stage{1, time.Since(start).Nanoseconds()}
	if err != nil {
		return nil, obs, err
	}
	if err = verifyDLL(dll, p.symbols); err != nil {
		return nil, obs, err
	}
	image, err := bundleDLL(dll, lib, files[cbackend.CABIHeader])
	if err != nil {
		return nil, obs, err
	}
	obs.Image = digest(image)
	pre, err := json.Marshal(obs.Preprocessed)
	if err != nil {
		return nil, obs, err
	}
	obs.Lock = digest([]byte(p.msvc.Digest + digest(pre) + obs.Image))
	return image, obs, ctx.Err()
}

func bundleDLL(dll, lib, header []byte) ([]byte, error) {
	if !bytes.HasPrefix(lib, []byte("!<arch>\n")) || len(header) == 0 {
		return nil, fmt.Errorf("missing Windows host import library or header")
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, item := range []struct {
		name string
		data []byte
	}{{"fairyc_exports.dll", dll}, {"fairyc_exports.lib", lib}, {cbackend.CABIHeader, header}} {
		f, err := z.CreateHeader(&zip.FileHeader{Name: item.name, Method: zip.Store})
		if err != nil {
			return nil, err
		}
		if _, err = f.Write(item.data); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Validate the actual PE export directory, including unexpected ordinal-only exports.
func verifyDLL(data []byte, symbols []string) error {
	f, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer f.Close()
	h, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || f.Characteristics&pe.IMAGE_FILE_DLL == 0 || h.NumberOfRvaAndSizes < 1 {
		return fmt.Errorf("expected Windows x64 DLL")
	}
	at := func(rva uint32) []byte {
		for _, s := range f.Sections {
			if rva < s.VirtualAddress || rva-s.VirtualAddress >= s.Size {
				continue
			}
			start, end := uint64(s.Offset)+uint64(rva-s.VirtualAddress), uint64(s.Offset)+uint64(s.Size)
			if end <= uint64(len(data)) {
				return data[start:end]
			}
		}
		return nil
	}
	le := binary.LittleEndian
	directory := h.DataDirectory[0]
	exp := at(directory.VirtualAddress)
	if len(exp) < 40 || int(le.Uint32(exp[20:])) != len(symbols) || int(le.Uint32(exp[24:])) != len(symbols) {
		return fmt.Errorf("unexpected DLL export count")
	}
	names := at(le.Uint32(exp[32:]))
	addresses, ordinals := at(le.Uint32(exp[28:])), at(le.Uint32(exp[36:]))
	if directory.Size < 40 || len(addresses) < 4*len(symbols) || len(ordinals) < 2*len(symbols) || len(names) < 4*len(symbols) {
		return fmt.Errorf("truncated DLL export table")
	}
	seen := make([]bool, len(symbols))
	for i, want := range symbols {
		ordinal := int(le.Uint16(ordinals[2*i:]))
		if ordinal >= len(symbols) || seen[ordinal] {
			return fmt.Errorf("invalid DLL ordinal for %q", want)
		}
		seen[ordinal] = true
		rva := le.Uint32(addresses[4*ordinal:])
		executable := false
		for _, s := range f.Sections {
			if rva >= s.VirtualAddress && rva-s.VirtualAddress < s.VirtualSize && s.Characteristics&pe.IMAGE_SCN_MEM_EXECUTE != 0 {
				executable = true
				break
			}
		}
		if !executable || len(at(rva)) == 0 || (rva >= directory.VirtualAddress && rva-directory.VirtualAddress < directory.Size) {
			return fmt.Errorf("expected a local executable DLL export for %q", want)
		}
		name, _, ok := bytes.Cut(at(le.Uint32(names[4*i:])), []byte{0})
		if !ok || string(name) != want {
			return fmt.Errorf("unexpected DLL exports, expected %q", want)
		}
	}
	return nil
}
