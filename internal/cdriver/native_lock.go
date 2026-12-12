package cdriver

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// NativeLock is filled by an uncached compile and link before publication.
// It covers link-time files, not the dynamic loader's future choices.
type NativeLock struct {
	Inputs, Expected, Digest string
}

func (l *NativeLock) capture(ctx context.Context, tc Toolchain, dir string, flags, libraries []string, units int) error {
	if tc.Name != "gcc" {
		return fmt.Errorf("native lock requires GCC")
	}
	h := sha256.New()
	fmt.Fprintf(h, "native-v1 %q %q %q %q %q\n", tc, l.Inputs, strings.ReplaceAll(fmt.Sprint(flags), dir, "$build"), libraries, tc.Libc)
	seen := map[string]bool{}
	add := func(name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !filepath.IsAbs(name) {
			return fmt.Errorf("unresolved native input %q", name)
		}
		name = filepath.Clean(name)
		if seen[name] {
			return nil
		}
		seen[name] = true
		info, err := os.Stat(name)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 512<<20 {
			return fmt.Errorf("invalid native lock input %q", name)
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		digest := sha256.New()
		if _, err = io.CopyN(digest, f, info.Size()); err != nil {
			return err
		}
		fmt.Fprintf(h, "%q %x\n", strings.Replace(name, dir+"/", "$build/", 1), digest.Sum(nil))
		return nil
	}
	if err := add(tc.Path); err != nil {
		return err
	}
	for _, tool := range []string{"cc1", "as", "collect2", "ld", "liblto_plugin.so"} {
		path, err := runBoundedContext(ctx, commandTimeout, tc.Path, "-print-prog-name="+tool)
		if err != nil {
			return err
		}
		path = strings.TrimSpace(path)
		if path == tool {
			path, err = exec.LookPath(tool)
			if err != nil {
				return err
			}
		}
		if err := add(path); err != nil {
			return err
		}
	}
	generated := map[string]bool{"fy_bootstrap.h": true}
	for i := 0; i < units; i++ {
		generated[fmt.Sprintf("part_%d.c", i)] = true
		generated[fmt.Sprintf("part_%d.o", i)] = true
	}
	for i := 0; i <= units; i++ {
		report, target := fmt.Sprintf("part_%d.c.d", i), "fairy"
		if i == units {
			report, target = "link.d", "program"
		}
		data, err := nativeDependencyReport(filepath.Join(dir, report))
		if err != nil {
			return err
		}
		line, _, _ := strings.Cut(strings.ReplaceAll(string(data), "\\\n", " "), "\n")
		deps, ok := strings.CutPrefix(line, target+":")
		if !ok || strings.ContainsAny(deps, "\\$") || len(strings.Fields(deps)) == 0 {
			return fmt.Errorf("unsupported native lock dependency report %q", report)
		}
		for _, path := range strings.Fields(deps) {
			if generated[path] {
				continue
			}
			if !filepath.IsAbs(path) {
				path = filepath.Join(dir, path)
			}
			if err := add(path); err != nil {
				return err
			}
		}
	}
	l.Digest = fmt.Sprintf("%x", h.Sum(nil))
	if l.Expected != "" && l.Expected != l.Digest {
		return fmt.Errorf("native inputs differ from fairy.lock, review changes before running fairyc lock --native")
	}
	return nil
}
