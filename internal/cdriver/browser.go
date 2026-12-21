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
	Files map[string][]byte
}

func (p BrowserPlan) BuildBrowserLibrary(ctx context.Context) (BrowserLibrary, error) {
	library := p.library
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
	version, err := invoke(p.Compiler, "--version")
	if err != nil {
		return BrowserLibrary{}, fmt.Errorf("require emcc %s: %w", BrowserCompilerVersion, err)
	}
	if err = CheckBrowserCompiler(version); err != nil {
		return BrowserLibrary{}, err
	}
	if err := writeCABILibraryInputs(dir, library, ""); err != nil {
		return BrowserLibrary{}, err
	}
	if p.runtimeSource != nil {
		if err := os.WriteFile(filepath.Join(dir, "abi5_runtime.c"), p.runtimeSource, 0600); err != nil {
			return BrowserLibrary{}, err
		}
	}
	if _, err := invoke(p.Compiler, p.Arguments...); err != nil {
		return BrowserLibrary{}, err
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "fairyc.wasm"))
	if err != nil {
		return BrowserLibrary{}, err
	}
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
	if err = os.WriteFile(filepath.Join(dir, "fairyc.mjs"), loader, 0600); err != nil {
		return BrowserLibrary{}, err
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
