package cdriver

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const generatedPartitionInclude = "#include \"fy_bootstrap.h\"\n"

func generatedPartitionHeader(header string) bool {
	if !strings.HasPrefix(header, "#ifndef FY_BOOTSTRAP_PROJECT_H\n") ||
		strings.ContainsAny(header, "\r\x00") || strings.Contains(header, "\\\n") ||
		strings.Contains(header, "%:") || strings.Contains(header, "??") {
		return false
	}
	for line := range strings.SplitSeq(header, "\n") {
		directive, found := strings.CutPrefix(strings.TrimSpace(line), "#")
		if !found {
			continue
		}
		name, input, _ := strings.Cut(directive, " ")
		switch name {
		case "define", "if", "ifdef", "ifndef", "else", "elif", "endif", "error", "undef":
		case "include":
			switch input {
			case "<stdint.h>", "<stddef.h>", "<float.h>", "<string.h>", "<sys/types.h>":
			default:
				return false
			}
		default:
			return false
		}
	}
	return true
}

// The only body directives emitted by the backend select MSVC-specific code.
// Their condition is part of the observed macro state. Reject directives that
// can introduce another input, including alternate spellings and line splices.
func generatedPartitionBody(source string) bool {
	body, found := strings.CutPrefix(source, generatedPartitionInclude)
	if !found || strings.ContainsAny(body, "\r\x00") || strings.Contains(body, "\\\n") ||
		strings.Contains(body, "%:") || strings.Contains(body, "??") {
		return false
	}
	if strings.Contains(body, "#") {
		for line := range strings.SplitSeq(body, "\n") {
			if !strings.Contains(line, "#") {
				continue
			}
			switch line {
			case "#if defined(_MSC_VER)", "#else", "#endif":
			default:
				return false
			}
		}
	}
	return true
}

// Only the installed GCC driver with its built-in specs enters the shortcut.
// A different driver, custom search path, or injected compiler environment can
// change what a per-file command consumes and keeps the ordinary snapshot path.
func systemGCCSnapshot(toolchain Toolchain, environment []string) bool {
	if toolchain.Name != "gcc" {
		return false
	}
	realPath, err := filepath.EvalSymlinks(toolchain.Path)
	if err != nil || filepath.Dir(realPath) != "/usr/bin" {
		return false
	}
	name := filepath.Base(realPath)
	if name != "x86_64-linux-gnu-gcc" && !strings.HasPrefix(name, "x86_64-linux-gnu-gcc-") {
		return false
	}
	for _, entry := range environment {
		name, value, _ := strings.Cut(entry, "=")
		if value == "" {
			continue
		}
		switch name {
		case "CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "OBJC_INCLUDE_PATH", "GCC_EXEC_PREFIX", "COMPILER_PATH",
			"LIBRARY_PATH", "LD_PRELOAD", "LD_LIBRARY_PATH", "LD_AUDIT", "DEPENDENCIES_OUTPUT", "SUNPRO_DEPENDENCIES":
			return false
		}
	}
	return true
}

func (cache *linuxPartitionCache) observeGeneratedContext(ctx context.Context, directory string) {
	const probe = "fy_snapshot_context.c"
	if err := os.WriteFile(filepath.Join(directory, probe), []byte(generatedPartitionInclude), 0o600); err != nil {
		return
	}
	args := append(slices.Clone(cache.preprocess), "-dD", "-Werror=date-time", "-v", probe)
	snapshot, trace, err := capturePreprocessing(ctx, cache.identity.CompilerPath, cache.environment, directory, args)
	if err != nil || !strings.HasPrefix(trace, "Using built-in specs.\n") || strings.Contains(trace, "\nReading specs from ") {
		return
	}
	contextDigest, valid := generatedContextDigest(snapshot, probe)
	if valid {
		cache.context = contextDigest
	}
}

// GCC -dD records macro definitions and expanded header text in the actual
// preprocessing stream. Hash the prefix that ends when the outer source
// resumes. Only the two outer-file line markers vary by partition name.
func generatedContextDigest(snapshot, source string) ([32]byte, bool) {
	quoted := strconv.Quote(source)
	prefix, _, found := strings.Cut(snapshot, "\n# 2 "+quoted+" 2\n")
	if !found || !strings.HasPrefix(prefix, "# 0 "+quoted+"\n") ||
		!strings.Contains(prefix, "\n# 1 "+quoted+"\n# 1 \"fy_bootstrap.h\" 1\n") {
		return [32]byte{}, false
	}
	for line := range strings.SplitSeq(prefix, "\n") {
		marker, found := strings.CutPrefix(line, "# ")
		if !found {
			continue
		}
		_, pathField, found := strings.Cut(marker, " ")
		marked, err := strconv.QuotedPrefix(pathField)
		if !found || err != nil {
			return [32]byte{}, false
		}
		switch marked {
		case quoted, `"fy_bootstrap.h"`, `"<built-in>"`, `"<command-line>"`:
		default:
			file, err := strconv.Unquote(marked)
			if err != nil || path.Clean(file) != file ||
				!strings.HasPrefix(file, "/usr/include/") && !strings.HasPrefix(file, "/usr/lib/gcc/x86_64-linux-gnu/") {
				return [32]byte{}, false
			}
		}
	}
	prefix = strings.TrimPrefix(prefix, "# 0 "+quoted+"\n")
	prefix = strings.Replace(prefix, "\n# 1 "+quoted+"\n# 1 \"fy_bootstrap.h\" 1\n", "\n# 1 \"fy_bootstrap.h\" 1\n", 1)
	return sourceDigest(prefix), true
}

// All generated bodies must include only fy_bootstrap.h. Under that
// restriction one header dependency report covers every body. Probe the
// independent runtime separately, and let the linker name its own inputs.
type partitionEvidence struct {
	done      chan struct{}
	verbose   string
	generated map[string]bool
}

func (c *FinalBuild) startPartitionEvidence(ctx context.Context, dir string, parts CPartitions, cache *linuxPartitionCache, objects []string) *partitionEvidence {
	if !generatedPartitionHeader(parts.Header) {
		return nil
	}
	for _, body := range parts.Sources {
		if !generatedPartitionBody(body) {
			return nil
		}
	}
	runtime := "part_" + strconv.Itoa(len(parts.Sources)) + ".c"
	e := &partitionEvidence{done: make(chan struct{}), generated: map[string]bool{"part_0.c": true, "fy_bootstrap.h": true, runtime: true}}
	for _, object := range objects {
		e.generated[object] = true
	}
	go func() {
		defer close(e.done)
		first := compilerArguments(LowProfile, nil)
		for _, input := range []struct{ source, report string }{{"part_0.c", "unit.d"}, {runtime, "runtime.d"}} {
			args := append(slices.Clone(first), "-M", "-MT", "fairy", "-v", input.source)
			data, trace, err := capturePreprocessing(ctx, c.gcc, cache.environment, dir, args)
			if err != nil || !strings.HasPrefix(trace, "Using built-in specs.\n") || os.WriteFile(filepath.Join(dir, input.report), []byte(data), 0600) != nil {
				return
			}
			e.verbose = trace
		}
		c.probe(ctx)
	}()
	return e
}
