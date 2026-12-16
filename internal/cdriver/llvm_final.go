package cdriver

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/target"
)

// Keep executable bytes in the private bounded object store. Workspace output
// is always published through the usual atomic publication path.
type LLVMFinal struct {
	key      packagecache.Key
	tools    []string
	reports  []string
	compiler buildidentity.Identity
	Recorded bool
}
type llvmReceipt struct {
	Inputs     []string
	Signature  [32]byte
	Functions  int
	Companions int
	Image      []byte
}

func LookupLLVM(workspace []byte, id target.ID, opt LLVMOptions) (*LLVMFinal, LLVMResult, string) {
	var empty LLVMResult
	compiler, err := buildidentity.Current()
	if err != nil {
		return nil, empty, "compiler_identity"
	}
	if opt.ProfileUse != "" && opt.profile == nil {
		return nil, empty, "missing_profile"
	}
	tools := []string{"clang", "ld"}
	if opt.LTO != "" {
		tools[1] = "ld.lld"
	}
	if id == target.AArch64LinuxGNU {
		tools = append(tools, "aarch64-linux-gnu-gcc", "aarch64-linux-gnu-ld")
	}
	if id == target.RISCV64LinuxGNU {
		tools = append(tools, "riscv64-linux-gnu-gcc")
	}
	for i, name := range tools {
		path, err := exec.LookPath(name)
		if err != nil || !filepath.IsAbs(path) {
			return nil, empty, "tool_identity"
		}
		tools[i] = path
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	if enc.Encode([]any{"llvm-final-v1", "ownership-v1", hardware.Revision, workspace, id, opt.Release, opt.HostCPU, opt.LTO, opt.ProfileGenerate, opt.ProfileUse != "", sha256.Sum256(opt.profile), compiler, tools, canonicalRuntimeEnvironment(os.Environ())}) != nil {
		return nil, empty, "identity"
	}
	if p := opt.Project; p != nil {
		if len(p.PrivateFunctions) > 0 || p.Verified != nil || enc.Encode(p.Config) != nil {
			return nil, empty, "project_policy"
		}
		for _, file := range p.CInputs {
			if volatileCInput(string(file.Data)) {
				return nil, empty, "volatile_source"
			}
			fmt.Fprintf(h, "%q %x\n", file.Name, sha256.Sum256(file.Data))
		}
	}
	cache := &LLVMFinal{key: packagecache.Key(h.Sum(nil)), tools: tools, compiler: compiler}
	store, err := openNativeObjectStore("llvm-final-v1", runtimeObjectLimits())
	if err != nil {
		return nil, empty, "store_unavailable"
	}
	defer store.Close()
	var entry llvmReceipt
	record, status := lookupNativeObject(store, cache.key, func(data []byte) error { return json.Unmarshal(data, &entry) })
	if status != "hit" {
		return cache, empty, status
	}
	sig, ok := finalSignature(entry.Inputs)
	if !ok || sig != entry.Signature || len(entry.Image) == 0 || entry.Functions <= 0 {
		store.DeleteIfMatch(record)
		return cache, empty, "native_changed"
	}
	return nil, LLVMResult{Image: entry.Image, Reused: entry.Functions, CReused: entry.Companions}, "hit"
}

func (c *LLVMFinal) capture(ctx context.Context, dir, driver, version string, p LLVMOptions, r LLVMResult) {
	if c == nil {
		return
	}
	files := append(slices.Clone(c.tools), clangInputs(version)...)
	for _, key := range []string{"LIBRARY_PATH", "CPATH", "C_INCLUDE_PATH", "COMPILER_PATH"} {
		for _, dir := range filepath.SplitList(os.Getenv(key)) {
			if !filepath.IsAbs(dir) {
				return
			}
			files = append(files, dir)
		}
	}
	linker := "ld"
	if p.LTO != "" {
		linker = "ld.lld"
	}
	path, err := runBoundedContext(ctx, commandTimeout, driver, "-print-prog-name="+linker)
	if err != nil {
		return
	}
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		path, err = exec.LookPath(path)
		if err != nil {
			return
		}
	}
	files = append(files, path)
	if p.Project != nil {
		if err := os.Mkdir(filepath.Join(p.Project.Root, "build"), 0755); err != nil && !os.IsExist(err) {
			return
		}
		files = append(files, p.Project.Root)
		for _, f := range p.Project.CInputs {
			files = append(files, filepath.Join(p.Project.Root, filepath.Dir(f.Name)))
		}
	}

	for _, report := range append(c.reports, "link.d") {
		targetName := "fairy"
		if report == "link.d" {
			targetName = filepath.Join(dir, "program")
		}
		deps, err := readGNUDependencies(dir, report, targetName)
		if err != nil {
			return
		}
		for _, dep := range deps {
			if filepath.Dir(dep) == dir {
				continue
			}
			if !filepath.IsAbs(dep) {
				return
			}
			if report != "link.d" {
				data, err := nativeDependencyReport(dep)
				if err != nil || volatileCInput(string(data)) {
					return
				}
			}
			files = append(files, dep, filepath.Dir(dep))
		}
	}
	slices.Sort(files)
	files = slices.Compact(files)
	sig, ok := finalSignature(files)
	if !ok {
		return
	}
	data, err := json.Marshal(llvmReceipt{files, sig, r.Compiled + r.Reused, r.CCompiled + r.CReused, r.Image})
	if err != nil {
		return
	}
	store, err := openNativeObjectStore("llvm-final-v1", runtimeObjectLimits())
	if err != nil {
		return
	}
	defer store.Close()
	c.Recorded = store.Put(nativeObjectRecord(c.key, data)) == nil
}

type llvmUnits struct {
	*packagecache.DiskStore
	compiler buildidentity.Identity
}

func clangInputs(version string) []string {
	for line := range strings.SplitSeq(version, "\n") {
		if path, ok := strings.CutPrefix(line, "InstalledDir: "); ok {
			return []string{filepath.Join(path, "clang")}
		}
	}
	return nil
}
func (c *LLVMFinal) OpenUnits() *llvmUnits {
	if c == nil {
		return nil
	}
	id := c.compiler
	limits := runtimeObjectLimits()
	limits.MaxEntries = 2048
	store, err := openNativeObjectStore("llvm-units-v1", limits)
	if err != nil {
		return nil
	}
	return &llvmUnits{store, id}
}
func (c *llvmUnits) key(key [32]byte) packagecache.Key {
	return sha256.Sum256(append(c.compiler[:], key[:]...))
}
func (c *llvmUnits) Lookup(key [32]byte) (llvmbackend.Unit, bool) {
	var u llvmbackend.Unit
	_, s := lookupNativeObject(c.DiskStore, c.key(key), func(data []byte) error { return json.Unmarshal(data, &u) })
	return u, s == "hit"
}
func (c *llvmUnits) Save(key [32]byte, u llvmbackend.Unit) {
	if data, err := json.Marshal(u); err == nil {
		_ = c.Put(nativeObjectRecord(c.key(key), data))
	}
}
