package cdriver

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/windowsbuild"
)

func TestWindowsGeneratedPartitionCache(t *testing.T) {
	toolchain, err := ResolveWindowsHostMSVC()
	if err != nil {
		t.Fatal(err)
	}
	userCache, root := t.TempDir(), t.TempDir()
	t.Setenv("LOCALAPPDATA", userCache)
	app := &windowsbuild.Project{
		Root: root,
		Config: windowsbuild.Config{
			Schema: windowsbuild.Schema, Subsystem: "console",
			Sources: []string{"bridge.c"}, PrivateFunctions: []string{"main::private"},
		},
		Snapshot: nativeinput.Snapshot{
			CInputs: []nativeinput.File{nativeinput.NewFile("bridge.c", []byte("int bridge(void) { return 2; }\n"))},
		},
	}
	const header = "#include \"numbers.h\"\nint bridge(void);\n"
	units := []string{
		"#include \"fy_project.h\"\nint work(void) { return NUMBER + bridge(); }\n" + strings.Repeat(" ", minCachedWindowsUnitBytes),
		"int work(void);\nint main(void) { return work(); }\n",
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dependency := filepath.Join(root, "numbers.h")
	write(dependency, "#define NUMBER 40\n")
	base := filepath.Join(userCache, "fairyc")
	old := filepath.Join(base, "native-windows-partitions-v0")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	oldRecord := filepath.Join(old, "old.json")
	write(oldRecord, "{}")
	build := func(application *windowsbuild.Project, profile Profile, tc WindowsHostToolchain, wantExit, wantHits int) WindowsHostArtifact {
		t.Helper()
		artifact, err := BuildWindowsApplicationParts(tc, profile, header, "typedef int empty_unit;\n", units,
			"int support(void) { return 0; }\n", time.Minute, application)
		if err != nil {
			t.Fatal(err)
		}
		if wantHits < 0 {
			if artifact.PartitionBuild != nil {
				t.Fatalf("unexpected cache admission: %+v", artifact.PartitionBuild)
			}
		} else if stats := artifact.PartitionBuild; stats == nil || stats.GeneratedObjectHits != wantHits ||
			stats.GeneratedObjectCompiles != len(units)-wantHits {
			t.Fatalf("cache stats = %+v, want %d hit(s) and %d compile(s)", stats, wantHits, len(units)-wantHits)
		}
		out, err := ExecuteWindowsMSVCTarget(artifact)
		if err != nil || out.ExitCode != int32(wantExit) || out.Stdout != "" || out.Stderr != "" {
			t.Fatalf("execution = %+v, %v, want exit %d", out, err, wantExit)
		}
		return artifact
	}
	control := *app
	control.PrivateFunctions = nil
	original := build(&control, OptimizedProfile, toolchain, 42, -1)
	cold := build(app, OptimizedProfile, toolchain, 42, 0)
	warm := build(app, OptimizedProfile, toolchain, 42, 1)
	if !bytes.Equal(original.Bytes, cold.Bytes) || !bytes.Equal(original.Bytes, warm.Bytes) {
		t.Fatal("caching changed the release executable bytes")
	}

	var generation string
	err = filepath.WalkDir(filepath.Join(base, windowsPartitionStoreName), func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			generation = path
			return fs.SkipAll
		}
		return err
	})
	if err != nil || generation == "" {
		t.Fatalf("find cached object: %v", err)
	}
	write(generation, "invalid data")
	if recovered := build(app, OptimizedProfile, toolchain, 42, 0); !bytes.Equal(original.Bytes, recovered.Bytes) {
		t.Fatal("recovering the object changed the executable bytes")
	}
	build(app, OptimizedProfile, toolchain, 42, 1)

	// Keep the generated source and header identical while changing a nested include.
	write(dependency, "#define NUMBER 41\n")
	build(app, OptimizedProfile, toolchain, 43, 0)
	build(app, OptimizedProfile, toolchain, 43, 1)
	app.CInputs[0] = nativeinput.NewFile("bridge.c", []byte("int bridge(void) { return 3; }\n"))
	build(app, OptimizedProfile, toolchain, 44, 1)
	differentSDK := toolchain
	differentSDK.SDKVersion += ".fixture"
	build(app, OptimizedProfile, differentSDK, 44, 0)
	build(app, LowProfile, toolchain, 44, -1)

	if data, err := os.ReadFile(oldRecord); err != nil || string(data) != "{}" {
		t.Fatalf("build changed the old cache namespace: %q, %v", data, err)
	}
}
