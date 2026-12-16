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
	"time"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/target"
)

// Keep executable bytes in the private bounded object store. Workspace output
// is always published through the usual atomic publication path.
type LLVMFinal struct {
	key                       packagecache.Key
	tools                     []string
	reports                   []string
	compiler                  buildidentity.Identity
	Recorded                  bool
	RecordReason              string
	conditional               bool
	base                      packagecache.Key
	keys                      []*packagecache.Key
	cpu, scale                bool
	sdk                       []string
	SignatureNS, PreprocessNS int64
	Revalidated               bool
}
type llvmReceipt struct {
	Inputs       []string
	Signature    [32]byte
	Functions    int
	Companions   int
	Image        []byte
	Preprocess   []packagecache.Key
	CPU, Scale   bool
	SDK          []string
	Version      string
	Evidence     []string
	EvidenceHash [32]byte
}

func LookupLLVM(ctx context.Context, workspace []byte, id target.ID, opt LLVMOptions) (*LLVMFinal, LLVMResult, string) {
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
	conditional := false
	if p := opt.Project; p != nil {
		if len(p.PrivateFunctions) > 0 || p.Verified != nil || enc.Encode(p.Config) != nil {
			return nil, empty, "project_policy"
		}
		for _, file := range p.CInputs {
			conditional = conditional || volatileCInput(string(file.Data))
			if volatilePreprocessedInput(string(file.Data)) {
				return nil, empty, "volatile_source"
			}
			fmt.Fprintf(h, "%q %x\n", file.Name, sha256.Sum256(file.Data))
		}
	}
	cache := &LLVMFinal{key: packagecache.Key(h.Sum(nil)), tools: tools, compiler: compiler, conditional: conditional}
	cache.base = cache.key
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
	started := time.Now()
	sig, ok := finalSignature(entry.Inputs)
	cache.SignatureNS = time.Since(started).Nanoseconds()
	if !ok || sig != entry.Signature || len(entry.Image) == 0 || entry.Functions <= 0 {
		store.DeleteIfMatch(record)
		return cache, empty, "native_changed"
	}
	if len(entry.Preprocess) > 0 {
		started = time.Now()
		evidence, valid := finalSignature(entry.Evidence)
		matched := valid && evidence == entry.EvidenceHash && opt.Project == nil && id == target.X8664LinuxGNU
		if matched {
			cache.RecordReason = "header_evidence"
		}
		if !matched {
			matched = entry.matches(ctx, opt, tools[0], id)
		}
		cache.PreprocessNS = time.Since(started).Nanoseconds()
		if !matched {
			return cache, empty, "preprocessor_changed"
		}
		cache.Revalidated = true
		if cache.RecordReason == "" {
			cache.RecordReason = "early_preprocessor_match"
		}
		return cache, LLVMResult{Image: entry.Image, Reused: entry.Functions, CReused: entry.Companions}, "revalidated"
	}
	return cache, LLVMResult{Image: entry.Image, Reused: entry.Functions, CReused: entry.Companions}, "hit"
}

