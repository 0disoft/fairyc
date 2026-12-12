package cdriver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/target"
)

func TestLinuxPartitionedBuild(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires native Linux GCC/Clang")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	parts := CPartitions{Header: "extern const unsigned char shared[2];\nint helper(void);\n", Sources: []string{
		"#include \"fy_bootstrap.h\"\nint helper(void) { return shared[0]; }\n",
		"#include \"fy_bootstrap.h\"\nconst unsigned char shared[2] = {23, 0};\nint main(void) { return helper(); }\n",
	}}
	for _, name := range []string{"gcc", "clang"} {
		t.Run(name, func(t *testing.T) {
			cc, err := Resolve(target.X8664LinuxGNU, name)
			if err != nil {
				t.Fatal(err)
			}
			for _, profile := range []Profile{LowProfile, OptimizedProfile} {
				t.Run(profile.Name, func(t *testing.T) {
					artifact, err := BuildLinuxPartitions(cc, profile, parts, "typedef int runtime_translation_unit;\n")
					if err != nil {
						t.Fatal(err)
					}
					stats := artifact.PartitionBuild
					if stats == nil || stats.Workers != min(len(parts.Sources)+1, linuxCompileWorkers(stats.GOMAXPROCS, stats.AvailableMemoryBytes)) {
						t.Fatalf("missing or inconsistent compiler admission: %+v", stats)
					}
					t.Logf("partition resources: %+v", stats)
					outcome, err := ExecuteLinuxTarget(artifact)
					if err != nil || outcome.ExitCode != 23 || outcome.Stdout != "" || outcome.Stderr != "" {
						t.Fatalf("partitioned native result: %+v %v", outcome, err)
					}
				})
			}
			broken := CPartitions{Header: parts.Header, Sources: append([]string(nil), parts.Sources...)}
			broken.Sources[0] = "int broken( {"
			artifact, err := BuildLinuxPartitions(cc, LowProfile, broken, "typedef int runtime_translation_unit;\n")
			if err == nil || len(artifact.Bytes) != 0 {
				t.Fatal("failed partition build published an image")
			}
			var failure *PartitionBuildError
			if !errors.As(err, &failure) || failure.Stats.Workers != min(len(broken.Sources)+1, linuxCompileWorkers(failure.Stats.GOMAXPROCS, failure.Stats.AvailableMemoryBytes)) {
				t.Fatalf("failed build lost worker admission: %v", err)
			}
		})
	}
}

