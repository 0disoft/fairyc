package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// This local probe splits the native build path without adding timing to the CLI.
func TestLocalWorkspaceBuildBaseline(t *testing.T) {
	if os.Getenv("FAIRYC_LOCAL_BASELINE") != "1" {
		t.Skip("set FAIRYC_LOCAL_BASELINE=1 to collect native build timings")
	}
	host, err := stableNativeTargetOptions(t.Context(), stableNativeOptions{locked: true})
	if err != nil {
		t.Fatal(err)
	}
	useCache := os.Getenv("FAIRYC_LOCAL_BUILD_CACHE") == "1"
	policy := workspaceCompilePolicy{stableDiagnostics: true, reuseCheckedMIR: useCache, overlapRuntimePreprocessing: true}
	type sample struct {
		Sequence      int    `json:"sequence"`
		Stage         string `json:"stage"`
		PreparationNS int64  `json:"preparation_ns"`
		NativeNS      int64  `json:"native_ns"`
		PublishNS     int64  `json:"publish_ns"`
		BinaryBytes   int    `json:"binary_bytes"`
	}
	var samples []sample
	var cacheSizes []int64
	for sequence := 1; sequence <= 5; sequence++ {
		root := t.TempDir()
		writeNativeWorkspace(t, root, true)
		check := func(args ...string) {
			t.Helper()
			if code, _, stderr := runForTest(append([]string{"check"}, args...), root); code != ExitSuccess || stderr != "" {
				t.Fatalf("prepare workspace: exit %d, stderr %q", code, stderr)
			}
		}
		check()
		expected := 42
		for _, stage := range []string{"cold", "no-op", "private-edit"} {
			if stage == "private-edit" {
				expected++
				source := fmt.Sprintf("module answer; fn i32 local() { return %d; } pub fn i32 value() { return local(); }\n", expected)
				writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", source)
				check()
			}
			var stderr bytes.Buffer
			start := time.Now()
			plan, workspace, code := prepareWorkspaceNativeBuild(root, host, policy, &stderr)
			prepared := time.Now()
			if code != ExitSuccess || stderr.Len() != 0 {
				t.Fatalf("%s prepare: exit %d, stderr %q", stage, code, stderr.String())
			}
			compiled, code := plan.compile(&stderr)
			compiledAt := time.Now()
			if code != ExitSuccess || stderr.Len() != 0 {
				t.Fatalf("%s native compile: exit %d, stderr %q", stage, code, stderr.String())
			}
			output := path.Join("build", workspace.rootPackageName+compiled.target.ExecutableSuffix)
			if err := replaceBuildArtifact(root, output, compiled.artifact.Bytes); err != nil {
				t.Fatal(err)
			}
			published := time.Now()
			exe := filepath.Join(root, filepath.FromSlash(output))
			requirePublicCLIObservation(t, observePublicCLI(t, root, exe), publicCLIObservation{status: expected})
			samples = append(samples, sample{sequence, stage, prepared.Sub(start).Nanoseconds(),
				compiledAt.Sub(prepared).Nanoseconds(), published.Sub(compiledAt).Nanoseconds(), len(compiled.artifact.Bytes)})
		}
		// Measure the shared cache after check for either build policy.
		check("--locked", "--cache")
		var size int64
		if err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(checkCachePath)), func(_ string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() {
				return err
			}
			info, err := entry.Info()
			if err == nil {
				size += info.Size()
			}
			return err
		}); err != nil || size == 0 {
			t.Fatalf("expected populated check cache: %d bytes, %v", size, err)
		}
		cacheSizes = append(cacheSizes, size)
	}
	report := struct {
		Schema     string   `json:"schema"`
		Host       string   `json:"host"`
		Go         string   `json:"go"`
		MIRCache   bool     `json:"mir_cache"`
		Samples    []sample `json:"samples"`
		CacheSizes []int64  `json:"check_cache_bytes"`
	}{"fairyc.local-workspace-build-baseline/v1", runtime.GOOS + "/" + runtime.GOARCH, runtime.Version(), useCache, samples, cacheSizes}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(string(data))
}
