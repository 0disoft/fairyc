package hostlibrary

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Key keeps host libraries separate from executable and run locks.
func Key(release bool) string {
	if release {
		return "x86_64-linux-gnu/host-release"
	}
	return "x86_64-linux-gnu/host-development"
}

// Link actual shared objects even for prepare --dry-run. Hash the exact
// preprocessed units consumed by GCC, including transitive system headers.
func (p *Project) Build(parent context.Context, release bool) ([]byte, string, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return nil, "", fmt.Errorf("host libraries require Linux AMD64 GCC")
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "fairyc-host-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	cc, err := exec.LookPath("gcc")
	if err != nil {
		return nil, "", err
	}
	binary, err := os.ReadFile(cc)
	if err != nil {
		return nil, "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%x\n", Key(release), sha256.Sum256(binary))
	write := func(name string, b []byte) error {
		fmt.Fprintf(h, "%s %x\n", name, sha256.Sum256(b))
		return os.WriteFile(filepath.Join(dir, name), b, 0600)
	}
	for _, name := range slices.Sorted(maps.Keys(p.files)) {
		if err := write(name, p.files[name]); err != nil {
			return nil, "", err
		}
	}
	version := ""
	if p.profile == "brownie-abi5" {
		version = "BROWNIE_5"
	}
	script := version + " { global: " + strings.Join(p.symbols, "; ") + "; local: *; };\n"
	if err := write("exports.map", []byte(script)); err != nil {
		return nil, "", err
	}
	run := func(args ...string) error {
		fmt.Fprintf(h, "%q\n", args)
		cmd := exec.CommandContext(ctx, cc, args...)
		cmd.Dir = dir
		if log, err := cmd.CombinedOutput(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("host library %s: %w: %s", args[len(args)-1], err, log)
		}
		return nil
	}
	opt := "-O0"
	if release {
		opt = "-O2"
	}
	flags := []string{"-std=gnu11", "-D_GNU_SOURCE", opt, "-fPIC", "-pthread", "-ffunction-sections", "-fdata-sections"}
	link := []string{"-shared", "-pthread", "-Wl,--gc-sections,-z,defs,--version-script=exports.map"}
	if p.profile == "brownie-abi5" {
		link = append(link, "-Wl,-soname,libbrownie.so.5")
	}
	for _, symbol := range slices.Concat(p.imports, p.symbols) {
		link = append(link, "-Wl,--require-defined="+symbol)
	}
	for i, name := range append([]string{"engine.c"}, p.sources...) {
		unit := fmt.Sprintf("unit%d.i", i)
		if err := run(append(flags, "-E", name, "-o", unit)...); err != nil {
			return nil, "", err
		}
		b, err := os.ReadFile(filepath.Join(dir, unit))
		if err != nil {
			return nil, "", err
		}
		fmt.Fprintf(h, "%x\n", sha256.Sum256(b))
		obj := fmt.Sprintf("unit%d.o", i)
		if err := run(append(flags, "-c", unit, "-o", obj)...); err != nil {
			return nil, "", err
		}
		link = append(link, obj)
	}
	if err := run(append(link, "-o", "library.so")...); err != nil {
		return nil, "", err
	}
	image, err := os.ReadFile(filepath.Join(dir, "library.so"))
	if err != nil {
		return nil, "", err
	}
	h.Write(image)
	return image, fmt.Sprintf("%x", h.Sum(nil)), nil
}