func (c *LLVMFinal) capture(ctx context.Context, dir, driver, version string, p LLVMOptions, r LLVMResult) {
	if c == nil {
		return
	}
	if c.RecordReason != "" {
		return
	}
	files := append(slices.Clone(c.tools), clangInputs(version)...)
	for _, key := range []string{"LIBRARY_PATH", "CPATH", "C_INCLUDE_PATH", "COMPILER_PATH"} {
		for _, dir := range filepath.SplitList(os.Getenv(key)) {
			if !filepath.IsAbs(dir) {
				c.RecordReason = "relative_search_path"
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
		c.RecordReason = "linker_query"
		return
	}
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		path, err = exec.LookPath(path)
		if err != nil {
			c.RecordReason = "linker_path"
			return
		}
	}
	files = append(files, path)
	if p.Project != nil {
		if err := os.Mkdir(filepath.Join(p.Project.Root, "build"), 0755); err != nil && !os.IsExist(err) {
			c.RecordReason = "build_directory"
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
			c.RecordReason = "dependency_report"
			return
		}
		for _, dep := range deps {
			if filepath.Dir(dep) == dir {
				continue
			}
			if !filepath.IsAbs(dep) {
				c.RecordReason = "relative_dependency"
				return
			}
			if report != "link.d" {
				data, err := nativeDependencyReport(dep)
				if err != nil || volatilePreprocessedInput(string(data)) || !c.conditional && volatileCInput(string(data)) {
					c.RecordReason = "volatile_or_unreadable_header"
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
		c.RecordReason = "signature"
		return
	}
	entry := llvmReceipt{Inputs: files, Signature: sig, Functions: r.Compiled + r.Reused, Companions: r.CCompiled + r.CReused, Image: r.Image}
	data, err := json.Marshal(entry)
	if err != nil {
		c.RecordReason = "receipt"
		return
	}
	store, err := openNativeObjectStore("llvm-final-v1", runtimeObjectLimits())
	if err != nil {
		c.RecordReason = "store_unavailable"
		return
	}
	defer store.Close()
	c.Recorded = store.Put(nativeObjectRecord(c.key, data)) == nil
	if c.Recorded {
		c.RecordReason = "stored"
		if c.conditional && c.key != c.base && p.LTO == "" && !p.ProfileGenerate && p.ProfileUse == "" && !p.HostCPU && len(c.keys) == entry.Companions {
			for _, key := range c.keys {
				if *key == (packagecache.Key{}) {
					return
				}
				entry.Preprocess = append(entry.Preprocess, *key)
			}
			if p.Project == nil && len(c.sdk) > 0 && strings.Contains(version, "clang") && !strings.Contains(version, "aarch64") && !strings.Contains(version, "riscv") {
				entry.Evidence = headerEvidence(ctx, c.tools[0], files)
				if hash, ok := finalSignature(entry.Evidence); ok {
					entry.EvidenceHash = hash
				} else {
					entry.Evidence = nil
				}
			}
			entry.SDK = c.sdk
			entry.CPU, entry.Scale, entry.Version = c.cpu, c.scale, version
			if data, e := json.Marshal(entry); e == nil {
				store.Put(nativeObjectRecord(c.base, data))
			}
		}
	} else {
		c.RecordReason = "write_failed"
	}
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

// Conditional includes require fresh preprocessing. Never publish their image
// at the early lookup key. The post-compile key binds every companion object
// and dependency, including newly discovered or shadowed headers.
func (c *LLVMFinal) afterPreprocessing(dir string) []byte {
	h := sha256.New()
	fmt.Fprintf(h, "preprocessed-v1 %x", c.key)
	for _, report := range c.reports {
		deps, err := readGNUDependencies(dir, report, "fairy")
		if err != nil || len(deps) == 0 {
			c.RecordReason = "invalid_companion_report"
			return nil
		}
		for _, dep := range deps {
			data, e := nativeDependencyReport(dep)
			if e != nil || volatilePreprocessedInput(string(data)) {
				c.RecordReason = "volatile_or_unreadable_companion"
				return nil
			}
			c.conditional = c.conditional || volatileCInput(string(data))
			if filepath.Dir(dep) == dir {
				dep = filepath.Base(dep)
			}
			fmt.Fprintf(h, "%q %x", dep, sha256.Sum256(data))
		}
		obj, e := nativeFileHash(filepath.Join(dir, strings.TrimSuffix(report, ".d")+".c.o"))
		if e != nil {
			c.RecordReason = "object_hash"
			return nil
		}
		h.Write(obj[:])
	}
	if !c.conditional {
		return nil
	}
	c.key = packagecache.Key(h.Sum(nil))
	store, e := openNativeObjectStore("llvm-final-v1", runtimeObjectLimits())
	if e != nil {
		return nil
	}
	defer store.Close()
	var entry llvmReceipt
	_, status := lookupNativeObject(store, c.key, func(data []byte) error { return json.Unmarshal(data, &entry) })
	if status != "hit" || len(entry.Image) == 0 {
		return nil
	}
	sig, ok := finalSignature(entry.Inputs)
	if !ok || sig != entry.Signature {
		return nil
	}
	c.Revalidated = true
	c.RecordReason = "conditional_headers_rechecked"
	return entry.Image
}

// Re-run the real preprocessor before lowering. Reconstruct all executable
// arguments from current trusted inputs, never from a cached command line.
func (e llvmReceipt) matches(ctx context.Context, opt LLVMOptions, cc string, id target.ID) bool {
	if id != target.X8664LinuxGNU || e.Version == "" || len(e.Preprocess) != e.Companions || opt.LTO != "" || opt.ProfileGenerate || opt.ProfileUse != "" || opt.HostCPU {
		return false
	}
	dir, err := os.MkdirTemp("", "fairyc-revalidate-*")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	flags := []string{"-O0", "-march=x86-64"}
	if opt.Release {
		flags[0] = "-O3"
	}
	var jobs []llvmJob
	add := func(base string, data []byte, args []string) {
		i := len(jobs)
		jobs = append(jobs, llvmJob{run: func(ctx context.Context) (bool, error) {
			path := filepath.Join(dir, base+".c")
			if err := os.WriteFile(path, data, 0600); err != nil {
				return false, err
			}
			k, ok := companionKey(ctx, cc, e.Version, path, filepath.Join(dir, base+".d"), id, args, data)
			if !ok || k != e.Preprocess[i] {
				return false, fmt.Errorf("changed %s", base)
			}
			return true, nil
		}})
	}
	if len(e.SDK) > 0 {
		support, err := opt.sdkSource(e.SDK)
		if err != nil {
			return false
		}
		add("sdk", []byte(support), flags)
	}
	if e.CPU {
		add("cpu", []byte(cbackend.NativeHardwareSupport(e.Scale)), flags)
	}
	if p := opt.Project; p != nil {
		for i, input := range p.CInputs {
			args := []string{"-std=c11", "-iquote", filepath.Join(p.Root, filepath.Dir(input.Name)), "-I", p.Root}
			add(fmt.Sprintf("companion%d", i), input.Data, append(args, flags...))
		}
	}
	return len(jobs) == len(e.Preprocess) && runLLVMJobs(ctx, jobs, llvmWorkers(opt.Jobs, len(jobs))) == nil
}
