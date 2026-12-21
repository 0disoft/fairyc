package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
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

//go:embed browser_frames_v2.mjs
var frameV2API string

//go:embed browser_cells.mjs
var cellAPI string

type BrowserLibrary struct {
	Files map[string][]byte
}

func (p BrowserPlan) BuildBrowserLibrary(ctx context.Context) (BrowserLibrary, error) {
	return p.buildBrowserLibrary(ctx, nil)
}

func (p BrowserPlan) BuildBrowserLibraryCached(ctx context.Context) (BrowserLibrary, BrowserCacheMetrics, error) {
	metrics := BrowserCacheMetrics{Status: "bypass"}
	lib, err := p.buildBrowserLibrary(ctx, &metrics)
	return lib, metrics, err
}

func (p BrowserPlan) buildBrowserLibrary(ctx context.Context, metrics *BrowserCacheMetrics) (BrowserLibrary, error) {
	library := p.library
	if p.PlanOnly || library.Browser.Options.BrowserFramesV2 && (metrics != nil || p.bindings) {
		return BrowserLibrary{}, fmt.Errorf("frames-v2 bindings and cache are unavailable")
	}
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
		// emcc can print first-run SDK diagnostics to stderr before its version.
		var diagnostics bytes.Buffer
		cmd.Stderr = &diagnostics
		out, err := cmd.Output()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w: %s%s", tool, err, out, diagnostics.String())
		}
		return string(out), nil
	}
	if metrics != nil {
		metrics.Probes++
	}
	version, err := invoke(p.Compiler, "--version")
	if err != nil {
		return BrowserLibrary{}, fmt.Errorf("require emcc %s: %w", BrowserCompilerVersion, err)
	}
	if err = CheckBrowserCompiler(version); err != nil {
		return BrowserLibrary{}, err
	}
	var cache *browserCache
	if metrics != nil {
		cache = p.openBrowserCache(ctx, version)
		if cache != nil {
			defer cache.root.Close()
			metrics.Status = "miss"
			if files, size := cache.read(); files != nil {
				wasm := files["fairyc.wasm"]
				if err := os.WriteFile(filepath.Join(dir, "fairyc.wasm"), wasm, 0600); err == nil {
					restored, err := p.verifyBrowserLibrary(dir, wasm, invoke, metrics)
					if err == nil && maps.EqualFunc(restored.Files, files, bytes.Equal) && cache.current(ctx, p, version) {
						metrics.Status = "hit"
						metrics.Bytes = size
						return restored, nil
					}
					if err := os.Remove(filepath.Join(dir, "fairyc.wasm")); err != nil {
						return BrowserLibrary{}, err
					}
				}
			}
		}
	}
	if err := writeCABILibraryInputs(dir, library, ""); err != nil {
		return BrowserLibrary{}, err
	}
	if p.runtimeSource != nil {
		if err := os.WriteFile(filepath.Join(dir, "abi5_runtime.c"), p.runtimeSource, 0600); err != nil {
			return BrowserLibrary{}, err
		}
	}
	if metrics != nil {
		metrics.Links++
	}
	if _, err := invoke(p.Compiler, p.Arguments...); err != nil {
		return BrowserLibrary{}, err
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "fairyc.wasm"))
	if err != nil {
		return BrowserLibrary{}, err
	}
	result, err := p.verifyBrowserLibrary(dir, wasm, invoke, metrics)
	if err == nil && cache != nil && cache.current(ctx, p, version) {
		metrics.Bytes = cache.store(result.Files)
	}
	return result, err
}

func (p BrowserPlan) verifyBrowserLibrary(dir string, wasm []byte, invoke func(string, ...string) (string, error), metrics *BrowserCacheMetrics) (BrowserLibrary, error) {
	library := p.library
	api, err := json.Marshal(p.Exports)
	if err != nil {
		return BrowserLibrary{}, err
	}
	loader := []byte(fmt.Sprintf("const api = %s, pages = %d, maxPages = %d;\n%s\n%s", api, p.MemoryBytes/65536, p.MaximumMemoryBytes/65536, browserLoader, p.loaderAPI))
	inspect := "inspect"
	if p.bindings {
		suffix, err := p.checkedLoader(wasm)
		if err != nil {
			return BrowserLibrary{}, err
		}
		loader = append(loader, suffix...)
		inspect = "inspectChecked"
	}
	verifyLoader := loader
	if (library.Browser.Options.BrowserFramesV2 || metrics != nil && metrics.Status != "bypass") && !p.bindings {
		suffix, err := p.checkedLoader(wasm)
		if err != nil {
			return BrowserLibrary{}, err
		}
		verifyLoader = append(bytes.Clone(loader), suffix...)
		inspect = "inspectChecked"
	}
	if err = os.WriteFile(filepath.Join(dir, "fairyc.mjs"), verifyLoader, 0600); err != nil {
		return BrowserLibrary{}, err
	}
	if metrics != nil {
		metrics.Verifications++
	}
	if _, err = invoke(p.Verifier, "--input-type=module", "-e", `import {`+inspect+` as inspect} from "./fairyc.mjs";import {readFileSync} from "node:fs";await inspect(readFileSync("fairyc.wasm"));`); err != nil {
		return BrowserLibrary{}, fmt.Errorf("verify browser module: %w", err)
	}
	files := map[string][]byte{library.HeaderName(): []byte(library.Header), "exports.c": []byte(library.Source), "fairyc.wasm": wasm, "fairyc.mjs": loader}
	if p.runtimeSource != nil {
		files["abi5_runtime.c"] = p.runtimeSource
	}
	hashes := map[string]string{}
	for name, data := range files {
		hashes[name] = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	metadata := map[string]any{
		"schema": p.RecordSchema, "target": p.Target,
		"emcc": p.Emcc, "arguments": p.Arguments, "exports": p.Exports,
		"imports": []string{}, "memoryBytes": p.MemoryBytes, "stackBytes": p.StackBytes, "sha256": hashes,
	}
	if p.MaximumMemoryBytes > p.MemoryBytes {
		metadata["maximumMemoryBytes"] = p.MaximumMemoryBytes
	}
	if p.FrameLayout != nil {
		metadata["frameLayout"] = p.FrameLayout
	}
	record, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return BrowserLibrary{}, err
	}
	files["build.json"] = append(record, '\n')
	if p.bindings {
		if err := p.addBindings(files); err != nil {
			return BrowserLibrary{}, err
		}
	}
	return BrowserLibrary{Files: files}, nil
}

// CheckBrowserCompiler pins the layout probe and the linker to one SDK.
func CheckBrowserCompiler(version string) error {
	line, _, _ := strings.Cut(version, "\n")
	if !strings.HasPrefix(line, "emcc ") || !strings.Contains(" "+strings.TrimSpace(line)+" ", " "+BrowserCompilerVersion+" ") {
		return fmt.Errorf("require emcc %s, got %s", BrowserCompilerVersion, line)
	}
	return nil
}
