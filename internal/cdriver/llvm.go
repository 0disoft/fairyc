package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cruntime"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/target"
)

// LLVMOptions selects the direct IR driver. CacheDir is an optional
// user-private object store, separate from the workspace's C build cache.
type LLVMOptions struct {
	rv64Kernel       bool
	SDKSource        func([]string) (string, error)
	PrivateHeader    string
	LTO, ProfileUse  string
	ProfileGenerate  bool
	profile          []byte
	Jobs             int
	Final            *LLVMFinal
	Project          *linuxbuild.Project
	Release, HostCPU bool
	CacheDir         string
}

func (o LLVMOptions) sdkSource(names []string) (string, error) {
	if o.SDKSource == nil {
		return "", fmt.Errorf("missing LLVM SDK source provider")
	}
	return o.SDKSource(names)
}

type LLVMResult struct {
	ObjectCompiles    int
	CReused, Workers  int
	CWorkNS, IRWorkNS int64
	CompileNS, LinkNS int64
	CCompiled, Links  int
	Image             []byte
	Compiled, Reused  int
	Functions         []FunctionInfo
}
type FunctionInfo struct {
	ProvenBounds, ProvenLoans, DirectDrops, Promoted, ReusedLoads int
	Machine                                                       *MachineInfo
	VectorDetails                                                 []VectorRemark
	Layouts                                                       []hir.Type
	Bounds                                                        int
	RemainingBounds                                               *int
	VectorRemarks                                                 []string
	Inlined                                                       []string
	Name, Source, Symbol                                          string
	CodeBytes                                                     uint64
	StackBytes                                                    *int
	LocalSlots, Blocks, CheckedBranches                           int
	VectorInstructions                                            []string
}

