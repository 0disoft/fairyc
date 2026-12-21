package cdriver

import (
	"bytes"
	"context"
	"github.com/0disoft/fairyc/internal/cbackend"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserCacheLifecycle(t *testing.T) {
	root := t.TempDir()
	sdk := filepath.Join(root, "sdk")
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"sdk/emcc.py", "sdk/emscripten-version.txt", "sdk/tools/t", "sdk/src/js", "sdk/cache/sysroot/include/a.h", "sdk/cache/symbol_lists/a", "lib/llvm-19/lib/clang/19/include/header", "bin/clang-19", "bin/wasm-ld-19", "bin/llvm-ar-19", "bin/llvm-nm-19", "bin/wasm-opt", "bin/wasm-emscripten-finalize", "bin/python3"} {
		write(name, "A")
	}
	write("sdk/.emscripten", "FROZEN_CACHE = True\nCLANG_ADD_VERSION = '19'\nLLVM_ADD_VERSION = '19'\n")
	write("sdk/emcc", `#!/bin/sh
if [ "$1" = "--version" ]; then
 echo version >> "$LOG"
 echo "shared:INFO: (Emscripten: Running sanity checks)" >&2
 echo 'emcc 3.1.69'
else
 echo link >> "$LOG"
 echo module > fairyc.wasm
fi
`)
	write("bin/node", `#!/bin/sh
echo verify >> "$LOG"
grep -q inspectChecked fairyc.mjs && grep -qx module fairyc.wasm
`)
	for _, pair := range os.Environ() {
		k, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(k, "EM") || strings.HasPrefix(k, "LLVM_") || strings.HasPrefix(k, "BINARYEN_") || strings.HasPrefix(k, "CLANG_") || strings.Contains(" CPATH C_INCLUDE_PATH CPLUS_INCLUDE_PATH LIBRARY_PATH LD_PRELOAD NODE_OPTIONS PYTHON CFLAGS LDFLAGS COMPILER_PATH SDKROOT ", " "+k+" ") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("XDG_CACHE_HOME", root)
	t.Setenv("PATH", sdk+":"+root+"/bin:/usr/bin:/bin")
	t.Setenv("LD_LIBRARY_PATH", "")
	t.Setenv("NODE_PATH", "")
	t.Setenv("EM_LLVM_ROOT", root+"/bin")
	t.Setenv("EM_BINARYEN_ROOT", root)
	t.Setenv("EM_NODE_JS", root+"/bin/node")
	t.Setenv("LOG", root+"/log")
	p := PlanBrowserLibrary(cbackend.CABILibrary{Source: "source", Header: "header", Browser: cbackend.BrowserProfiles()[0]}, false)
	ctx := context.Background()
	run := func(status string, links, checks int) {
		t.Helper()
		write("log", "")
		lib, m, err := p.BuildBrowserLibraryCached(ctx)
		if err != nil || m.Status != status || m.Links != links || m.Verifications != checks || m.Probes != 1 || status != "bypass" && m.Bytes == 0 || string(lib.Files["fairyc.wasm"]) != "module\n" {
			t.Fatal(m, err)
		}
		log, err := os.ReadFile(root + "/log")
		if err != nil || bytes.Count(log, []byte("link\n")) != links || bytes.Count(log, []byte("version\n")) != 1 || bytes.Count(log, []byte("verify\n")) != checks {
			t.Fatal(string(log), err)
		}
	}
	run("miss", 1, 1)
	run("hit", 0, 1)
	p.library.Header += "changed"
	run("miss", 1, 1)
	write("sdk/cache/sysroot/include/a.h", "B")
	run("miss", 1, 1)
	write("bin/wasm-ld-19", "B")
	run("miss", 1, 1)
	p.Arguments[1] = "-O2"
	run("miss", 1, 1)
	p.EnableBindings()
	run("miss", 1, 1)
	run("hit", 0, 1)
	cache := p.openBrowserCache(ctx, "emcc 3.1.69\n")
	if cache == nil {
		t.Fatal("missing cache")
	}
	defer cache.root.Close()
	files, _ := cache.read()
	if files == nil {
		t.Fatal("cannot read slot")
	}
	files["fairyc.wasm"] = []byte("damaged")
	if cache.store(files) == 0 {
		t.Fatal("cannot replace slot")
	}
	run("miss", 1, 2)
	if err := cache.root.WriteFile(cache.name, []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	run("miss", 1, 1)
	run("hit", 0, 1)
	t.Setenv("EMCC_CFLAGS", "-DOTHER")
	run("bypass", 1, 1)
}
