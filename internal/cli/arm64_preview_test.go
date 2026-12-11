package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/target"
)

const arm64PreviewSource = `module main;
@repr(C) struct Pair { i64 left; i64 right; }
fn i32 scalar(i32 value) { return value; }
fn Pair identity(Pair value) { return value; }
fn i64 registers(i64 a, i64 b, i64 c, i64 d, i64 e, i64 f, Pair value, i64 tail) {
    if (a == 1 && b == 2 && c == 3 && d == 4 && e == 5 && f == 6
        && value.left == 7 && value.right == 8 && tail == 9) { return 123456789; }
    return 0;
}
fn i64 spilled(i64 a, i64 b, i64 c, i64 d, i64 e, i64 f, i64 g, Pair value, i64 tail) {
    if (a == 1 && b == 2 && c == 3 && d == 4 && e == 5 && f == 6 && g == 7
        && value.left == 8 && value.right == 9 && tail == 10) { return 1234567890; }
    return 0;
}
fn i32 main() { return scalar(42); }
`

func arm64PreviewWorkspace(t *testing.T) string {
	t.Helper()
	root := cABIExampleWorkspace(t)
	writeTestSource(t, root, "src/main.fy", arm64PreviewSource)
	return root
}

func TestARM64PreviewCommandContract(t *testing.T) {
	root := arm64PreviewWorkspace(t)
	id := string(target.AArch64LinuxGNU)
	code, out, stderr := runForTest([]string{"experimental", "target-spec", id}, root)
	var spec target.Spec
	if code != ExitSuccess || stderr != "" || json.Unmarshal([]byte(out), &spec) != nil ||
		spec.ID != target.AArch64LinuxGNU || spec.Architecture != "aarch64" || spec.CallingConvention != "aapcs64" ||
		spec.Stack.RedZoneBytes != 0 || !spec.Evidence.Emittable || spec.Evidence.Conformant || spec.Evidence.Supported {
		t.Fatalf("wrong ARM64 target evidence: %d %s %s", code, out, stderr)
	}
	code, out, stderr = runForTest([]string{"experimental", "emit-workspace-c", "--target", id}, root)
	if code != ExitSuccess || stderr != "" || !strings.Contains(out, "__AARCH64EL__") {
		t.Fatalf("ARM64 C emission: %d %s", code, stderr)
	}
	for _, check := range []struct {
		args []string
		want string
	}{
		{[]string{"experimental", "emit-workspace-cxx", "--target", id}, "supports C11 emission"},
		{[]string{"experimental", "build-workspace", "--target", id, "--cc", "clang", "--profile", "low", "--output", "build/app"}, "requires --cc gcc"},
		{[]string{"experimental", "build-workspace", "--target", id, "--cc", "gcc", "--profile", "low", "--output", "build/app", "--json"}, "requires the ARM64 preview target and --locked"},
		{[]string{"experimental", "build-lib", "--target", id, "--cc", "gcc", "--output", "build/lib.zip", "--export", "main::identity=fairy_identity", "--abi-nested-records"}, "flat integer records"},
	} {
		code, out, stderr := runForTest(check.args, root)
		if code != ExitInvalidInvocation || out != "" || !strings.Contains(stderr, check.want) {
			t.Errorf("%v: (%d, %q, %q), want %q", check.args, code, out, stderr, check.want)
		}
	}
}

func TestLinuxARM64PreviewBuildAndConsumer(t *testing.T) {
	testLinuxARM64PreviewBuildAndConsumer(t, "")
}

func TestReleaseInstalledLinuxARM64Preview(t *testing.T) {
	testLinuxARM64PreviewBuildAndConsumer(t, installedARM64PreviewCompiler(t))
}

func installedARM64PreviewCompiler(t *testing.T) string {
	t.Helper()
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" || runtime.GOOS != "linux" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to an extracted Linux ARM64 compiler")
	}
	if !filepath.IsAbs(compiler) {
		t.Fatal("FAIRYC_RELEASE_COMPILER must be an absolute executable path")
	}
	if runtime.GOARCH != "arm64" && (runtime.GOARCH != "amd64" ||
		!filepath.IsAbs(os.Getenv("FAIRYC_ARM64_QEMU_SYSROOT")) || !filepath.IsAbs(os.Getenv("FAIRYC_ARM64_QEMU_TOOL_DIR"))) {
		t.Skip("run installed ARM64 tests on Linux ARM64 or through release-candidate-smoke --qemu-sysroot")
	}
	return compiler
}

