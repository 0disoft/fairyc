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
	"sync"
)

// NativeLock is filled from current preprocessing and link reports before publication.
// It covers link-time files, not the dynamic loader's future choices.
type NativeLock struct {
	evidence                 NativeEvidence
	msvc                     *msvcInputs
	Inputs, Expected, Digest string
	tools                    *lockTools
	observed                 *sync.Map // clean header path -> shared, immutable preprocessing digest
	reports                  map[string][]string
	headers                  map[string][32]byte
}

func (l *NativeLock) capture(ctx context.Context, tc Toolchain, dir string, flags, libraries []string, units int) error {
	if tc.Name != "gcc" || !StableBuildPolicy(tc.Target, tc.Name).NativeLock {
		return fmt.Errorf("native lock requires GCC on Linux AMD64; verify sources with fairyc check --locked")
	}
	h := sha256.New()
	fmt.Fprintf(h, "native-v1 %q %q %q %q %q\n", tc, l.Inputs, strings.ReplaceAll(fmt.Sprint(flags), dir, "$build"), libraries, tc.Libc)
	seen := map[string]bool{}
	l.headers = make(map[string][32]byte)
	headers := sha256.New()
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
		digest, ok := l.tools.hashes[name]
		if !ok {
			var err error
			digest, err = nativeFileHash(name)
			if err != nil {
				return err
			}
		}
		if read, ok := l.observed.Load(name); ok {
			prior, err := read.(func() ([32]byte, error))()
			if err != nil || prior != digest {
				return fmt.Errorf("native dependency changed during compilation: %q", name)
			}
		}
		stableName := strings.Replace(name, dir+"/", "$build/", 1)
		fmt.Fprintf(h, "%q %x\n", stableName, digest)
		if strings.HasSuffix(name, ".h") {
			if !withinNativeRoot(dir, name) {
				l.headers[name] = digest
			}
			fmt.Fprintf(headers, "%q %x\n", stableName, digest)
		}
		return nil
	}
	if !l.tools.unchanged() {
		return fmt.Errorf("native toolchain changed during build")
	}
	for _, name := range l.tools.paths {
		if err := add(name); err != nil {
			return err
		}
	}
	generated, reports := partitionReports(units)
	l.reports = make(map[string][]string, len(reports))
	for _, report := range reports {
		target := "fairy"
		if report == "link.d" {
			target = "program"
		}
		deps, err := readGNUDependencies(dir, report, target)
		if err != nil {
			return err
		}
		l.reports[report] = deps
		for _, path := range deps {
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
	l.evidence.Tools = l.tools.key
	copy(l.evidence.Headers[:], headers.Sum(nil))
	l.Digest = fmt.Sprintf("%x", h.Sum(nil))
	if l.Expected != "" && l.Expected != l.Digest {
		return fmt.Errorf("native inputs differ from fairy.lock, review changes before running fairyc lock --native")
	}
	return nil
}

// Keep dependency order identical to native-v1, including the final link.
func partitionReports(units int) (map[string]bool, []string) {
	generated := map[string]bool{"fy_bootstrap.h": true}
	reports := make([]string, 0, units+1)
	for i := 0; i < units; i++ {
		base := fmt.Sprintf("part_%d", i)
		generated[base+".c"] = true
		generated[base+".o"] = true
		reports = append(reports, base+".c.d")
	}
	return generated, append(reports, "link.d")
}

func readGNUDependencies(dir, report, target string) ([]string, error) {
	data, err := nativeDependencyReport(filepath.Join(dir, report))
	if err != nil {
		return nil, err
	}
	line, _, _ := strings.Cut(strings.ReplaceAll(string(data), "\\\n", " "), "\n")
	deps, ok := strings.CutPrefix(line, target+":")
	fields := strings.Fields(deps)
	if !ok || strings.ContainsAny(deps, "\\$") || len(fields) == 0 {
		return nil, fmt.Errorf("unsupported native dependency report %q", report)
	}
	return fields, nil
}

// Preprocessing workers often reference the same headers. A fresh read in
// capture still verifies the snapshot after linking.
func (l *NativeLock) headerSnapshot(name string) ([32]byte, error) {
	name = filepath.Clean(name)
	read, loaded := l.observed.Load(name)
	if !loaded {
		read, _ = l.observed.LoadOrStore(name, sync.OnceValues(func() ([32]byte, error) { return nativeFileHash(name) }))
	}
	return read.(func() ([32]byte, error))()
}

func nativeFileHash(name string) ([32]byte, error) {
	var sum [32]byte
	info, err := os.Stat(name)
	if err != nil {
		return sum, err
	}
	if !info.Mode().IsRegular() || info.Size() > 512<<20 {
		return sum, fmt.Errorf("invalid native lock input %q", name)
	}
	f, err := os.Open(name)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.CopyN(h, f, info.Size()); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func gccSubtools(ctx context.Context, gcc string) ([]string, error) {
	var tools []string
	for _, tool := range []string{"cc1", "as", "collect2", "ld", "liblto_plugin.so"} {
		path, err := runBoundedContext(ctx, commandTimeout, gcc, "-print-prog-name="+tool)
		if err != nil {
			return nil, err
		}
		path = strings.TrimSpace(path)
		if path == tool {
			path, err = exec.LookPath(tool)
			if err != nil {
				return nil, err
			}
		}
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("unresolved native tool %q", tool)
		}
		tools = append(tools, path)
	}
	return tools, nil
}

// Immutable after initialization and shared by variants of one lock command. Never persist
// a filesystem stamp in place of the file digests in the lock.
type lockTools struct {
	paths      []string
	hashes     map[string][32]byte
	stamp, key [32]byte
}

func (t *lockTools) unchanged() bool {
	stamp, ok := finalSignature(t.paths)
	return ok && stamp == t.stamp
}

func (l *NativeLock) prepareTools(ctx context.Context, tc Toolchain) error {
	if tc.Name != "gcc" || !StableBuildPolicy(tc.Target, tc.Name).NativeLock {
		return fmt.Errorf("native lock requires GCC on Linux AMD64; verify sources with fairyc check --locked")
	}
	if l.observed == nil {
		l.observed = new(sync.Map)
	}
	if l.tools != nil {
		if l.tools.paths[0] != tc.Path || !l.tools.unchanged() {
			return fmt.Errorf("native toolchain changed between builds")
		}
		return nil
	}
	defer startNativeStep(ctx, "identity")()
	paths, err := gccSubtools(ctx, tc.Path)
	if err != nil {
		return err
	}
	t := &lockTools{paths: append([]string{tc.Path}, paths...), hashes: map[string][32]byte{}}
	stamp, ok := finalSignature(t.paths)
	if !ok {
		return fmt.Errorf("cannot identify native toolchain")
	}
	t.stamp = stamp
	h := sha256.New()
	for _, path := range t.paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.Clean(path)
		hash, err := nativeFileHash(name)
		if err != nil {
			return err
		}
		t.hashes[name] = hash
		fmt.Fprintf(h, "%q %x\n", name, hash)
	}
	copy(t.key[:], h.Sum(nil))
	l.tools = t
	return nil
}
