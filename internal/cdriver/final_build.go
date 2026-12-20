package cdriver

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/windowsbuild"
)

// FinalBuild is private to one stable build. Store evidence in
// the user cache, never executable bytes or trust supplied by a workspace.
type FinalBuild struct {
	evidence     NativeEvidence
	staleHeaders map[string][32]byte
	key          packagecache.Key
	gcc          string
	msvc         string
	subsystem    uint16
	inputs       []string
	signature    [32]byte
	compilerID   buildidentity.Identity
	tools        []string
}

type finalRecord struct {
	Evidence   NativeEvidence
	Compiler   Toolchain
	CompilerID buildidentity.Identity
	Image      [32]byte
	Inputs     []string
	Signature  [32]byte
}

func finalStore() (*packagecache.DiskStore, error) {
	limits := runtimeObjectLimits()
	limits.MaxRecordBytes = 256 << 10
	limits.MaxBytes = 4 << 20
	return openNativeObjectStore("native-final-v1", limits)
}

// LookupFinalBuild returns a per-build recorder on a miss, and the
// verified existing image on a hit. An unavailable cache is disposable.
func LookupFinalBuild(root, name string, workspace []byte, profile Profile, lockUpdated bool, app *windowsbuild.Project) (*FinalBuild, NativeArtifact, string, *FinalCacheIssue) {
	var empty NativeArtifact
	var cache *FinalBuild
	var reason string
	if runtime.GOOS == "windows" {
		tc, issue := finalMSVC()
		if issue != nil {
			return nil, empty, "toolchain_bypass", issue
		}
		cache, reason = newMSVCFinal(tc, workspace, profile, app)
	} else {
		gcc, issue := finalGCC()
		if issue != nil {
			return nil, empty, "toolchain_bypass", issue
		}
		cache, reason = newGCCFinal(gcc, workspace, profile)
	}
	if cache == nil {
		return nil, empty, reason, nil
	}
	cache, image, reason := cache.lookup(root, name, profile, lockUpdated)
	return cache, image, reason, nil
}

func newGCCFinal(gcc string, workspace []byte, profile Profile) (*FinalBuild, string) {
	// Include the running compiler and the resolved launcher. A replacement
	// under the same path must invalidate prior output even with identical flags.
	initial, ok := finalSignature([]string{"/proc/self/exe", gcc})
	if !ok {
		return nil, "identity_unavailable"
	}
	env := canonicalRuntimeEnvironment(os.Environ())
	data, err := json.Marshal([]any{"linux-amd64-v2", profile.Name, workspace, initial, gcc, env, compilerArguments(profile, nil)})
	if err != nil {
		return nil, "identity_unavailable"
	}
	cache := &FinalBuild{key: sha256.Sum256(data), gcc: gcc}
	return cache, ""
}

func (c *FinalBuild) matches(tc Toolchain) bool {
	if c.msvc != "" {
		return tc.Path == c.msvc && tc.Name == "msvc" && tc.Target == target.X8664WindowsMSVC
	}
	return tc.Path == c.gcc && tc.Name == "gcc"
}
func (cache *FinalBuild) lookup(root, name string, profile Profile, lockUpdated bool) (*FinalBuild, NativeArtifact, string) {
	var empty NativeArtifact
	store, err := finalStore()
	if err != nil {
		return nil, empty, "store_unavailable"
	}
	defer store.Close()
	var entry finalRecord
	record, result := lookupNativeObject(store, cache.key, func(data []byte) error { return json.Unmarshal(data, &entry) })
	if result != "hit" {
		return cache, empty, result
	}
	stale := func(reason string) (*FinalBuild, NativeArtifact, string) {
		store.DeleteIfMatch(record)
		return cache, empty, reason
	}
	if lockUpdated {
		return stale("lock_updated")
	}
	compiler, err := buildidentity.Current()
	if err != nil || compiler != entry.CompilerID {
		return stale("compiler_changed")
	}
	signature, ok := cache.inputSignature(entry.Inputs)
	if !ok || signature != entry.Signature || !cache.matches(entry.Compiler) {
		cache.staleHeaders = entry.Evidence.Files
		return stale("native_changed")
	}
	image, ok := publishedImage(root, name)
	if !ok || sha256.Sum256(image) != entry.Image || cache.msvc != "" && !validMSVCImage(image, cache.subsystem) {
		return stale("output_changed")
	}
	cache.evidence = entry.Evidence
	return cache, NativeArtifact{Artifact: Artifact{Toolchain: entry.Compiler, Profile: profile, ConsumerMode: C11ConsumerMode, Bytes: image}}, "hit"
}

