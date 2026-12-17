package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/clihelp"
)

func TestNativeDeadlineArguments(t *testing.T) {
	const compile = clihelp.CompileTimeoutFlag
	const link = clihelp.LinkTimeoutFlag
	for _, command := range []string{"build", "run", "package"} {
		for _, flags := range [][]string{
			{compile}, {compile, "0"}, {compile, "01"}, {compile, "601"}, {compile, "+1"},
			{link, ""}, {link, "-1"}, {link, "1.5"}, {link, "1", link, "2"},
		} {
			missing := filepath.Join(t.TempDir(), "missing")
			code, out, diag := runForTest(append([]string{command}, flags...), missing)
			if code != ExitInvalidInvocation || out != "" ||
				!strings.Contains(strings.SplitN(diag, "\n", 2)[0], flags[0]) {
				t.Fatalf("%s %v: code %d, stdout %q, stderr %q", command, flags, code, out, diag)
			}
		}
	}
	options, err := parseStableNativeOptions("build", []string{compile, "600", link, "1"})
	if err != nil || options.control.CompileTimeout != 10*time.Minute || options.control.LinkTimeout != time.Second {
		t.Fatalf("incorrect parsed limits: %+v, %v", options.control, err)
	}
}

func TestNativeBuildFailurePreservesExecutableAndLock(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "windows" && runtime.GOOS != "linux") {
		t.Skip("requires a supported native toolchain")
	}
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	writeWorkspaceFile(t, root, "src/main.fy", `module main;
unsafe extern C fn i32 bridge();
fn i32 main() { return unsafe { bridge() }; }
`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/bridge.c"]}`)
	writeWorkspaceFile(t, root, "fairy.windows.json", `{"schema":"fairyc.windows-build/v1","subsystem":"console","sources":["native/bridge.c"]}`)
	writeWorkspaceFile(t, root, "native/bridge.c", "#include <stdint.h>\nint32_t bridge(void) { return 0; }\n")
	if code, _, diag := runForTest([]string{"check"}, root); code != ExitSuccess {
		t.Fatalf("check: %d %s", code, diag)
	}
	prepareLockedBuildFixture(t, root)
	args, _ := nativeProofCommand(t, root, "build")
	if runtime.GOOS == "linux" {
		args = append(args, "--json")
	} else if code, out, diag := runForTest([]string{"build", "--json"}, root); code != ExitInvalidInvocation || out != "" || !strings.Contains(diag, "requires --locked with --json") {
		t.Fatalf("MSVC JSON without native lock: %d %q %q", code, out, diag)
	}
	args = append(args, clihelp.CompileTimeoutFlag, "60", clihelp.LinkTimeoutFlag, "60")
	if code, _, diag := runForTest(args, root); code != ExitSuccess {
		t.Fatalf("baseline build: %d %s", code, diag)
	}
	name := "build/app"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	image := readNativeTestArtifact(t, root, name)
	lock := readNativeTestArtifact(t, root, "fairy.lock")
	for _, failure := range []struct {
		body, stage, detail string
	}{
		{"#error rejected_bridge\n", "compile", "native/bridge.c"},
		{"#include <stdint.h>\nextern int32_t missing_bridge_dependency(void);\nint32_t bridge(void) { return missing_bridge_dependency(); }\n", "link", "missing_bridge_dependency"},
	} {
		writeWorkspaceFile(t, root, "native/bridge.c", failure.body)
		code, out, diag := runForTest(args, root)
		if code != ExitBuildFailure || out != "" || !strings.Contains(diag, failure.stage) || !strings.Contains(diag, failure.detail) {
			t.Fatalf("%s failure: code %d, stdout %q, stderr %q", failure.stage, code, out, diag)
		}
		if !bytes.Equal(readNativeTestArtifact(t, root, name), image) || !bytes.Equal(readNativeTestArtifact(t, root, "fairy.lock"), lock) {
			t.Fatal("failed native build modified the previous executable or lock")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, diag strings.Builder
	if code := RunWithContext(ctx, args, root, strings.NewReader(""), &out, &diag); code != ExitBuildFailure ||
		out.Len() != 0 || !strings.Contains(diag.String(), "context canceled") ||
		!bytes.Equal(readNativeTestArtifact(t, root, name), image) {
		t.Fatalf("canceled build: code %d, stdout %q, stderr %q", code, out.String(), diag.String())
	}
}

func readNativeTestArtifact(t *testing.T, root, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
