package cli

import (
	"bytes"
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestAppleSiliconPreviewCommandContract(t *testing.T) {
	root := arm64PreviewWorkspace(t)
	id := string(target.AArch64AppleDarwin)
	code, out, stderr := runForTest([]string{"experimental", "target-spec", id}, root)
	var spec target.Spec
	if code != ExitSuccess || stderr != "" || json.Unmarshal([]byte(out), &spec) != nil ||
		spec.Architecture != "aarch64" || spec.OperatingSystem != "darwin" || spec.ObjectFormat != "macho64" ||
		spec.CallingConvention != "apple-arm64" || spec.Stack.RedZoneBytes != 128 || !spec.Evidence.Emittable ||
		spec.Evidence.Conformant || spec.Evidence.Supported {
		t.Fatalf("wrong Apple Silicon target: %d %s %s", code, out, stderr)
	}
	if code, _, stderr := runForTest([]string{"check"}, root); code != ExitSuccess {
		t.Fatalf("write lock: %d %s", code, stderr)
	}
	lockTestWorkspace(t, root)
	lock := readSourceFixture(t, root, "fairy.lock")
	code, out, stderr = runForTest([]string{"experimental", "emit-workspace-c", "--target", id, "--locked"}, root)
	if code != ExitSuccess || stderr != "" || !strings.Contains(out, "defined(__arm64__)") || !strings.Contains(out, "defined(__MACH__)") {
		t.Fatalf("Apple Silicon C11 emission: %d %s", code, stderr)
	}
	if !bytes.Equal(readSourceFixture(t, root, "fairy.lock"), lock) {
		t.Fatal("locked Apple Silicon emission changed fairy.lock")
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"experimental", "build-workspace", "--target", id, "--cc", "gcc", "--profile", "low", "--output", "build/app"}, "requires --cc clang"},
		{[]string{"experimental", "emit-workspace-cxx", "--target", id}, "supports C11 emission"},
		{[]string{"experimental", "build-lib", "--target", id, "--cc", "clang", "--output", "build/lib.zip", "--export", "main::identity=fairy_identity", "--cmake"}, "without CMake"},
	} {
		code, out, stderr := runForTest(test.args, root)
		if code != ExitInvalidInvocation || out != "" || !strings.Contains(stderr, test.want) {
			t.Errorf("%v = (%d, %q, %q), want %q", test.args, code, out, stderr, test.want)
		}
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		code, out, stderr := runForTest([]string{"experimental", "run-workspace", "--target", id, "--cc", "clang", "--profile", "low", "--locked"}, root)
		if code != ExitBuildFailure || out != "" || !strings.Contains(stderr, "requires darwin/arm64") {
			t.Errorf("foreign host execution = (%d, %q, %q)", code, out, stderr)
		}
	}
}

func TestAppleSiliconPreviewRejectsReachableForeignCall(t *testing.T) {
	root := t.TempDir()
	writeEmitWorkspace(t, root, true)
	writeWorkspaceFile(t, root, "src/main.fy", cxxForeignWorkspace)
	code, out, stderr := runForTest([]string{"experimental", "emit-workspace-c", "--target", string(target.AArch64AppleDarwin)}, root)
	if code == ExitSuccess || out != "" || !strings.Contains(stderr, "foreign calls are unavailable in the Apple Silicon preview") {
		t.Fatalf("foreign call emission = (%d, %q, %q)", code, out, stderr)
	}
}