func TestLinuxGeneratedPartitionCache(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires native Linux GCC/Clang")
	}
	for _, name := range []string{"gcc", "clang"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			cc, err := Resolve(target.X8664LinuxGNU, name)
			if err != nil {
				t.Fatal(err)
			}
			parts := CPartitions{Header: "#ifndef FY_BOOTSTRAP_PROJECT_H\n#define FY_BOOTSTRAP_PROJECT_H\n#include <stdint.h>\n#define OFFSET 1\nint helper(void);\n#endif\n", Sources: []string{
				"#include \"fy_bootstrap.h\"\nint helper(void) { return OFFSET + INT32_C(22); }\n",
				generatedPartitionInclude + "int marker_a(void) { return 0; }\n",
				generatedPartitionInclude + "int marker_b(void) { return 1; }\n",
				"#include \"fy_bootstrap.h\"\nint main(void) { return helper(); }\n",
			}}
			shortcutEligible := systemGCCSnapshot(cc, os.Environ())
			build := func(label string, wantHits, wantShortcut, wantCompiles int, wantExit int32) Artifact {
				t.Helper()
				start := time.Now()
				artifact, err := BuildLinuxPartitions(cc, OptimizedProfile, parts, "typedef int runtime_translation_unit;\n")
				if err != nil {
					t.Fatal(err)
				}
				stats := artifact.PartitionBuild
				if stats == nil || stats.GeneratedObjectHits != wantHits || stats.GeneratedSnapshotHits != wantShortcut || stats.GeneratedObjectCompiles != wantCompiles {
					t.Fatalf("%s: generated objects: %+v, want %d hits (%d without preprocessing) and %d compiles", label, stats, wantHits, wantShortcut, wantCompiles)
				}
				t.Logf("%s: %s, generated C compiles=%d", label, time.Since(start), stats.GeneratedObjectCompiles)
				outcome, err := ExecuteLinuxTarget(artifact)
				if err != nil || outcome.ExitCode != wantExit || outcome.Stdout != "" || outcome.Stderr != "" {
					t.Fatalf("%s: native result: %+v %v", label, outcome, err)
				}
				return artifact
			}
			shortcutHits, partialShortcutHits := 0, 0
			if shortcutEligible {
				shortcutHits, partialShortcutHits = 4, 3
			}
			cold := build("cold", 0, 0, 4, 23)
			if warm := build("warm", 4, shortcutHits, 0, 23); !bytes.Equal(cold.Bytes, warm.Bytes) {
				t.Fatal("warm cache changed the linked executable")
			}
			parts.Sources[0] = strings.Replace(parts.Sources[0], "22", "31", 1)
			build("one partition changed", 3, partialShortcutHits, 1, 32)
			parts.Header = strings.Replace(parts.Header, "OFFSET 1", "OFFSET 9", 1)
			latest := build("shared header changed", 0, 0, 4, 40)
			parts.Sources[0] = strings.Replace(parts.Sources[0], "int helper", "#define EXTRA 3\nint helper", 1)
			parts.Sources[0] = strings.Replace(parts.Sources[0], " + INT32_C", " + EXTRA + INT32_C", 1)
			build("body directive", 3, partialShortcutHits, 1, 43)
			build("warm body directive", 4, partialShortcutHits, 0, 43)
			unusable := filepath.Join(t.TempDir(), "not-a-directory")
			if err := os.WriteFile(unusable, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CACHE_HOME", unusable)
			parts.Sources[0] = "#include \"fy_bootstrap.h\"\nint helper(void) { return OFFSET + INT32_C(31); }\n"
			if uncached := build("unavailable cache", 0, 0, 4, 40); !bytes.Equal(latest.Bytes, uncached.Bytes) {
				t.Fatal("cached and uncached builds produced different executables")
			}
		})
	}
}

func TestLinuxGeneratedSnapshotExternalHeader(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires native Linux GCC")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	include := t.TempDir()
	t.Setenv("C_INCLUDE_PATH", include)
	cc, err := Resolve(target.X8664LinuxGNU, "gcc")
	if err != nil {
		t.Fatal(err)
	}
	parts := CPartitions{Header: "#ifndef FY_BOOTSTRAP_PROJECT_H\n#define FY_BOOTSTRAP_PROJECT_H\n#include <offset_input.h>\nint helper(void);\n#endif\n", Sources: []string{
		generatedPartitionInclude + "int helper(void) { return OFFSET; }\n",
		generatedPartitionInclude + "int marker_a(void) { return 0; }\n",
		generatedPartitionInclude + "int marker_b(void) { return 1; }\n",
		generatedPartitionInclude + "int main(void) { return helper(); }\n",
	}}
	for _, tc := range []struct {
		definition string
		hits       int
		exit       int32
	}{{"#define OFFSET 23\n", 0, 23}, {"#define OFFSET 23\n", 4, 23}, {"#define OFFSET 31\n", 3, 31}} {
		if err := os.WriteFile(filepath.Join(include, "offset_input.h"), []byte(tc.definition), 0o600); err != nil {
			t.Fatal(err)
		}
		artifact, err := BuildLinuxPartitions(cc, LowProfile, parts, "typedef int runtime_translation_unit;\n")
		if err != nil {
			t.Fatal(err)
		}
		if stats := artifact.PartitionBuild; stats.GeneratedSnapshotHits != 0 || stats.GeneratedObjectHits != tc.hits {
			t.Fatalf("external header cache stats = %+v, want %d ordinary hits", stats, tc.hits)
		}
		if outcome, err := ExecuteLinuxTarget(artifact); err != nil || outcome.ExitCode != tc.exit {
			t.Fatalf("external header result = %+v, %v, want exit %d", outcome, err, tc.exit)
		}
	}
}

