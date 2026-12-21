package cdriver

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/target"
)

const (
	BrowserCompilerVersion = "3.1.69"
	browserMemory          = 16 << 20
	browserStack           = 1 << 20
)

//go:embed browser_loader.mjs
var browserLoader string

//go:embed browser_scalar.mjs
var scalarAPI string

//go:embed browser_frames.mjs
var frameAPI string

//go:embed browser_cells.mjs
var cellAPI string

type BrowserLibrary struct {
	Wasm, Loader, Record []byte
}

func BuildBrowserLibrary(ctx context.Context, library cbackend.CABILibrary, release bool) (BrowserLibrary, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "fairyc-wasm-")
	if err != nil {
		return BrowserLibrary{}, err
	}
	defer os.RemoveAll(dir)
	invoke := func(tool string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, tool, args...)
		cmd.Dir = dir
		cmd.WaitDelay = 3 * time.Second
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w: %s", tool, err, out)
		}
		return string(out), nil
	}
	version, err := invoke("emcc", "--version")
	if err != nil {
		return BrowserLibrary{}, fmt.Errorf("require emcc %s: %w", BrowserCompilerVersion, err)
	}
	if err = CheckBrowserCompiler(version); err != nil {
		return BrowserLibrary{}, err
	}
	if err := writeCABILibraryInputs(dir, library, ""); err != nil {
		return BrowserLibrary{}, err
	}
	opt := "-O1"
	if release {
		opt = "-O2"
	}
	limit, loaderAPI, growth, schema := browserMemory, scalarAPI, "0", "fairyc.browser-library/v1"
	if library.BrowserCells || library.BrowserRuntime {
		loaderAPI += cellAPI
	}
	if library.BrowserFrames {
		limit, loaderAPI, growth, schema = 2*browserMemory, frameAPI, "1", "fairyc.browser-frames/v1"
	}
	args := []string{
		"-std=c11", opt, "--no-entry", "-sSTANDALONE_WASM=1", "-sWASM_BIGINT=1",
		"-sERROR_ON_UNDEFINED_SYMBOLS=1", "-sALLOW_MEMORY_GROWTH=" + growth,
		fmt.Sprintf("-sINITIAL_MEMORY=%d", browserMemory), fmt.Sprintf("-sSTACK_SIZE=%d", browserStack),
		"-sEXPORTED_FUNCTIONS=_" + strings.Join(library.ExportedSymbols, ",_"),
	}
	if library.BrowserFrames {
		args = append(args, fmt.Sprintf("-sMAXIMUM_MEMORY=%d", limit))
	}
	args = append(args, "exports.c")
	if library.BrowserRuntime {
		schema = "fairyc.browser-abi5-runtime/v1"
		if err := os.WriteFile(filepath.Join(dir, "abi5_runtime.c"), []byte(cbackend.ABI5RuntimeSource()), 0600); err != nil {
			return BrowserLibrary{}, err
		}
		args = append(args, "abi5_runtime.c")
	}
	args = append(args, "-o", "fairyc.wasm")
	if _, err := invoke("emcc", args...); err != nil {
		return BrowserLibrary{}, err
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "fairyc.wasm"))
	if err != nil {
		return BrowserLibrary{}, err
	}
	api, err := json.Marshal(library.ExportedSymbols)
	if err != nil {
		return BrowserLibrary{}, err
	}
	loader := []byte(fmt.Sprintf("const api = %s, pages = %d, maxPages = %d;\n%s\n%s", api, browserMemory/65536, limit/65536, browserLoader, loaderAPI))
	if err = os.WriteFile(filepath.Join(dir, "fairyc.mjs"), loader, 0600); err != nil {
		return BrowserLibrary{}, err
	}
	if _, err = invoke("node", "--input-type=module", "-e", `import {inspect} from "./fairyc.mjs";import {readFileSync} from "node:fs";await inspect(readFileSync("fairyc.wasm"));`); err != nil {
		return BrowserLibrary{}, fmt.Errorf("verify browser module: %w", err)
	}
	hashes := map[string]string{}
	for name, data := range map[string][]byte{library.HeaderName(): []byte(library.Header), "exports.c": []byte(library.Source), "fairyc.wasm": wasm, "fairyc.mjs": loader} {
		hashes[name] = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	if library.BrowserRuntime {
		hashes["abi5_runtime.c"] = fmt.Sprintf("%x", sha256.Sum256([]byte(cbackend.ABI5RuntimeSource())))
	}
	metadata := map[string]any{
		"schema": schema, "target": target.Wasm32Emscripten,
		"emcc": BrowserCompilerVersion, "arguments": args, "exports": library.ExportedSymbols,
		"imports": []string{}, "memoryBytes": browserMemory, "stackBytes": browserStack,
		"sha256": hashes,
	}
	if library.BrowserFrames {
		metadata["maximumMemoryBytes"] = limit
	}
	record, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return BrowserLibrary{}, err
	}
	return BrowserLibrary{Wasm: wasm, Loader: loader, Record: append(record, '\n')}, nil
}

// CheckBrowserCompiler pins the layout probe and the linker to one SDK.
func CheckBrowserCompiler(version string) error {
	line, _, _ := strings.Cut(version, "\n")
	if !strings.HasPrefix(line, "emcc ") || !strings.Contains(" "+strings.TrimSpace(line)+" ", " "+BrowserCompilerVersion+" ") {
		return fmt.Errorf("require emcc %s, got %s", BrowserCompilerVersion, line)
	}
	return nil
}