func publishedImage(root, name string) ([]byte, bool) {
	if filepath.Base(name) != name {
		return nil, false
	}
	w, err := os.OpenRoot(root)
	if err != nil {
		return nil, false
	}
	defer w.Close()
	info, err := w.Lstat("build")
	if err != nil || !info.IsDir() {
		return nil, false
	}
	dir, err := w.OpenRoot("build")
	if err != nil {
		return nil, false
	}
	defer dir.Close()
	after, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, after) {
		return nil, false
	}
	f, info, err := durablefile.OpenRegularWithInfo(dir, name)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	if runtime.GOOS != "windows" && info.Mode() != 0700 || info.Size() <= 0 || info.Size() > MaxNativeArtifactBytes {
		return nil, false
	}
	image, err := readArtifactContents(f, info.Size())
	return image, err == nil
}

// Remember only a successful publication with unchanged dependency evidence.
func (c *FinalBuild) Remember(artifact NativeArtifact) {
	if c == nil || len(c.inputs) == 0 || !c.matches(artifact.Toolchain) {
		return
	}
	signature, ok := c.inputSignature(c.inputs)
	if !ok || signature != c.signature {
		return
	}
	data, err := json.Marshal(finalRecord{Evidence: c.evidence, Compiler: artifact.Toolchain, CompilerID: c.compilerID, Image: sha256.Sum256(artifact.Bytes), Inputs: c.inputs, Signature: signature})
	if err != nil {
		return
	}
	store, err := finalStore()
	if err != nil {
		return
	}
	defer store.Close()
	_ = store.Put(nativeObjectRecord(c.key, data))
}

// Overlap the image hash and subtool probes with native compilation on
// misses. The caller joins this work on every exit, including cancellation.
func (c *FinalBuild) probe(ctx context.Context) {
	defer startNativeStep(ctx, "identity")()
	identity, err := buildidentity.Current()
	if err != nil {
		return
	}
	tools, err := gccSubtools(ctx, c.gcc)
	if err != nil {
		return
	}
	c.compilerID = identity
	c.tools = tools
}

// Observe the exact headers and linker inputs used by this invocation.
// Fail closed on unknown report syntax, custom specs or unresolved subtools.
func (c *FinalBuild) capture(dir, verbose string, generated map[string]bool) {
	c.captureReports(dir, verbose, generated, []string{"runtime.d", "unit.d", "link.d"}, nil, nil)
}

func (c *FinalBuild) captureLocked(ctx context.Context, dir string, n int, app *linuxbuild.Project, lock *NativeLock) {
	generated, reports := partitionReports(n)
	var extra []string
	if app != nil {
		// Publication creates build/ on the first build. Prepare it after
		// lock validation so the root include directory stays stable.
		if err := os.Mkdir(filepath.Join(app.Root, "build"), 0755); err != nil && !os.IsExist(err) {
			return
		}
		extra = append(extra, app.Root)
		for _, input := range app.CInputs {
			if volatileCInput(string(input.Data)) {
				return
			}
			extra = append(extra, filepath.Join(app.Root, filepath.Dir(input.Name)))
		}
	}
	_, trace, err := capturePreprocessing(ctx, c.gcc, os.Environ(), dir, []string{"-E", "-v", "-x", "c", "/dev/null"})
	if err != nil {
		return
	}
	id, err := buildidentity.Current()
	if err != nil {
		return
	}
	c.compilerID = id
	c.tools = lock.tools.paths[1:]
	c.evidence.Files = lock.headers
	c.captureReports(dir, trace, generated, reports, extra, lock.reports)
}

// Dependency reports cannot describe clock values, optional headers or
// data pulled in by the assembler.
func volatileCInput(source string) bool {
	return strings.Contains(source, "__has_include") || volatilePreprocessedInput(source)
}

func volatilePreprocessedInput(source string) bool {
	for _, token := range []string{"__DATE__", "__TIME__", "__TIMESTAMP__", ".incbin", "#embed"} {
		if strings.Contains(source, token) {
			return true
		}
	}
	return false
}

