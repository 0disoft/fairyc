package cdriver

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
			parts := CPartitions{Header: "#define OFFSET 1\nint helper(void);\n", Sources: []string{
				"#include \"fy_bootstrap.h\"\nint helper(void) { return OFFSET + 22; }\n",
				"#include \"fy_bootstrap.h\"\nint main(void) { return helper(); }\n",
			}}
			build := func(label string, wantHits, wantCompiles int, wantExit int32) Artifact {
				t.Helper()
				start := time.Now()
				artifact, err := BuildLinuxPartitions(cc, OptimizedProfile, parts, "typedef int runtime_translation_unit;\n")
				if err != nil {
					t.Fatal(err)
				}
				stats := artifact.PartitionBuild
				if stats == nil || stats.GeneratedObjectHits != wantHits || stats.GeneratedObjectCompiles != wantCompiles {
					t.Fatalf("%s: generated objects: %+v, want %d hits and %d compiles", label, stats, wantHits, wantCompiles)
				}
				t.Logf("%s: %s, generated C compiles=%d", label, time.Since(start), stats.GeneratedObjectCompiles)
				outcome, err := ExecuteLinuxTarget(artifact)
				if err != nil || outcome.ExitCode != wantExit || outcome.Stdout != "" || outcome.Stderr != "" {
					t.Fatalf("%s: native result: %+v %v", label, outcome, err)
				}
				return artifact
			}
			cold := build("cold", 0, 2, 23)
			if warm := build("warm", 2, 0, 23); !bytes.Equal(cold.Bytes, warm.Bytes) {
				t.Fatal("warm cache changed the linked executable")
			}
			parts.Sources[0] = strings.Replace(parts.Sources[0], "22", "31", 1)
			build("one partition changed", 1, 1, 32)
			parts.Header = strings.Replace(parts.Header, "OFFSET 1", "OFFSET 9", 1)
			build("shared header changed", 0, 2, 40)
			unusable := filepath.Join(t.TempDir(), "not-a-directory")
			if err := os.WriteFile(unusable, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CACHE_HOME", unusable)
			build("unavailable cache", 0, 2, 40)
		})
	}
}
