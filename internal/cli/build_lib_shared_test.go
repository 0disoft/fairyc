package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestCABISharedLibraryInvocation(t *testing.T) {
	base := []string{"build-lib", "--shared", "--output", "build/test.zip", "--export", "main::value=fairy_value"}
	for _, flag := range []string{"--cxx23", "--abi-nested-records", "--abi-byte-arrays", "--abi-integer-arrays"} {
		if code, out, diag := runForTest(append(slices.Clone(base), flag), t.TempDir()); code != ExitInvalidInvocation || out != "" || diag == "" {
			t.Fatalf("shared with %s: %d %q %q", flag, code, out, diag)
		}
	}
	if !onLinuxAMD64() {
		if code, out, diag := runForTest(base, t.TempDir()); code != ExitInvalidInvocation || out != "" || !strings.Contains(diag, "requires Linux AMD64") {
			t.Fatalf("unsupported host: %d %q %q", code, out, diag)
		}
	}
}

func onLinuxAMD64() bool { return runtime.GOOS == "linux" && runtime.GOARCH == "amd64" }

func TestCABISharedLibraryConsumer(t *testing.T) {
	if !onLinuxAMD64() {
		t.Skip("requires Linux AMD64 for building and loading the shared preview")
	}
	cc, err := exec.LookPath("gcc")
	if err != nil {
		t.Fatal(err)
	}
	root := cABIExampleWorkspace(t)
	writeTestSource(t, root, "src/main.fy", `module main;
@repr(C) struct Pair { i32 left; i32 right; }
fn i32 helper(i32 value) { return value ^ 7; }
fn i32 value(i32 input) { return helper(input); }
fn Pair swap(Pair input) { return Pair{.left=input.right, .right=input.left}; }
`)
	if result := fixtureCLI(root, "check"); result.status != ExitSuccess || result.stderr != "" {
		t.Fatalf("create lock: %+v", result)
	}
	lockTestWorkspace(t, root)
	lock := readSourceFixture(t, root, "fairy.lock")
	for _, name := range []string{"", "sample"} {
		t.Run("bundle-"+name, func(t *testing.T) {
			output := "build/shared" + name + ".zip"
			args := []string{"build-lib", "--shared", "--locked", "--output", output,
				"--abi-records", "--export", "main::value=fairy_value", "--export", "main::swap=fairy_swap"}
			if name != "" {
				args = append(args, "--bundle-name", name, "--release")
			}
			built := fixtureCLI(root, args...)
			if built.status != ExitSuccess || built.stderr != "" || !strings.Contains(built.stdout, "built shared library: ") {
				t.Fatalf("build: %+v", built)
			}
			bundle := readSourceFixture(t, root, output)
			t.Run("offline-verify", func(t *testing.T) {
				t.Setenv("PATH", "")
				result := fixtureCLI(root, "verify-library", output, "--expected-sha256", fmt.Sprintf("%x", sha256.Sum256(bundle)))
				if result.status != ExitSuccess || result.stderr != "" || !strings.Contains(result.stdout, "2 export(s)") {
					t.Fatalf("verify: %+v", result)
				}
			})
			testSharedConsumer(t, cc, bundle, name)
			var out, diag strings.Builder
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if exit := RunWithContext(ctx, args, root, strings.NewReader(""), &out, &diag); exit != ExitBuildFailure ||
				out.Len() != 0 || !strings.Contains(diag.String(), "context canceled") ||
				!bytes.Equal(bundle, readSourceFixture(t, root, output)) {
				t.Fatalf("canceled shared build: %d %q %q", exit, out.String(), diag.String())
			}
		})
	}
	if !bytes.Equal(lock, readSourceFixture(t, root, "fairy.lock")) {
		t.Fatal("shared build changed the lock")
	}
}

func fixtureCLI(root string, args ...string) publicCLIObservation {
	status, out, diag := runForTest(args, root)
	return publicCLIObservation{status: status, stdout: out, stderr: diag}
}

