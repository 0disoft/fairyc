package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/target"
)

func checkLockedNativeWorkspaceStatus(t *testing.T, root string, status int) {
	t.Helper()
	if runtime.GOOS == "linux" {
		for _, compiler := range []string{"gcc", "clang"} {
			for _, profile := range []string{"low", "optimized"} {
				t.Run(compiler+"/"+profile, func(t *testing.T) {
					args := []string{"experimental", "run-workspace", "--target", "x86_64-linux-gnu", "--cc", compiler, "--profile", profile, "--locked"}
					code, out, stderr := runForTest(args, root)
					prefix := fmt.Sprintf("native workspace status: %d (x86_64-linux-gnu, %s ", status, compiler)
					suffix := ", " + profile + ", lock verified)\n"
					if code != ExitSuccess || stderr != "" || !strings.HasPrefix(out, prefix) || !strings.HasSuffix(out, suffix) || strings.Count(out, "\n") != 1 {
						t.Fatalf("native workspace status: %d %q %q", code, out, stderr)
					}
				})
			}
		}
		return
	}
	for _, flags := range [][]string{nil, {"--release"}} {
		args, _ := nativeProofCommand(t, root, "run", flags...)
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			code, out, stderr := runForTest(args, root)
			if code != status || out != "" || stderr != "" {
				t.Fatalf("native workspace status: %d %q %q", code, out, stderr)
			}
		})
	}
}

func TestExperimentalLinuxVectorWorkspaceBuild(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux amd64 glibc and GCC")
	}
	root := t.TempDir()
	writeTestSource(t, root, "fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "test.cli.linux-workspace-build"
name = "client"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
	writeTestSource(t, root, "src/main.fy", nativeVectorClient)
	lockTestWorkspace(t, root)
	for index, profile := range []string{"low", "optimized"} {
		t.Run(profile, func(t *testing.T) {
			outputPath := "build/client-" + profile
			arguments := []string{
				"experimental", "build-workspace", "--target", string(target.X8664LinuxGNU),
				"--cc", "gcc", "--profile", profile, "--output", outputPath,
			}
			if index != 0 {
				arguments = append(arguments, "--locked")
			}
			code, stdout, stderr := runForTest(arguments, root)
			if code != ExitSuccess || stderr != "" || !strings.Contains(stdout, "built workspace: "+outputPath) {
				t.Fatalf("build: code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			path := filepath.Join(root, filepath.FromSlash(outputPath))
			artifact, err := os.ReadFile(path)
			if err != nil || len(artifact) < 4 || string(artifact[:4]) != "\x7fELF" {
				t.Fatalf("Linux build did not write an ELF executable: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, path).CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 41 || string(output) != "41" || ctx.Err() != nil {
				t.Fatalf("native: %v output=%q", err, output)
			}
		})
	}
}

func TestExperimentalLinuxWorkspaceBuildFailsClosedOutsideLinux(t *testing.T) {
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		t.Skip("Linux host executes the native build test")
	}
	root := t.TempDir()
	writeTestSource(t, root, "fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "test.cli.linux-workspace-host-boundary"
name = "client"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
	writeTestSource(t, root, "src/main.fy", nativeVectorClient)
	code, stdout, stderr := runForTest([]string{
		"experimental", "build-workspace", "--target", string(target.X8664LinuxGNU),
		"--cc", "gcc", "--profile", "low", "--output", "build/client",
	}, root)
	if code != ExitBuildFailure || stdout != "" || !strings.Contains(stderr, "requires linux/amd64") {
		t.Fatalf("non-Linux build: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "build", "client")); !os.IsNotExist(err) {
		t.Fatalf("unsupported host wrote an executable: %v", err)
	}
}

func TestExperimentalLinuxWorkspaceRunFailsClosedOutsideLinux(t *testing.T) {
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		t.Skip("Linux host executes the native run test")
	}
	root := t.TempDir()
	writeTestSource(t, root, "fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "test.cli.linux-workspace-run-host-boundary"
name = "client"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
	writeTestSource(t, root, "src/main.fy", nativeVectorClient)
	code, stdout, stderr := runForTest([]string{
		"experimental", "run-workspace", "--target", string(target.X8664LinuxGNU),
		"--cc", "gcc", "--profile", "low",
	}, root)
	if code != ExitBuildFailure || stdout != "" || !strings.Contains(stderr, "requires linux/amd64") {
		t.Fatalf("non-Linux run: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatalf("unsupported host wrote a build directory: %v", err)
	}
}

func TestExperimentalLinuxVectorWorkspaceRun(t *testing.T) {
	client := strings.NewReplacer(
		"import std::io as io;\n", "",
		"@effects(console)\n", "",
		"    assert(switch (io::write_i32(41)) { case .ok(n) : { n == 2 } case .err(_) : { false } });\n", "",
		"return 41;", "return 131;",
	).Replace(nativeVectorClient)
	for _, scenario := range []struct {
		name   string
		source string
		trap   bool
	}{
		{name: "ordinary-reserved-status", source: client},
		{name: "out-of-range-assertion", source: strings.Replace(client, "ref items, 0", "ref items, 1", 1), trap: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestSource(t, root, "fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "test.cli.linux-workspace-run"
name = "client"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
			writeTestSource(t, root, "src/main.fy", scenario.source)
			checkCode, checkOut, checkErr := runForTest([]string{"experimental", "check-workspace"}, root)
			if checkCode != ExitSuccess || checkErr != "" {
				t.Fatalf("workspace check: code=%d stdout=%q stderr=%q", checkCode, checkOut, checkErr)
			}
			if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
				t.Skip("native execution requires Linux amd64 glibc and GCC")
			}
			lockTestWorkspace(t, root)
			for index, profile := range []string{"low", "optimized"} {
				arguments := []string{"experimental", "run-workspace", "--target", string(target.X8664LinuxGNU),
					"--cc", "gcc", "--profile", profile}
				if index != 0 {
					arguments = append(arguments, "--locked")
				}
				code, stdout, stderr := runForTest(arguments, root)
				if scenario.trap {
					if code != ExitProgramTrap || stdout != "" || stderr != "trap: assertion-failed\n  at @sdk/stdlib/std/vec.fy:156:5\n" {
						t.Fatalf("%s: code=%d stdout=%q stderr=%q", profile, code, stdout, stderr)
					}
				} else if code != ExitSuccess || !strings.Contains(stdout, "native workspace status: 131 (") || stderr != "" {
					t.Fatalf("%s: code=%d stdout=%q stderr=%q", profile, code, stdout, stderr)
				}
			}
		})
	}
}