func TestLinuxGeneratedSnapshotAdmission(t *testing.T) {
	header := "#ifndef FY_BOOTSTRAP_PROJECT_H\n#define FY_BOOTSTRAP_PROJECT_H\n#include <stdint.h>\n#endif\n"
	body := generatedPartitionInclude + "#if defined(_MSC_VER)\nstatic int value;\n#else\nint value;\n#endif\n"
	if !generatedPartitionHeader(header) || !generatedPartitionBody(body) {
		t.Fatal("ordinary generated C was not admitted")
	}
	for _, input := range []string{"\n# include </usr/include/private.h>", "\n#include <assert.h>", "\n#line 4", "\n%:include <stdint.h>", "\n??=include <stdint.h>"} {
		if generatedPartitionHeader(header+input) || generatedPartitionBody(generatedPartitionInclude+input) {
			t.Fatalf("unexpected preprocessor input admitted: %q", input)
		}
	}
	snapshot := func(part, filename, definition string) string {
		return fmt.Sprintf("# 0 %q\n# 0 \"<built-in>\"\n# 1 %q\n# 1 \"fy_bootstrap.h\" 1\n# 1 %q 1 3 4\n#define OFFSET %s\n# 2 %q 2\nint value;\n",
			part, part, filename, definition, part)
	}
	const system = "/usr/include/stdint.h"
	first, usable := generatedContextDigest(snapshot("part_0.c", system, "1"), "part_0.c")
	second, sameContext := generatedContextDigest(snapshot("part_5.c", system, "1"), "part_5.c")
	changed, differentContext := generatedContextDigest(snapshot("part_5.c", system, "2"), "part_5.c")
	if !usable || !sameContext || !differentContext || first != second || first == changed {
		t.Fatal("context digest did not independently distinguish the shared macro state")
	}
	if _, usable := generatedContextDigest(snapshot("part_0.c", "/tmp/stdint.h", "1"), "part_0.c"); usable {
		t.Fatal("context included a header outside the system roots")
	}
}