func requireLinuxARM64PreviewTools(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "arm64" && runtime.GOARCH != "amd64" {
		t.Skip("requires a Linux GCC toolchain")
	}
	sysroot := os.Getenv("FAIRYC_ARM64_QEMU_SYSROOT")
	if runtime.GOARCH == "amd64" && sysroot == "" {
		t.Skip("set FAIRYC_ARM64_QEMU_SYSROOT to test the cross-build with qemu-aarch64")
	}
	return sysroot
}

func arm64PreviewBuildRunner(t *testing.T, root, compiler string) func(...string) string {
	t.Helper()
	executable := compiler
	var prefix []string
	if compiler != "" && runtime.GOARCH == "amd64" {
		qemu, err := exec.LookPath("qemu-aarch64")
		if err != nil {
			t.Fatal(err)
		}
		executable = "env"
		prefix = []string{"PATH=" + os.Getenv("FAIRYC_ARM64_QEMU_TOOL_DIR") + ":" + os.Getenv("PATH"),
			qemu, "-L", os.Getenv("FAIRYC_ARM64_QEMU_SYSROOT"), compiler}
	}
	return func(args ...string) string {
		t.Helper()
		if compiler != "" {
			observed := observePublicCLI(t, root, executable, append(append([]string(nil), prefix...), args...)...)
			if observed.status != ExitSuccess || observed.stderr != "" {
				t.Fatalf("installed compiler %v: %+v", args, observed)
			}
			return observed.stdout
		}
		code, stdout, stderr := runForTest(args, root)
		if code != ExitSuccess || stderr != "" {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
		return stdout
	}
}

func executeARM64Preview(t *testing.T, root, sysroot, executable string, status int) {
	t.Helper()
	if runtime.GOARCH == "amd64" {
		qemu, err := exec.LookPath("qemu-aarch64")
		if err != nil {
			t.Fatal(err)
		}
		requirePublicCLIObservation(t, observePublicCLI(t, root, qemu, "-L", sysroot, executable), publicCLIObservation{status: status})
		return
	}
	requirePublicCLIObservation(t, observePublicCLI(t, root, executable), publicCLIObservation{status: status})
}

func testLinuxARM64PreviewBuildAndConsumer(t *testing.T, compiler string) {
	t.Helper()
	sysroot := requireLinuxARM64PreviewTools(t)
	cc := "gcc"
	if runtime.GOARCH == "amd64" {
		cc = "aarch64-linux-gnu-gcc"
	}
	root := arm64PreviewWorkspace(t)
	run := arm64PreviewBuildRunner(t, root, compiler)
	run("check")
	id := string(target.AArch64LinuxGNU)
	lock := readSourceFixture(t, root, lockfile.FileName)
	var status doctorTargetReport
	text := run("doctor", "--target", id, "--json")
	expectedBuild, expectedRun := "native", "native"
	// An installed ARM64 compiler running through qemu-user sees the guest
	// architecture. The outer smoke receipt owns the execution environment.
	if runtime.GOARCH == "amd64" && compiler == "" {
		expectedBuild, expectedRun = "cross", "target-host-required"
	}
	if err := json.Unmarshal([]byte(text), &status); err != nil || status.Build != expectedBuild || status.Execution != expectedRun || status.Distribution != "preview" ||
		!status.CompilerReady || status.ArchiverFound == nil || !*status.ArchiverFound || !status.RequiresPhysicalValidation {
		t.Fatalf("unexpected ARM64 policy: %s (%v)", text, err)
	}
	doctor := run("experimental", "doctor-target", id)
	if !strings.Contains(doctor, "native target: "+id+"\ncompiler: gcc\n") || !strings.Contains(doctor, "libc: glibc ") {
		t.Fatalf("unexpected ARM64 toolchain report: %s", doctor)
	}
	for _, pair := range []struct{ flag, receipt string }{{"low", "development"}, {"optimized", "release"}} {
		output := "build/app-" + pair.flag
		text := run("experimental", "build-workspace", "--target", id, "--cc", "gcc", "--profile", pair.flag,
			"--locked", "--json", "--output", output)
		var receipt workspaceBuildReceipt
		image := readSourceFixture(t, root, output)
		if err := json.Unmarshal([]byte(text), &receipt); err != nil || receipt.Target != id || receipt.Profile != pair.receipt ||
			receipt.LockSHA256 != fmt.Sprintf("%x", sha256.Sum256(lock)) || receipt.Artifact.Path != output ||
			receipt.Artifact.SHA256 != fmt.Sprintf("%x", sha256.Sum256(image)) {
			t.Fatalf("wrong ARM64 build receipt: %s (%v)", text, err)
		}
		elfImage, err := elf.NewFile(bytes.NewReader(image))
		if err != nil || elfImage.Machine != elf.EM_AARCH64 {
			t.Fatalf("built file is not an AArch64 image: %v", err)
		}
		if err := elfImage.Close(); err != nil {
			t.Fatal(err)
		}
		executeARM64Preview(t, root, sysroot, filepath.Join(root, filepath.FromSlash(output)), 42)
		if runtime.GOARCH == "arm64" {
			out := run("experimental", "run-workspace", "--target", id, "--cc", "gcc", "--profile", pair.flag, "--locked")
			if !strings.Contains(out, "native workspace status: 42") {
				t.Fatalf("unexpected native ARM64 result: %s", out)
			}
		}
	}
	const bundle = "build/arm.zip"
	run("experimental", "build-lib", "--target", id, "--cc", "gcc", "--output", bundle, "--locked", "--release", "--abi-records",
		"--export", "main::scalar=fairy_scalar", "--export", "main::identity=fairy_identity",
		"--export", "main::registers=fairy_registers", "--export", "main::spilled=fairy_spilled")
	run("verify-library", bundle)
	archive, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(bundle)))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	var report cabi.LibraryInterface
	var library []byte
	for _, file := range archive.File {
		data, err := readLibraryMember(file, maxCABILibraryHeaderBytes)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case file.Name == cbackend.CABIHeader:
			writeTestSource(t, root, "build/"+file.Name, string(data))
		case strings.HasSuffix(file.Name, ".a"):
			library = data
			writeTestSource(t, root, "build/libarm.a", string(data))
		case file.Name == cABIInterfaceName(""):
			report, err = cabi.ReadLibraryInterface(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if report.Target != target.AArch64LinuxGNU || len(report.Records) != 1 || report.Records[0].SizeBytes != 16 {
		t.Fatalf("wrong ARM64 C interface: %+v", report)
	}
	symbols := []string{"fairy_identity", "fairy_registers", "fairy_scalar", "fairy_spilled"}
	if err := cdriver.VerifyCABILibraryArchive(target.X8664LinuxGNU, library, symbols); err == nil || !strings.Contains(err.Error(), "ELF64") {
		t.Fatalf("AMD64 verifier accepted an ARM64 archive: %v", err)
	}
	writeTestSource(t, root, "build/consumer.c", fmt.Sprintf(`#include "fairyc_exports.h"
int main(void) {
    struct %[1]s input = {19, 23};
    struct %[1]s result = fairy_identity(input);
    if (fairy_scalar(42) != 42 || result.left != 19 || result.right != 23) return 1;
%[2]s
    return 0;
}
`, report.Records[0].Tag, arm64ConsumerArgumentChecks(report.Records[0].Tag)))
	tool, err := exec.LookPath(cc)
	if err != nil {
		t.Fatal(err)
	}
	consumer := filepath.Join(root, "build", "consumer")
	requirePublicCLIObservation(t, observePublicCLI(t, root, tool, "-std=c11", "-Wall", "-Wextra", "-Werror",
		"build/consumer.c", "build/libarm.a", "-o", consumer), publicCLIObservation{})
	executeARM64Preview(t, root, sysroot, consumer, ExitSuccess)
	if !bytes.Equal(readSourceFixture(t, root, lockfile.FileName), lock) {
		t.Fatal("ARM64 builds changed fairy.lock")
	}
}

// Both consumers check the last two integer argument registers, then the
// one-register-left case where the entire two-word Pair goes on the stack.
func arm64ConsumerArgumentChecks(tag string) string {
	return fmt.Sprintf(`    struct %[1]s registers = {7, 8};
    struct %[1]s spilled = {8, 9};
    if (fairy_registers(1, 2, 3, 4, 5, 6, registers, 9) != 123456789) return 2;
    if (fairy_spilled(1, 2, 3, 4, 5, 6, 7, spilled, 10) != 1234567890) return 3;`, tag)
}
