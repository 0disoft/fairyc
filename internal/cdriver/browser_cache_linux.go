package cdriver

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// The frozen distribution has a fixed sysroot and versioned LLVM tools.
// Unknown wrappers, external search paths and dynamic configuration bypass reuse.
func (p BrowserPlan) browserSDK(ctx context.Context) ([32]byte, bool) {
	var zero [32]byte
	h := sha256.New()
	compiler, err := exec.LookPath(p.Compiler)
	if err != nil {
		return zero, false
	}
	compiler, err = filepath.EvalSymlinks(compiler)
	if err != nil || !filepath.IsAbs(compiler) || filepath.Base(compiler) != "emcc" {
		return zero, false
	}
	sdk := filepath.Dir(compiler)
	config := filepath.Join(sdk, ".emscripten")
	data, err := os.ReadFile(config)
	if err != nil {
		return zero, false
	}
	settings := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if strings.TrimSpace(line) == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return zero, false
		}
		k = strings.TrimSpace(k)
		switch k {
		case "LLVM_ROOT", "BINARYEN_ROOT", "NODE_JS", "LLVM_ADD_VERSION", "CLANG_ADD_VERSION", "FROZEN_CACHE", "CLOSURE_COMPILER":
		default:
			return zero, false
		}
		settings[k] = strings.Trim(strings.TrimSpace(v), "'\"")
	}
	major := settings["LLVM_ADD_VERSION"]
	n, parseErr := strconv.Atoi(major)
	if settings["FROZEN_CACHE"] != "True" || parseErr != nil || n < 1 || strconv.Itoa(n) != major || settings["CLANG_ADD_VERSION"] != major {
		return zero, false
	}
	for _, entry := range os.Environ() {
		k, v, _ := strings.Cut(entry, "=")
		switch k {
		case "EM_LLVM_ROOT", "EM_BINARYEN_ROOT", "EM_NODE_JS":
			settings[k[3:]] = v
		case "PATH", "LD_LIBRARY_PATH", "NODE_PATH", "SOURCE_DATE_EPOCH":
			fmt.Fprintf(h, "%q\n", entry)
		case "CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "LIBRARY_PATH", "LD_PRELOAD", "NODE_OPTIONS", "PYTHON", "CFLAGS", "LDFLAGS", "COMPILER_PATH", "SDKROOT":
			return zero, false
		default:
			if strings.HasPrefix(k, "EM_") || strings.HasPrefix(k, "EMCC_") || strings.HasPrefix(k, "EMSDK") || strings.HasPrefix(k, "BINARYEN_") || strings.HasPrefix(k, "LLVM_") || strings.HasPrefix(k, "CLANG_") {
				return zero, false
			}
		}
	}
	llvm, bin := settings["LLVM_ROOT"], settings["BINARYEN_ROOT"]
	verifier, err := exec.LookPath(p.Verifier)
	if err != nil {
		return zero, false
	}
	self, err := os.Executable()
	if err != nil {
		return zero, false
	}
	interpreter, err := exec.LookPath("python3")
	if err != nil {
		return zero, false
	}
	files := []string{self, compiler, config, verifier, interpreter, settings["NODE_JS"], filepath.Join(sdk, "emcc.py"), filepath.Join(sdk, "emscripten-version.txt")}
	for _, name := range []string{"clang-" + major, "wasm-ld-" + major, "llvm-ar-" + major, "llvm-nm-" + major} {
		files = append(files, filepath.Join(llvm, name))
	}
	for _, name := range []string{"wasm-opt", "wasm-emscripten-finalize"} {
		files = append(files, filepath.Join(bin, "bin", name))
	}
	trees := []string{filepath.Join(sdk, "cache", "sysroot"), filepath.Join(sdk, "cache", "symbol_lists"), filepath.Join(sdk, "tools"), filepath.Join(sdk, "src"), filepath.Join(llvm, "../lib/llvm-"+major+"/lib/clang/"+major+"/include")}
	for _, dir := range append(filepath.SplitList(os.Getenv("LD_LIBRARY_PATH")), filepath.SplitList(os.Getenv("NODE_PATH"))...) {
		if !filepath.IsAbs(dir) {
			return zero, false
		}
		trees = append(trees, dir)
	}
	// Linux change times catch same-size rewrites even if mtime is restored.
	// Avoid reading gigabytes of immutable system archives on every check.
	remaining := 20000
	stamp := func(path string) error {
		remaining--
		if remaining < 0 {
			return fs.ErrInvalid
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !filepath.IsAbs(path) {
			return fs.ErrInvalid
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || !info.Mode().IsRegular() {
			return fs.ErrInvalid
		}
		fmt.Fprintf(h, "%q %d %d %d %d %d\n", path, st.Dev, st.Ino, st.Size, st.Ctim.Sec, st.Ctim.Nsec)
		return nil
	}
	for _, name := range files {
		if stamp(name) != nil {
			return zero, false
		}
	}
	for _, dir := range trees {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&fs.ModeSymlink != 0 {
				info, err := os.Stat(path)
				if err != nil || info.IsDir() {
					return fs.ErrInvalid
				}
			}
			if d.IsDir() {
				return nil
			}
			return stamp(path)
		})
		if err != nil {
			return zero, false
		}
	}
	copy(zero[:], h.Sum(nil))
	return zero, true
}