func TestLinuxGeneratedSnapshotRejectsChangedPrefix(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires native Linux GCC")
	}
	cc, err := Resolve(target.X8664LinuxGNU, "gcc")
	if err != nil {
		t.Fatal(err)
	}
	if !systemGCCSnapshot(cc, os.Environ()) {
		t.Skip("requires installed GCC with the standard include environment")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	directory := t.TempDir()
	headerPath := filepath.Join(directory, "fy_bootstrap.h")
	const header = "#ifndef FY_BOOTSTRAP_PROJECT_H\n#define FY_BOOTSTRAP_PROJECT_H\n#define VALUE 23\n#endif\n"
	const source = generatedPartitionInclude + "int helper(void) { return VALUE; }\n"
	if err := os.WriteFile(headerPath, []byte(header), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "part_0.c"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cache := newLinuxPartitionCache(ctx, cc, LowProfile, compilerArguments(LowProfile, nil), directory, header, minGeneratedSnapshotPartitions, true)
	if cache == nil || cache.context == ([32]byte{}) {
		t.Fatal("shared context was not observed")
	}
	defer cache.close()
	if err := os.WriteFile(headerPath, []byte(strings.Replace(header, "23", "31", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		available, _, shortcut := cache.materialize(ctx, directory, "part_0.c", source, "part_0.o", false)
		if !available || shortcut {
			t.Fatalf("changed prefix must use ordinary preprocessing: available=%t shortcut=%t", available, shortcut)
		}
	}
}

func BenchmarkLinuxGeneratedPartitionPreprocessing(b *testing.B) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		b.Skip("requires native Linux GCC")
	}
	cc, err := Resolve(target.X8664LinuxGNU, "gcc")
	if err != nil {
		b.Fatal(err)
	}
	if !systemGCCSnapshot(cc, os.Environ()) {
		b.Skip("requires installed GCC with the standard include environment")
	}
	const support = "typedef int runtime_translation_unit;\n"
	for _, n := range []int{2, 24} {
		var header strings.Builder
		header.WriteString("#ifndef FY_BOOTSTRAP_PROJECT_H\n#define FY_BOOTSTRAP_PROJECT_H\n#include <stdint.h>\n")
		var parts CPartitions
		for i := range n - 1 {
			fmt.Fprintf(&header, "int f%d(int);\n", i)
			var body strings.Builder
			fmt.Fprintf(&body, "%sint f%d(int x) {\n", generatedPartitionInclude, i)
			for k := range 128 {
				fmt.Fprintf(&body, "    x ^= INT32_C(%d);\n", k+i)
			}
			body.WriteString("    return x;\n}\n")
			parts.Sources = append(parts.Sources, body.String())
		}
		parts.Sources = append(parts.Sources, generatedPartitionInclude+"int main(void) { return f0(23); }\n")
		header.WriteString("#endif\n")
		parts.Header = header.String()
		for _, mode := range []struct {
			name        string
			application *linuxbuild.Project
		}{{"ordinary", &linuxbuild.Project{}}, {"snapshot", nil}} {
			for _, warm := range []bool{false, true} {
				temperature := "cold"
				if warm {
					temperature = "warm"
				}
				b.Run(fmt.Sprintf("parts_%d/%s/%s", n, temperature, mode.name), func(b *testing.B) {
					build := func() int {
						artifact, err := buildLinuxPartitions(cc, LowProfile, parts, support, mode.application)
						if err != nil {
							b.Fatal(err)
						}
						return artifact.PartitionBuild.GeneratedSnapshotHits
					}
					if warm {
						b.Setenv("XDG_CACHE_HOME", b.TempDir())
						build()
					}
					wantHits := 0
					if warm && mode.application == nil && n >= minGeneratedSnapshotPartitions {
						wantHits = n
					}
					for b.Loop() {
						if !warm {
							b.StopTimer()
							b.Setenv("XDG_CACHE_HOME", b.TempDir())
							b.StartTimer()
						}
						if hits := build(); hits != wantHits {
							b.Fatalf("shortcut hits = %d, want %d", hits, wantHits)
						}
					}
					b.ReportMetric(float64(wantHits), "snapshot-hits/op")
				})
			}
		}
	}
}

func TestIncrementalPartitionRuntime(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux AMD64")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	cc, err := Resolve(target.X8664LinuxGNU, "gcc")
	if err != nil {
		t.Skip(err)
	}
	parts := CPartitions{Incremental: true, Header: "int helper(void);\nint extra(void);\n", Sources: []string{
		generatedPartitionInclude + "int helper(void){return 41;}\n",
		generatedPartitionInclude + "int main(void){return helper()+extra();}\n",
	}}
	build := func(extra, want, compiles int) {
		t.Helper()
		ctx, metrics := ObserveNativeBuild(t.Context())
		artifact, err := buildLinuxPartitionsControlled(cc, LowProfile, parts, fmt.Sprintf("int extra(void){return %d;}\n", extra), nil, NativeBuildControl{Context: ctx})
		if err != nil {
			t.Fatal(err)
		}
		obs := metrics.Observations()
		if obs.Steps["compile"].Calls != compiles {
			t.Fatalf("wrong compile count: %+v", obs)
		}
		result, err := ExecuteLinuxTarget(artifact)
		if err != nil || int(result.ExitCode) != want {
			t.Fatalf("got %+v %v", result, err)
		}
	}
	build(1, 42, 3)
	build(1, 42, 0)
	parts.Sources[0] = strings.Replace(parts.Sources[0], "41", "42", 1)
	build(1, 43, 1)
	build(2, 44, 1)
}