func (c *FinalBuild) captureReports(dir, verbose string, generated map[string]bool, reports, extra []string, snapshot map[string][]string) {
	if !strings.HasPrefix(verbose, "Using built-in specs.\n") {
		return
	}
	files := map[string]bool{}
	add := func(path string) bool {
		if !utf8.ValidString(path) || !filepath.IsAbs(path) || strings.ContainsAny(path, " \n\t\\$") {
			return false
		}
		files[path] = true
		return len(files) <= 1024
	}
	driver, includes, libraries, search := false, false, false, false
	for line := range strings.SplitSeq(verbose, "\n") {
		switch {
		case strings.HasPrefix(line, "COLLECT_GCC="):
			driver = add(strings.TrimPrefix(line, "COLLECT_GCC="))
		case line == "#include <...> search starts here:":
			search = true
		case line == "End of search list.":
			search = false
		case search:
			if !strings.HasPrefix(line, " /") || !add(line[1:]) {
				return
			}
			includes = true
		case strings.HasPrefix(line, "ignoring nonexistent directory \""):
			if !add(strings.TrimSuffix(strings.TrimPrefix(line, "ignoring nonexistent directory \""), "\"")) {
				return
			}
		case strings.HasPrefix(line, "LIBRARY_PATH="), strings.HasPrefix(line, "COMPILER_PATH="):
			key, paths, _ := strings.Cut(line, "=")
			for _, path := range filepath.SplitList(paths) {
				if !add(path) {
					return
				}
			}
			if key == "LIBRARY_PATH" {
				libraries = true
			}
		}
	}
	if !driver || !includes || !libraries || search {
		return
	}
	if len(c.tools) == 0 {
		return
	}
	for _, path := range c.tools {
		if !add(path) || !add(filepath.Dir(path)) {
			return
		}
	}
	linkTarget := filepath.Join(dir, "program")
	if generated != nil {
		linkTarget = "program"
	}
	for _, path := range extra {
		if !add(path) {
			return
		}
	}
	for _, file := range reports {
		target := "fairy"
		if file == "link.d" {
			target = linkTarget
		}
		deps, found := snapshot[file]
		if !found {
			var err error
			deps, err = readGNUDependencies(dir, file, target)
			if err != nil {
				return
			}
		}
		count := 0
		for _, path := range deps {
			if generated[path] || path == "runtime.c" || path == filepath.Join(dir, "unit.c") || path == filepath.Join(dir, "runtime.o") {
				continue
			}
			// The combined compile/link command removes its temporary
			// unit object before returning. Only omit a vanished GCC temp.
			if file == "link.d" && filepath.Dir(path) == filepath.Clean(os.TempDir()) && strings.HasPrefix(filepath.Base(path), "cc") && strings.HasSuffix(path, ".o") {
				if _, err := os.Lstat(path); os.IsNotExist(err) {
					continue
				}
			}
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				return
			}
			if !add(path) || !add(filepath.Dir(path)) {
				return
			}
			if len(extra) > 0 && file != "link.d" && !trackLocalIncludes(path, extra, add) {
				return
			}
			count++
		}
		if count == 0 {
			return
		}
	}
	c.inputs = nil
	for path := range files {
		c.inputs = append(c.inputs, path)
	}
	slices.Sort(c.inputs)
	var ok bool
	c.signature, ok = finalSignature(c.inputs)
	if !ok {
		c.inputs = nil
	}
}

// Track nested include directories where a new local header could shadow
// the one GCC resolved. Treat project headers like declared C sources.
func trackLocalIncludes(path string, roots []string, add func(string) bool) bool {
	for _, root := range roots {
		tail := strings.TrimPrefix(filepath.Dir(path), "/")
		for {
			_, rest, ok := strings.Cut(tail, "/")
			if !ok {
				break
			}
			if !add(filepath.Join(root, rest)) {
				return false
			}
			tail = rest
		}
	}
	local, ok := strings.CutPrefix(path, roots[0]+"/")
	if !ok {
		return true
	}
	dir, err := os.OpenRoot(roots[0])
	if err != nil {
		return false
	}
	defer dir.Close()
	f, err := durablefile.OpenRegular(dir, local)
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	return err == nil && len(data) <= 2<<20 && !volatileCInput(string(data))
}
