package cdriver

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/target"
)

type llvmJob struct {
	run       func(context.Context) (bool, error)
	units     int
	companion bool
	reused    bool
	elapsed   int64
}

func llvmWorkers(request, count int) int {
	if request == 0 {
		request = 4
	}
	n := min(request, count, runtime.GOMAXPROCS(0), 16)
	// Reserve a 512 MiB working set per external compiler.
	limit := debug.SetMemoryLimit(-1)
	if data, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if v, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64); err == nil {
			limit = min(limit, v)
		}
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			if strings.HasPrefix(line, "MemAvailable:") {
				var kb int64
				if _, err := fmt.Sscanf(line, "MemAvailable: %d kB", &kb); err == nil {
					limit = min(limit, kb<<10)
				}
				break
			}
		}
	}
	return max(1, min(n, int(limit>>29)))
}

// Issue jobs in link order. On failure stop issuing work, cancel higher
// indices, and drain the earlier prefix so diagnostics match a serial build.
func runLLVMJobs(ctx context.Context, jobs []llvmJob, workers int) error {
	var group sync.WaitGroup
	var mu sync.Mutex
	active := map[int]context.CancelFunc{}
	next, failed := 0, len(jobs)
	var failure error
	for range min(workers, len(jobs)) {
		group.Add(1)
		go func() {
			defer group.Done()
			for {
				mu.Lock()
				if next >= failed || ctx.Err() != nil {
					mu.Unlock()
					return
				}
				i := next
				next++
				child, cancel := context.WithCancel(ctx)
				active[i] = cancel
				mu.Unlock()
				start := time.Now()
				reused, err := jobs[i].run(child)
				jobs[i].elapsed = time.Since(start).Nanoseconds()
				jobs[i].reused = reused
				cancel()
				mu.Lock()
				delete(active, i)
				if err != nil && i < failed {
					failed, failure = i, err
					for j, stop := range active {
						if j > i {
							stop()
						}
					}
				}
				mu.Unlock()
			}
		}()
	}
	group.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return failure
}

// On a final miss, preprocess with the selected driver so changes to macros,
// include order, shadowed headers and sysroots all affect object identity.
// Preserve the dependency report for final-image validation even on reuse.
func companionKey(ctx context.Context, driver, version, source, report string, id target.ID, flags []string, data []byte) (packagecache.Key, bool) {
	var zero packagecache.Key
	if volatilePreprocessedInput(string(data)) {
		return zero, false
	}
	path, err := exec.LookPath(driver)
	if err != nil || !filepath.IsAbs(path) {
		return zero, false
	}
	if id == target.AArch64LinuxGNU || id == target.RISCV64LinuxGNU {
		version, err = runBoundedContext(ctx, commandTimeout, path, "--version")
		if err != nil {
			return zero, false
		}
	}
	tool, ok := finalSignature(append([]string{path}, clangInputs(version)...))
	if !ok || version == "" {
		return zero, false
	}
	pp := source + ".i"
	args := append([]string{}, flags...)
	args = append(args, "-E", "-P", "-MD", "-MT", "fairy", "-MF", report, source, "-o", pp)
	if _, err := runBoundedContext(ctx, commandTimeout, path, args...); err != nil {
		return zero, false
	}
	defer os.Remove(pp)
	dir := filepath.Dir(source)
	deps, err := readGNUDependencies(dir, filepath.Base(report), "fairy")
	if err != nil || len(deps) == 0 || deps[0] != source {
		return zero, false
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	if enc.Encode([]any{"llvm-c-v1", path, version, tool, id, flags, canonicalRuntimeEnvironment(os.Environ()), filepath.Base(source), sha256.Sum256(data)}) != nil {
		return zero, false
	}
	for _, dep := range deps[1:] {
		if !filepath.IsAbs(dep) {
			return zero, false
		}
		b, err := nativeDependencyReport(dep)
		// Optional include tests are evaluated afresh by -E, unlike a
		// final image lookup that skips preprocessing entirely.
		if err != nil || volatilePreprocessedInput(string(b)) {
			return zero, false
		}
		fmt.Fprintf(h, "%q %x\n", dep, sha256.Sum256(b))
	}
	digest, err := nativeFileHash(pp)
	if err != nil {
		return zero, false
	}
	h.Write(digest[:])
	return packagecache.Key(h.Sum(nil)), true
}

func compileCompanion(ctx context.Context, capture *packagecache.Key, driver, version, source, report string, id target.ID, flags []string, data []byte) (bool, error) {
	if err := os.WriteFile(source, data, 0600); err != nil {
		return false, err
	}
	object := source + ".o"
	var store *packagecache.DiskStore
	var key packagecache.Key
	args := append([]string{}, flags...)
	if report != "" {
		if k, ok := companionKey(ctx, driver, version, source, report, id, flags, data); ok {
			key = k
			if capture != nil {
				*capture = k
			}
			store, _ = openNativeObjectStore("llvm-companion-v1", runtimeObjectLimits())
			if store != nil {
				defer store.Close()
				if _, status := restoreNativeObject(store, key, object, func(b []byte) error {
					if len(b) == 0 {
						return fmt.Errorf("empty object")
					}
					return nil
				}); status == "hit" {
					return true, nil
				}
			}
		}
		args = append(args, "-MD", "-MT", "fairy", "-MF", report)
	}
	if _, err := runBoundedContext(ctx, commandTimeout, driver, append(args, "-c", source, "-o", object)...); err != nil {
		return false, err
	}
	if store != nil {
		if b, err := readArtifact(object); err == nil {
			_ = store.Put(nativeObjectRecord(key, b))
		}
	}
	return false, nil
}
