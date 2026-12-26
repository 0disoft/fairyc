package cdriver

import (
	"bytes"
	"context"
	"debug/pe"
	"fmt"
	"path/filepath"
	"time"
)

// HostMSVC keeps native input evidence across the host units of one DLL.
type HostMSVC struct {
	tc          WindowsHostToolchain
	capture     *msvcCapture
	objects     []string
	definitions map[string]bool
}

func (l *NativeLock) BeginHostMSVC(ctx context.Context, dir string) (*HostMSVC, error) {
	tc, err := ResolveWindowsHostMSVC()
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"CL", "_CL_", "LINK", "_LINK_"} {
		tc.Environment = replaceWindowsEnvironment(tc.Environment, key, "")
	}
	tc.Environment = replaceWindowsEnvironment(tc.Environment, "VSLANG", "1033")
	c, err := l.beginMSVC(ctx, tc, dir, false)
	if err != nil {
		return nil, err
	}
	return &HostMSVC{tc: tc, capture: c, definitions: map[string]bool{}}, nil
}

func (h *HostMSVC) CompilerDigest() string {
	return fmt.Sprintf("%x", h.capture.lock.msvc.files[filepath.Clean(h.tc.Path)])
}

func (h *HostMSVC) Preprocess(ctx context.Context, args []string) (string, error) {
	h.capture.command(args)
	return preprocessWindowsBuild(ctx, h.tc.Path, h.tc.Environment, h.capture.dir, time.Minute, args)
}

func (h *HostMSVC) Compile(ctx context.Context, source, object string, args []string) error {
	c := h.capture
	path := filepath.Join(c.dir, source)
	if err := c.add(ctx, "source", path); err != nil {
		return err
	}
	c.command(args)
	if err := runWindowsProjectCompileCommand(ctx, h.tc.Path, h.tc.Environment, c.dir, maxProcessOutput, time.Minute, args...); err != nil {
		return buildStep("compile host", source, c.dir, err)
	}
	includes, err := readMSVCReport(filepath.Join(c.dir, object+".json"), path)
	if err != nil {
		return err
	}
	for _, inc := range includes {
		if err := c.add(ctx, "include", inc); err != nil {
			return err
		}
	}
	data, err := readArtifact(filepath.Join(c.dir, object))
	if err != nil {
		return err
	}
	if err := inspectProjectObject(data); err != nil {
		return err
	}
	if source != "engine.c" {
		f, err := pe.NewFile(bytes.NewReader(data))
		if err != nil {
			return err
		}
		defer f.Close()
		for _, sym := range f.Symbols {
			if sym.StorageClass == 2 && sym.SectionNumber > 0 && sym.Type&0x20 != 0 {
				h.definitions[sym.Name] = true
			}
		}
	}
	h.objects = append(h.objects, object)
	return nil
}

func (h *HostMSVC) Link(ctx context.Context, imports, args []string) ([]byte, []byte, error) {
	for _, name := range imports {
		if !h.definitions[name] {
			return nil, nil, fmt.Errorf("missing host function definition %q", name)
		}
	}
	c := h.capture
	if err := c.add(ctx, "exports", filepath.Join(c.dir, "exports.def")); err != nil {
		return nil, nil, err
	}
	args = append(args, "/LINKREPROFULLPATHRSP:"+msvcLinkReport, "/VERBOSE:LIB")
	c.command(args)
	linker := filepath.Join(filepath.Dir(h.tc.Path), "link.exe")
	trace, err := runWindowsBuildCommand(ctx, linker, h.tc.Environment, c.dir, 1<<20, time.Minute, args...)
	if err != nil {
		return nil, nil, buildStep("link", "host DLL", c.dir, err)
	}
	if err = c.finish(ctx, h.objects, trace); err != nil {
		return nil, nil, err
	}
	dll, err := readArtifact(filepath.Join(c.dir, "fairyc_exports.dll"))
	if err != nil {
		return nil, nil, err
	}
	lib, err := readArtifact(filepath.Join(c.dir, "fairyc_exports.lib"))
	return dll, lib, err
}