func testSharedConsumer(t *testing.T, cc string, bundle []byte, bundleName string) {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		t.Fatal(err)
	}
	artifact := cbackend.CABILibrary{BundleName: bundleName}
	name := cdriver.CABISharedLibraryName(artifact.ArchiveStem())
	work := t.TempDir()
	stage := filepath.Join(work, "unpacked")
	var members []cABILibraryMember
	for _, member := range reader.File {
		data, err := fs.ReadFile(reader, member.Name)
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, cABILibraryMember{member.Name, data})
		writeTestSource(t, stage, member.Name, string(data))
	}
	report, err := cabi.ReadLibraryInterface(bytes.NewReader(readSourceFixture(t, stage, cABIInterfaceName(bundleName))))
	if err != nil || len(report.Records) != 1 {
		t.Fatalf("flat record report: %+v, %v", report, err)
	}
	image := readSourceFixture(t, stage, name)
	if _, err := cdriver.VerifyCABISharedLibrary(image, name, []string{"fairy_swap"}); err == nil || !strings.Contains(err.Error(), "exports differ") {
		t.Fatalf("unexpected symbol inventory result: %v", err)
	}
	if _, err := cdriver.VerifyCABISharedLibrary(image, "different.so", []string{"fairy_swap", "fairy_value"}); err == nil ||
		!strings.Contains(err.Error(), "SONAME differs") {
		t.Fatalf("wrong SONAME: %v", err)
	}
	testSharedReceiptMismatch(t, members, cABIVerificationName(bundleName))
	header, tag := artifact.HeaderName(), report.Records[0].Tag
	source := fmt.Sprintf(`#include "%s"
int main(void) {
    struct %s pair = {19, 23};
    pair = fairy_swap(pair);
    return fairy_value(45) != 42 || pair.left != 23 || pair.right != 19;
}
`, header, tag)
	writeTestSource(t, stage, "linked.c", source)
	writeTestSource(t, stage, "loaded.c", fmt.Sprintf(`#include "%s"
#include <dlfcn.h>
#include <string.h>
int main(int argc, char **argv) {
    if (argc != 2) return 1;
    void *handle = dlopen(argv[1], RTLD_NOW | RTLD_LOCAL);
    if (!handle) return 2;
    int32_t (*value)(int32_t);
    struct %[2]s (*swap)(struct %[2]s);
    void *proc = dlsym(handle, "fairy_value");
    if (!proc) return 3;
    memcpy(&value, &proc, sizeof value);
    proc = dlsym(handle, "fairy_swap");
    if (!proc) return 4;
    memcpy(&swap, &proc, sizeof swap);
    struct %[2]s pair = {19, 23};
    pair = swap(pair);
    if (value(45) != 42 || pair.left != 23 || pair.right != 19) return 5;
    if (dlsym(handle, "fairy_helper") != NULL) return 6;
    return dlclose(handle) != 0;
}
`, header, tag))
	flags := []string{"-std=c11", "-Wall", "-Wextra", "-Werror"}
	requirePublicCLIObservation(t, observePublicCLI(t, stage, cc,
		append(slices.Clone(flags), "linked.c", "./"+name, "-Wl,-rpath,$ORIGIN", "-o", "linked")...), publicCLIObservation{})
	requirePublicCLIObservation(t, observePublicCLI(t, stage, cc,
		append(slices.Clone(flags), "loaded.c", "-ldl", "-o", "loaded")...), publicCLIObservation{})
	moved := filepath.Join(work, "relocated bundle")
	if err := os.Rename(stage, moved); err != nil {
		t.Fatal(err)
	}
	requirePublicCLIObservation(t, observePublicCLI(t, work, filepath.Join(moved, "linked")), publicCLIObservation{})
	requirePublicCLIObservation(t, observePublicCLI(t, work, filepath.Join(moved, "loaded"),
		filepath.Join(moved, name)), publicCLIObservation{})
}

func testSharedReceiptMismatch(t *testing.T, members []cABILibraryMember, receiptName string) {
	t.Helper()
	index := slices.IndexFunc(members, func(member cABILibraryMember) bool { return member.name == receiptName })
	if index < 0 {
		t.Fatal("missing shared library receipt")
	}
	var receipt cABISharedVerification
	if err := json.Unmarshal(members[index].data, &receipt); err != nil {
		t.Fatal(err)
	}
	receipt.Loader.Needed = append(receipt.Loader.Needed, "libother.so")
	modified := slices.Clone(members)
	data, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	modified[index].data = data
	if _, err := verifyCABILibraryZIP(writeVerificationTestZIP(t, modified)); err == nil ||
		!strings.Contains(err.Error(), "dependencies differ") {
		t.Fatalf("mismatched loader receipt: %v", err)
	}
}