func LLVM(ctx context.Context, m llvmbackend.Module, mode string, opt LLVMOptions) (LLVMResult, error) {
	var r LLVMResult
	bare := target.Freestanding(m.Target)
	rv := m.Target == target.RISCV64LinuxGNU || m.Target == target.RISCV64NoneELF
	arm := m.Target == target.AArch64LinuxGNU
	if runtime.GOOS != "linux" || (!arm && !rv && (runtime.GOARCH != "amd64" || !target.SysVAMD64(m.Target))) || (arm || rv || bare) && opt.HostCPU {
		return r, fmt.Errorf("unsupported LLVM host/target combination")
	}
	cc, err := exec.LookPath("clang")
	if err != nil {
		return r, err
	}
	dir, err := os.MkdirTemp("", "fairyc-llvm-*")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(dir)
	var flags []string
	if opt.Release {
		flags = append(flags, "-O3")
	} else {
		flags = append(flags, "-O0")
	}
	if rv {
		if opt.rv64Kernel {
			flags = append(flags, rv64KernelFlags...)
		} else {
			flags = append(flags, "-march=rv64gc", "-mabi=lp64d")
		}
	} else if arm {
		flags = append(flags, "-march=armv8-a")
	} else if opt.HostCPU {
		flags = append(flags, "-march=native")
	} else {
		flags = append(flags, "-march=x86-64")
		if bare {
			flags = append(flags, "-mno-red-zone", "-ffunction-sections", "-fno-unwind-tables", "-fno-asynchronous-unwind-tables")
		}
	}
	crossLTO := (arm || rv) && opt.LTO != ""
	if crossLTO {
		if _, e := exec.LookPath("ld.lld"); e != nil {
			return r, fmt.Errorf("cross LTO requires ld.lld: %w", e)
		}
	}
	companionFlags := append([]string(nil), flags...)
	var linkFlags []string
	if opt.LTO != "" {
		if opt.LTO != "thin" && opt.LTO != "full" {
			return r, fmt.Errorf("unknown LTO mode")
		}
		flags = append(flags, "-flto="+opt.LTO)
		if !crossLTO {
			linkFlags = append(linkFlags, "-fuse-ld=lld", "-flto="+opt.LTO, "-O3")
		}
	}
	// Snapshot the profile once. Digest the bytes, not the temporary filename.
	keyFlags := strings.Join(flags, "\x00")
	if opt.ProfileGenerate {
		flags = append(flags, "-fprofile-generate")
		linkFlags = append(linkFlags, "-fprofile-generate")
		keyFlags += "\x00generate"
	} else if opt.ProfileUse != "" {
		if err := opt.SnapshotProfile(); err != nil {
			return r, err
		}
		profile := opt.profile
		path := filepath.Join(dir, "input.profdata")
		if err = os.WriteFile(path, profile, 0600); err != nil {
			return r, err
		}
		flags = append(flags, "-fprofile-use="+path, "-Werror=profile-instr-out-of-date", "-Werror=profile-instr-unprofiled")
		keyFlags += fmt.Sprintf("\x00use:%x", sha256.Sum256(profile))
	}
	compile := func(ctx context.Context, ir, path string, extra ...string) error {
		// Keep private function profile identities stable across temporary directories.
		if opt.ProfileGenerate || opt.ProfileUse != "" {
			ir = "source_filename = \"fairyc.native\"\n" + ir
		}
		src := path + ".ll"
		if err := os.WriteFile(src, []byte(ir), 0600); err != nil {
			return err
		}
		argv := append([]string{"--target=" + string(m.Target), "-x", "ir", "-Wno-override-module"}, flags...)
		argv = append(argv, extra...)
		_, err := runBoundedContext(ctx, commandTimeout, cc, append(argv, src, "-o", path)...)
		return err
	}
	obj := filepath.Join(dir, "unit.o")
	if mode == "--asm" || mode == "inspect" {
		ir := m.IR(m.Units)
		asm := filepath.Join(dir, "unit.s")
		if err := compile(ctx, ir, asm, "-S"); err != nil {
			return r, err
		}
		r.Image, err = readArtifact(asm)
		if err != nil || mode == "--asm" {
			return r, err
		}
		if err := compile(ctx, ir, obj, "-c", "-fstack-usage", "-fsave-optimization-record", "-foptimization-record-passes=inline|loop-vectorize|slp-vectorizer"); err != nil {
			return r, err
		}
		optimized := filepath.Join(dir, "optimized.ll")
		if err := compile(ctx, ir, optimized, "-S", "-emit-llvm"); err != nil {
			return r, err
		}
		data, err := readArtifact(optimized)
		if err != nil {
			return r, err
		}
		r.Functions, err = inspectLLVM(m, obj, string(r.Image), string(data))
		return r, err
	}
	if mode != "build" {
		return r, fmt.Errorf("unknown LLVM action %s", mode)
	}
	if bare {
		started := time.Now()
		if opt.CacheDir != "" {
			return r, fmt.Errorf("freestanding object build requires whole-module compilation")
		}
		if err := compile(ctx, m.IR(m.Units), obj, "-c", "-ffreestanding"); err != nil {
			return r, err
		}
		r.Image, err = readArtifact(obj)
		if err != nil {
			return r, err
		}
		f, err := elf.NewFile(bytes.NewReader(r.Image))
		if err != nil {
			return r, err
		}
		defer f.Close()
		machine := elf.EM_RISCV
		if m.Target == target.X8664NoneELF {
			machine = elf.EM_X86_64
		}
		if f.Machine != machine || f.Type != elf.ET_REL || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
			return r, fmt.Errorf("invalid %s relocatable object", m.Target)
		}
		symbols, err := f.Symbols()
		if err != nil {
			return r, err
		}
		for _, sym := range symbols {
			if sym.Section == elf.SHN_UNDEF && sym.Name != "" && !m.HasBoardImport(sym.Name) {
				return r, fmt.Errorf("freestanding object requires external symbol %s", sym.Name)
			}
		}
		r.Compiled = len(m.Units)
		r.ObjectCompiles = 1
		r.Workers = 1
		r.CompileNS = time.Since(started).Nanoseconds()
		r.IRWorkNS = r.CompileNS
		return r, nil
	}
	started := time.Now()
	var version string
	var objects []string
	var jobs []llvmJob
	if opt.CacheDir == "" {
		jobs = append(jobs, llvmJob{run: func(ctx context.Context) (bool, error) { return false, compile(ctx, m.IR(m.Units), obj, "-c") }})
		objects = append(objects, obj)
		r.Compiled = len(m.Units)
		r.ObjectCompiles = 1
	} else {
		if opt.HostCPU {
			return r, fmt.Errorf("function caching requires a baseline CPU")
		}
		version, err = runBoundedContext(ctx, commandTimeout, cc, "--version")
		if err != nil {
			return r, err
		}
		if err := os.MkdirAll(opt.CacheDir, 0700); err != nil {
			return r, err
		}
		identity, _ := finalSignature(append([]string{cc}, clangInputs(version)...))
		versionKey := fmt.Sprintf("%s%x%q", version, identity, canonicalRuntimeEnvironment(os.Environ()))
		for i, group := range llvmGroups(m.Units) {
			if err := ctx.Err(); err != nil {
				return r, err
			}
			path := filepath.Join(dir, fmt.Sprintf("%d.o", i))
			objects = append(objects, path)
			jobs = append(jobs, llvmJob{units: len(group), run: func(ctx context.Context) (bool, error) {
				ir := m.IR(group)
				key := fmt.Sprintf("%x", sha256.Sum256([]byte(cc+"\x00"+versionKey+"\x00"+keyFlags+"\x00"+ir)))
				cache := filepath.Join(opt.CacheDir, key)
				if data, err := readArtifact(cache); err == nil && len(data) > sha256.Size {
					payload := data[sha256.Size:]
					sum := sha256.Sum256(payload)
					if bytes.Equal(data[:sha256.Size], sum[:]) {
						return true, os.WriteFile(path, payload, 0600)
					}
				}
				if err := compile(ctx, ir, path, "-c"); err != nil {
					return false, err
				}
				data, err := readArtifact(path)
				if err != nil {
					return false, err
				}
				return false, saveLLVMObject(cache, data)
			}})
		}
	}
	irObjects := len(objects)
	if crossLTO {
		flags = companionFlags
	}
	profile, _ := target.LinuxProfile(m.Target)
	link := cc
	exe := filepath.Join(dir, "program")
	if arm {
		link = profile.Driver
		objects = append(objects, "-static")
	} else if rv {
		link = profile.Driver
		objects = append(objects, "-static", "-march=rv64gc", "-mabi=lp64d")
	}
	probe, scale := false, false
	for _, unit := range m.Units {
		for symbol := range unit.Declarations {
			if strings.HasPrefix(symbol, "fy_cpu_has_") {
				probe = true
				break
			}
		}
		scale = scale || unit.Declarations["fy_add_sat_even_u8"] != "" || unit.Declarations["fy_lanes_u8"] != "" || unit.Declarations["fy_add_sat_u8"] != "" || unit.Declarations["fy_scale_f32"] != ""
	}
	if opt.Final != nil {
		opt.Final.sdk = m.SDKSymbols
		opt.Final.cpu = probe || scale
		opt.Final.scale = scale
	}
	var verified *verifiedNativeInputs
	addC := func(name, base string, data []byte, args []string) {
		path := filepath.Join(dir, base+".c")
		report := ""
		var capture *packagecache.Key
		if opt.Final != nil {
			capture = new(packagecache.Key)
			opt.Final.keys = append(opt.Final.keys, capture)
			opt.Final.reports = append(opt.Final.reports, base+".d")
			report = filepath.Join(dir, base+".d")
		}
		objects = append(objects, path+".o")
		jobs = append(jobs, llvmJob{companion: true, run: func(ctx context.Context) (bool, error) {
			if verified != nil && strings.HasPrefix(base, "companion") {
				if err := os.WriteFile(path, data, 0600); err != nil {
					return false, err
				}
				dep := path + ".d"
				argv := append(args, "-MD", "-MF", dep, "-MT", "fairy", "-c", path, "-o", path+".o")
				if err := runNativePartitionCommand(ctx, "compile", link, dir, verifiedGNUEnvironment(), argv...); err != nil {
					return false, fmt.Errorf("%s: %w", name, err)
				}
				return false, verified.checkGNUReport(dep, dir, path)
			}
			reused, err := compileCompanion(ctx, capture, link, version, path, report, m.Target, args, data)
			if err != nil {
				return false, fmt.Errorf("%s: %w", name, err)
			}
			return reused, nil
		}})
	}
	if len(m.SDKSymbols) > 0 {
		support, err := opt.sdkSource(m.SDKSymbols)
		if err != nil {
			return r, err
		}
		addC("sdk.c", "sdk", []byte(support), flags)
	}
	if probe || scale {
		addC("cpu.c", "cpu", []byte(cbackend.NativeHardwareSupport(scale)), flags)
	}
	if p := opt.Project; p != nil {
		root := p.Root
		if len(p.PrivateFunctions) > 0 && opt.PrivateHeader == "" {
			return r, fmt.Errorf("missing private header")
		}
		if p.Verified != nil || opt.PrivateHeader != "" {
			if err := os.WriteFile(filepath.Join(dir, "fy_bootstrap.h"), []byte(opt.PrivateHeader), 0600); err != nil {
				return r, err
			}
		}
		if p.Verified != nil {
			if opt.Final != nil {
				return r, fmt.Errorf("verified input requires uncached companions")
			}
			roots, e := verifiedGNUHeaderRoots(ctx, link, dir, verifiedGNUEnvironment())
			if e != nil {
				return r, e
			}
			verified, e = stageVerifiedNativeInputs(dir, p.Root, "fy_bootstrap.h", p.Verified, roots)
			if e != nil {
				return r, e
			}
			root = verified.local
		}
		libs, err := p.LibraryArguments()
		if err != nil {
			return r, err
		}
		for i, input := range p.CInputs {
			args := []string{"-std=c11", "-iquote", filepath.Join(root, filepath.Dir(input.Name)), "-I", root}
			addC(input.Name, fmt.Sprintf("companion%d", i), input.Data, append(args, flags...))
		}
		objects = append(objects, libs...)
	}
	if opt.Final != nil {
		objects = append(objects, "-Wl,--dependency-file="+filepath.Join(dir, "link.d"))
	}
	r.Workers = llvmWorkers(opt.Jobs, len(jobs))
	if err := runLLVMJobs(ctx, jobs, r.Workers); err != nil {
		return r, err
	}
	for _, job := range jobs {
		if job.companion {
			r.CWorkNS += job.elapsed
			if job.reused {
				r.CReused++
			} else {
				r.CCompiled++
			}
		} else {
			r.IRWorkNS += job.elapsed
			if opt.CacheDir != "" {
				if job.reused {
					r.Reused += job.units
				} else {
					r.Compiled += job.units
					r.ObjectCompiles++
				}
			}
		}
	}
	r.CompileNS = time.Since(started).Nanoseconds()
	if opt.Final != nil && len(opt.Final.reports) > 0 {
		if image := opt.Final.afterPreprocessing(dir); image != nil {
			r.Image = image
			return r, nil
		}
	}
	started = time.Now()
	if crossLTO {
		merged := filepath.Join(dir, "fairy-lto.o")
		args := append([]string{"-r", "--lto-O3", "-o", merged}, objects[:irObjects]...)
		if _, err := runBoundedContext(ctx, commandTimeout, "ld.lld", args...); err != nil {
			return r, fmt.Errorf("cross LTO: %w", err)
		}
		objects = append([]string{merged}, objects[irObjects:]...)
		r.Links++
	}
	r.Links++
	if _, err := runBoundedContext(ctx, commandTimeout, link, append(append(objects, linkFlags...), "-o", exe)...); err != nil {
		return r, err
	}
	r.LinkNS = time.Since(started).Nanoseconds()
	r.Image, err = readArtifact(exe)
	if err == nil && arm {
		file, e := elf.NewFile(bytes.NewReader(r.Image))
		if e != nil || file.Machine != elf.EM_AARCH64 || file.Class != elf.ELFCLASS64 || file.Type != elf.ET_EXEC {
			return r, fmt.Errorf("invalid AArch64 executable")
		}
	}
	if err == nil && rv {
		err = verifyRV64(r.Image)
	}
	if err == nil {
		opt.Final.capture(ctx, dir, link, version, opt, r)
	}
	return r, err
}
func saveLLVMObject(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".llvm-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	sum := sha256.Sum256(data)
	if _, err = f.Write(sum[:]); err == nil {
		_, err = f.Write(data)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func inspectLLVM(m llvmbackend.Module, obj, asm, optimized string) ([]FunctionInfo, error) {
	file, err := elf.Open(obj)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	symbols, err := file.Symbols()
	if err != nil {
		return nil, err
	}
	sizes := map[string]uint64{}
	for _, s := range symbols {
		if elf.ST_TYPE(s.Info) == elf.STT_FUNC {
			sizes[s.Name] = s.Size
		}
	}
	stack := map[string]*int{}
	data, _ := os.ReadFile(strings.TrimSuffix(obj, ".o") + ".su")
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		var n int
		if _, err := fmt.Sscan(parts[1], &n); err == nil {
			stack[parts[0][strings.LastIndex(parts[0], ":")+1:]] = &n
		}
	}
	machines := machineListings(asm, sizes, m.Target)
	current := ""
	// Count identifiable bounds trap sites. Merging multiple failure
	// statuses into a computed exit value loses the category.
	bounds := map[string]*int{}
	for line := range strings.SplitSeq(optimized, "\n") {
		if strings.HasPrefix(line, "define ") {
			_, tail, _ := strings.Cut(line, "@")
			current, _, _ = strings.Cut(tail, "(")
			bounds[current] = new(int)
		} else if line == "}" {
			current = ""
		} else if current != "" && strings.Contains(line, "call void @_Exit(") {
			_, arg, _ := strings.Cut(line, "@_Exit(")
			arg, _, _ = strings.Cut(arg, ")")
			fields := strings.Fields(arg)
			if len(fields) == 0 {
				bounds[current] = nil
				continue
			}
			code, err := strconv.Atoi(fields[len(fields)-1])
			if err != nil {
				bounds[current] = nil
			} else if code == cruntime.NativeTrapExitBase+1 && bounds[current] != nil {
				*bounds[current]++
			}
		}
	}
	names := map[string]string{}
	for _, u := range m.Units {
		names[u.Symbol] = u.Name
	}
	remarks, _ := os.ReadFile(strings.TrimSuffix(obj, ".o") + ".opt.yaml")
	inline, vectorized, details := optimizationRecords(string(remarks), names)
	var result []FunctionInfo
	for _, u := range m.Units {
		if target.Freestanding(m.Target) {
			bounds[u.Symbol] = nil
		}
		var vectors []string
		if machine := machines[u.Symbol]; machine != nil {
			vectors = machine.vectors
		}
		result = append(result, FunctionInfo{ProvenBounds: u.ProvenBounds, ProvenLoans: u.ProvenLoans, DirectDrops: u.DirectDrops, Promoted: u.Promoted, ReusedLoads: u.ReusedLoads, Machine: machines[u.Symbol], VectorDetails: details[u.Symbol], Layouts: u.Layouts, Bounds: u.Bounds, RemainingBounds: bounds[u.Symbol], VectorRemarks: vectorized[u.Symbol], Inlined: inline[u.Symbol], Name: u.Name, Source: u.Source, Symbol: u.Symbol, CodeBytes: sizes[u.Symbol], StackBytes: stack[u.Symbol], LocalSlots: u.Slots, Blocks: u.Blocks, CheckedBranches: u.Checks, VectorInstructions: vectors})
	}
	return result, nil
}
