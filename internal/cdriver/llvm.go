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
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/target"
)

// LLVMOptions selects the direct IR driver. CacheDir is an optional
// user-private object store, separate from the workspace's C build cache.
type LLVMOptions struct {
	Final            *LLVMFinal
	Project          *linuxbuild.Project
	Release, HostCPU bool
	CacheDir         string
}
type LLVMResult struct {
	CompileNS, LinkNS int64
	CCompiled, Links  int
	Image             []byte
	Compiled, Reused  int
	Functions         []FunctionInfo
}
type FunctionInfo struct {
	Bounds                              int
	RemainingBounds                     *int
	VectorRemarks                       []string
	Inlined                             []string
	Name, Source, Symbol                string
	CodeBytes                           uint64
	StackBytes                          *int
	LocalSlots, Blocks, CheckedBranches int
	VectorInstructions                  []string
}

func LLVM(ctx context.Context, m llvmbackend.Module, mode string, opt LLVMOptions) (LLVMResult, error) {
	var r LLVMResult
	bare := m.Target == target.RISCV64NoneELF
	rv := m.Target == target.RISCV64LinuxGNU || bare
	if runtime.GOOS != "linux" || (!rv && (runtime.GOARCH != "amd64" || m.Target != target.X8664LinuxGNU)) || rv && opt.HostCPU {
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
		flags = append(flags, "-march=rv64gc", "-mabi=lp64d")
	} else if opt.HostCPU {
		flags = append(flags, "-march=native")
	} else {
		flags = append(flags, "-march=x86-64")
	}
	compile := func(ir, path string, extra ...string) error {
		src := filepath.Join(dir, "unit.ll")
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
		if err := compile(ir, asm, "-S"); err != nil {
			return r, err
		}
		r.Image, err = readArtifact(asm)
		if err != nil || mode == "--asm" {
			return r, err
		}
		if err := compile(ir, obj, "-c", "-fstack-usage", "-fsave-optimization-record", "-foptimization-record-passes=inline|loop-vectorize|slp-vectorizer"); err != nil {
			return r, err
		}
		optimized := filepath.Join(dir, "optimized.ll")
		if err := compile(ir, optimized, "-S", "-emit-llvm"); err != nil {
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
		if err := compile(m.IR(m.Units), obj, "-c", "-ffreestanding"); err != nil {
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
		if f.Machine != elf.EM_RISCV || f.Type != elf.ET_REL || f.Class != elf.ELFCLASS64 {
			return r, fmt.Errorf("invalid RV64 relocatable object")
		}
		symbols, err := f.Symbols()
		if err != nil {
			return r, err
		}
		for _, sym := range symbols {
			if sym.Section == elf.SHN_UNDEF && sym.Name != "" {
				return r, fmt.Errorf("freestanding object requires external symbol %s", sym.Name)
			}
		}
		r.Compiled = len(m.Units)
		r.CompileNS = time.Since(started).Nanoseconds()
		return r, nil
	}
	started := time.Now()
	var version string
	var objects []string
	if opt.CacheDir == "" {
		if err := compile(m.IR(m.Units), obj, "-c"); err != nil {
			return r, err
		}
		objects = append(objects, obj)
		r.Compiled = len(m.Units)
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
		for i, u := range m.Units {
			if err := ctx.Err(); err != nil {
				return r, err
			}
			ir := m.IR([]llvmbackend.Unit{u})
			key := fmt.Sprintf("%x", sha256.Sum256([]byte(cc+"\x00"+versionKey+"\x00"+strings.Join(flags, "\x00")+"\x00"+ir)))
			cache := filepath.Join(opt.CacheDir, key)
			path := filepath.Join(dir, fmt.Sprintf("%d.o", i))
			objects = append(objects, path)
			if data, err := readArtifact(cache); err == nil && len(data) > sha256.Size {
				payload := data[sha256.Size:]
				sum := sha256.Sum256(payload)
				if bytes.Equal(data[:sha256.Size], sum[:]) {
					if err := os.WriteFile(path, payload, 0600); err != nil {
						return r, err
					}
					r.Reused++
					continue
				}
			}
			if err := compile(ir, path, "-c"); err != nil {
				return r, err
			}
			r.Compiled++
			data, err := readArtifact(path)
			if err != nil {
				return r, err
			}
			if err := saveLLVMObject(cache, data); err != nil {
				return r, err
			}
		}
	}
	link := cc
	exe := filepath.Join(dir, "program")
	if rv {
		link = "riscv64-linux-gnu-gcc"
		objects = append(objects, "-static", "-march=rv64gc", "-mabi=lp64d")
	}
	probe, scale := false, false
	for _, unit := range m.Units {
		probe = probe || unit.Declarations["fy_cpu_feature"] != ""
		scale = scale || unit.Declarations["fy_scale_f32"] != ""
	}
	if probe || scale {
		source := cbackend.NativeHardwareSupport(scale)
		file := filepath.Join(dir, "cpu.c")
		if err := os.WriteFile(file, []byte(source), 0600); err != nil {
			return r, err
		}
		args := append([]string{}, flags...)
		if opt.Final != nil {
			opt.Final.reports = append(opt.Final.reports, "cpu.d")
			args = append(args, "-MD", "-MT", "fairy", "-MF", filepath.Join(dir, "cpu.d"))
		}
		if _, err := runBoundedContext(ctx, commandTimeout, link, append(args, "-c", file, "-o", file+".o")...); err != nil {
			return r, err
		}
		objects = append(objects, file+".o")
		r.CCompiled++
	}
	if p := opt.Project; p != nil {
		if len(p.PrivateFunctions) > 0 || p.Verified != nil {
			return r, fmt.Errorf("private exports and verified native inputs require the C backend")
		}
		libs, err := p.LibraryArguments()
		if err != nil {
			return r, err
		}
		// C headers are outside the IR object key. Recompile companions on every link.
		for i, input := range p.CInputs {
			path := filepath.Join(dir, fmt.Sprintf("companion%d.c", i))
			if err := os.WriteFile(path, input.Data, 0600); err != nil {
				return r, err
			}
			object := path + ".o"
			args := []string{"-std=c11", "-iquote", filepath.Join(p.Root, filepath.Dir(input.Name)), "-I", p.Root}
			args = append(args, flags...)
			if opt.Final != nil {
				report := fmt.Sprintf("companion%d.d", i)
				opt.Final.reports = append(opt.Final.reports, report)
				args = append(args, "-MD", "-MT", "fairy", "-MF", filepath.Join(dir, report))
			}
			r.CCompiled++
			if _, err := runBoundedContext(ctx, commandTimeout, link, append(args, "-c", path, "-o", object)...); err != nil {
				return r, fmt.Errorf("%s: %w", input.Name, err)
			}
			objects = append(objects, object)
		}
		objects = append(objects, libs...)
	}
	if opt.Final != nil {
		objects = append(objects, "-Wl,--dependency-file="+filepath.Join(dir, "link.d"))
	}
	r.CompileNS = time.Since(started).Nanoseconds()
	started = time.Now()
	r.Links++
	if _, err := runBoundedContext(ctx, commandTimeout, link, append(objects, "-o", exe)...); err != nil {
		return r, err
	}
	r.LinkNS = time.Since(started).Nanoseconds()
	r.Image, err = readArtifact(exe)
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
	vectors := map[string][]string{}
	current := ""
	for _, line := range strings.Split(asm, "\n") {
		if name, _, ok := strings.Cut(line, ":"); ok && sizes[name] > 0 {
			current = name
			continue
		}
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) > 1 && current != "" && (strings.Contains(line, "%xmm") || strings.Contains(line, "%ymm") || strings.Contains(line, "%zmm") || m.Target == target.RISCV64LinuxGNU && strings.HasPrefix(fields[0], "v")) {
			vectors[current] = append(vectors[current], fields[0])
		}
	}
	inline := map[string][]string{}
	vectorized := map[string][]string{}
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
	// Only consume positive, named inline remarks from this compilation.
	remarks, _ := os.ReadFile(strings.TrimSuffix(obj, ".o") + ".opt.yaml")
	for _, record := range strings.Split(string(remarks), "--- ") {
		if !strings.HasPrefix(record, "!Passed") {
			continue
		}
		var event, caller, callee, pass string
		for _, line := range strings.Split(record, "\n") {
			key, v, _ := strings.Cut(strings.TrimSpace(line), ":")
			switch key {
			case "Pass":
				pass = strings.TrimSpace(v)
			case "Name":
				event = strings.TrimSpace(v)
			case "Function":
				caller = strings.TrimSpace(v)
			case "- Callee":
				callee = strings.TrimSpace(v)
			}
		}
		if pass == "loop-vectorize" || pass == "slp-vectorizer" {
			vectorized[caller] = append(vectorized[caller], pass+":"+event)
		}
		if event == "Inlined" && names[callee] != "" {
			inline[caller] = append(inline[caller], names[callee])
		}
	}
	var result []FunctionInfo
	for _, u := range m.Units {
		if m.Target == target.RISCV64NoneELF {
			bounds[u.Symbol] = nil
		}
		result = append(result, FunctionInfo{Bounds: u.Bounds, RemainingBounds: bounds[u.Symbol], VectorRemarks: vectorized[u.Symbol], Inlined: inline[u.Symbol], Name: u.Name, Source: u.Source, Symbol: u.Symbol, CodeBytes: sizes[u.Symbol], StackBytes: stack[u.Symbol], LocalSlots: u.Slots, Blocks: u.Blocks, CheckedBranches: u.Checks, VectorInstructions: vectors[u.Symbol]})
	}
	return result, nil
}
