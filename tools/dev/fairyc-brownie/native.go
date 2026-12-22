package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const nativeDigest = "243f06f6ec73eaf37e4e0e75db93352635183252b0d60e8fcf219ec502485d37"

// Language 24 admission is separate from legacy and signed web inputs.
const migratedDigest = "d2716d8f26ebd278334a49438bf823cbbc807e39d91515960857b3ed6872a5e3"

func native(root, out, profile string) error {
	tmp, err := os.MkdirTemp("", "fairyc-linux-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	digest, err := stage(root, tmp, func(sum string) bool { return sum == nativeDigest || sum == migratedDigest })
	if err != nil {
		return err
	}
	w, err := workspaceloader.Load(tmp)
	if err != nil {
		return err
	}
	input, err := workspacecompiler.Prepare(w)
	if err != nil {
		return err
	}
	r, err := input.Check()
	if err != nil {
		return err
	}
	if !r.Verified {
		return fmt.Errorf("engine verification failed: %v %v", r.Semantic.Diagnostics, r.Semantic.Unsupported)
	}
	id, err := w.RootPackageID()
	if err != nil {
		return err
	}
	engine, err := cbackend.EmitNativeBrownieEngine(r.MIR, hir.QualifiedModulePath(id, ""), r.VerificationCapabilities.Storage == admission.StorageTransfers)
	if err != nil {
		return err
	}
	lock, err := lockfile.FromWorkspace(w)
	if err != nil {
		return err
	}
	bytes, err := lockfile.Marshal(lock)
	if err != nil {
		return err
	}
	actual, err := os.ReadFile(filepath.Join(root, "fairy.lock"))
	if err != nil {
		return err
	}
	if hashNative(actual) != hashNative(bytes) {
		return fmt.Errorf("engine lock differs from verified workspace")
	}
	packages, err := w.SemanticPackages()
	if err != nil {
		return err
	}
	for _, pkg := range packages {
		if pkg.Path != sdkstdlib.PackagePath {
			continue
		}
		key, err := sdkstdlib.CompilationInstance(pkg.Instance, pkg.Version, target.X8664LinuxGNU)
		if err != nil {
			return err
		}
		audit := mir.AuditExecution(r.MIR, hir.QualifiedModulePath(id, "vm::execute"))
		if err := checkObservation(audit, hir.QualifiedModulePath(id, "")); err != nil {
			return err
		}
		return publishNative(out, engine, digest, hashNative(actual), key.String(), profile, audit)
	}
	return fmt.Errorf("missing SDK instance")
}

//go:embed fc5.h
var nativeHeader []byte

//go:embed bridge.c.inc
var nativeBridge string

func hashNative(input []byte) string { return fmt.Sprintf("%x", sha256.Sum256(input)) }

func publishNative(out string, engine cbackend.BrownieEngine, digest, lock, sdk, profile string, audit []mir.ExecutionAudit) error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return fmt.Errorf("native engine requires Linux AMD64")
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return fmt.Errorf("expected new output directory: %s", out)
	}
	dir, err := os.MkdirTemp(filepath.Dir(out), ".fc5-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	write := func(name string, data []byte) error { return os.WriteFile(filepath.Join(dir, name), data, 0600) }
	if err = write("fc5.h", nativeHeader); err != nil {
		return err
	}
	unit := []byte(engine.Source + "\n" + nativeBridge + "\n" + cbackend.ABI5CellRuntimeSource())
	if err = write("private.c", unit); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	opt := "-O2"
	if profile == "native-o0" {
		opt = "-O0"
	}
	flags := []string{"-std=gnu11", opt, "-fstack-usage", "-fPIC", "-ffunction-sections", "-fdata-sections", "-c", "private.c", "-o", "fc5.o"}
	if profile == "reference" {
		flags = append(flags, "-fno-tree-vectorize")
	}
	cmd := exec.CommandContext(ctx, "gcc", flags...)
	cmd.Dir = dir
	if log, e := cmd.CombinedOutput(); e != nil {
		return fmt.Errorf("compile native engine: %w: %s", e, log)
	}
	stack, err := os.ReadFile(filepath.Join(dir, "fc5.su"))
	if err != nil {
		return err
	}
	if err = os.Remove(filepath.Join(dir, "fc5.su")); err != nil {
		return err
	}
	// The cell codec is internal. Leave only the header API globally defined.
	localize := exec.CommandContext(ctx, "objcopy", "-w", "--keep-global-symbol=fc5_*", "fc5.o")
	localize.Dir = dir
	if log, e := localize.CombinedOutput(); e != nil {
		return fmt.Errorf("localize cell helpers: %w: %s", e, log)
	}
	if err = os.Remove(filepath.Join(dir, "private.c")); err != nil {
		return err
	}
	object, err := os.ReadFile(filepath.Join(dir, "fc5.o"))
	if err != nil {
		return err
	}
	revision, modified := "unknown", "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				revision = s.Value
			case "vcs.modified":
				modified = s.Value
			}
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	binary, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	language := 21
	if digest == migratedDigest {
		language = 24
	}
	record := map[string]any{"schema": "fairyc.fc5-native/v1", "adapter": hashNative(binary), "profile": profile, "target": target.X8664LinuxGNU, "revision": revision, "modified": modified,
		"language": language, "sdk": sdk, "runtime": sdkstdlib.RuntimeABI, "engine": digest, "lock": lock,
		"header": hashNative(nativeHeader), "object": hashNative(object), "translationUnit": hashNative(unit),
		"locations": engine.Locations, "stackUsage": string(stack), "executionAudit": audit, "flags": flags, "imports": engine.Imports, "roots": engine.Roots,
		"ownership": "caller-owned, disjoint, call-scoped borrows; frozen image is immutable and address-stable",
		"wordBytes": 8, "eventWords": []string{"low", "high", "fuel", "offset", "error", "detail"}}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	if err = write("fc5.json", append(data, '\n')); err != nil {
		return err
	}
	return os.Rename(dir, out)
}
