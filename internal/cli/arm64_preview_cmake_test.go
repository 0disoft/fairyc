package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/target"
)

func TestARM64PreviewCXX23LibraryEmission(t *testing.T) {
	program, prefix := cABIExampleProgram(t, arm64PreviewWorkspace(t), "main")
	profile, _ := workspaceEmissionProfile(target.AArch64LinuxGNU)
	exports := []cbackend.CABIExport{
		{Function: prefix + "identity", Symbol: "fairy_identity"},
		{Function: prefix + "scalar", Symbol: "fairy_scalar"},
	}
	options := cbackend.CABILibraryOptions{Records: true, Report: true}
	plain, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, options)
	if err != nil {
		t.Fatal(err)
	}
	options.CXX23 = true
	cxx, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, options)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cxx.Interface, plain.Interface) || cxx.Source != plain.Source ||
		!strings.Contains(cxx.Header, `extern "C"`) || !strings.Contains(cxx.Header, "static_assert(") {
		t.Fatal("the C++23 header must keep the ARM64 C implementation and interface")
	}
	members, err := cABICMakeMembers(target.AArch64LinuxGNU, cxx, "libfairyc_exports.a", true)
	if err != nil {
		t.Fatal(err)
	}
	if members[0].name != "FairyCConfig.cmake" || !bytes.Contains(members[0].data, []byte("__AARCH64EL__")) ||
		members[1].name != "fairyc_library.json" || !bytes.Contains(members[1].data, []byte(`"target": "aarch64-linux-gnu"`)) {
		t.Fatalf("unexpected ARM64 CMake members: %q, %q", members[0].name, members[1].name)
	}
}

func TestLinuxARM64PreviewCMakeConsumers(t *testing.T) {
	testLinuxARM64PreviewCMakeConsumers(t, "")
}

func TestReleaseInstalledLinuxARM64PreviewCMakeConsumers(t *testing.T) {
	testLinuxARM64PreviewCMakeConsumers(t, installedARM64PreviewCompiler(t))
}

func testLinuxARM64PreviewCMakeConsumers(t *testing.T, compiler string) {
	t.Helper()
	sysroot := requireLinuxARM64PreviewTools(t)
	cmake := os.Getenv("FAIRYC_CMAKE")
	if cmake == "" {
		cmake = "cmake"
	}
	root := arm64PreviewWorkspace(t)
	arm64PreviewBuildRunner(t, root, compiler)("check")
	lock := readSourceFixture(t, root, lockfile.FileName)
	id := string(target.AArch64LinuxGNU)
	for _, mode := range []struct {
		name, suffix string
		options      []string
		languages    []string
	}{
		{"cmake", "", []string{"--cmake"}, []string{"C"}},
		{"cxx23", "arm", []string{"--cmake", "--cxx23", "--bundle-name", "arm"}, []string{"C", "CXX"}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			run := arm64PreviewBuildRunner(t, root, compiler)
			output := "build/" + mode.name + ".zip"
			args := []string{"experimental", "build-lib", "--target", id, "--cc", "gcc", "--locked", "--abi-records",
				"--output", output, "--export", "main::scalar=fairy_scalar", "--export", "main::identity=fairy_identity",
				"--export", "main::registers=fairy_registers", "--export", "main::spilled=fairy_spilled"}
			run(append(args, mode.options...)...)
			data := readSourceFixture(t, root, output)
			digest := fmt.Sprintf("%x", sha256.Sum256(data))
			if text := run("verify-library", output, "--expected-sha256", digest); !strings.Contains(text, "verified library: "+id) {
				t.Fatalf("unexpected verification result: %s", text)
			}
			archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			pkg, _ := cABICMakeNames(mode.suffix)
			library := cbackend.CABILibrary{BundleName: mode.suffix}
			bundleDir := filepath.Join(t.TempDir(), "relocated bundle")
			for _, name := range []string{pkg + "Config.cmake", library.HeaderName(), "lib" + library.ArchiveStem() + ".a"} {
				body, err := fs.ReadFile(archive, name)
				if err != nil {
					t.Fatal(err)
				}
				writeTestSource(t, bundleDir, name, string(body))
			}
			reportData, err := fs.ReadFile(archive, cABIInterfaceName(mode.suffix))
			if err != nil {
				t.Fatal(err)
			}
			report, err := cabi.ReadLibraryInterface(bytes.NewReader(reportData))
			if err != nil || report.Target != target.AArch64LinuxGNU || report.ABI != cbackend.CABIStaticLibraryABI ||
				len(report.Records) != 1 || report.Records[0].SizeBytes != 16 {
				t.Fatalf("unexpected C ABI report: %+v (%v)", report, err)
			}
			for _, language := range mode.languages {
				t.Run(language, func(t *testing.T) {
					proveARM64CMakeConsumer(t, cmake, bundleDir, pkg, library.HeaderName(), report.Records[0].Tag, language, sysroot)
				})
			}
		})
	}
	if !bytes.Equal(readSourceFixture(t, root, lockfile.FileName), lock) {
		t.Fatal("ARM64 CMake builds changed fairy.lock")
	}
}

func proveARM64CMakeConsumer(t *testing.T, cmake, bundleDir, pkg, header, tag, language, sysroot string) {
	t.Helper()
	project := t.TempDir()
	extension := "c"
	compiler := "gcc"
	standard := `#if !defined(__STDC_VERSION__) || __STDC_VERSION__ != 201112L
#error CMake did not select C11
#endif`
	properties := "C_STANDARD 11 C_STANDARD_REQUIRED ON C_EXTENSIONS OFF"
	if language == "CXX" {
		extension, compiler = "cpp", "g++"
		standard = `#ifndef __cpp_if_consteval
#error CMake did not select C++23
#endif`
		properties = "CXX_EXTENSIONS OFF"
	}
	source := "consumer." + extension
	writeTestSource(t, project, source, fmt.Sprintf(`#include "%s"
%s
int main(void) {
    struct %[3]s input = {19, 23};
    struct %[3]s result = fairy_identity(input);
    if (fairy_scalar(-42) != -42 || result.left != 19 || result.right != 23) return 1;
%[4]s
    return 0;
}
`, header, standard, tag, arm64ConsumerArgumentChecks(tag)))
	writeTestSource(t, project, "CMakeLists.txt", fmt.Sprintf(`cmake_minimum_required(VERSION 3.25)
project(FairyArmConsumer LANGUAGES %s)
find_package(%s CONFIG REQUIRED PATHS "${FAIRYC_PACKAGE_DIR}" NO_DEFAULT_PATH)
add_executable(consumer %s)
target_link_libraries(consumer PRIVATE %s::Exports)
set_target_properties(consumer PROPERTIES %s)
file(GENERATE OUTPUT "${CMAKE_CURRENT_BINARY_DIR}/consumer-$<CONFIG>.path" CONTENT "$<TARGET_FILE:consumer>")
`, language, pkg, source, pkg, properties))

	configure := func(build string, flags ...string) (string, error) {
		return runCABIConsumerCMake(t, cmake, project,
			append([]string{"-S", project, "-B", build, "-DCMAKE_BUILD_TYPE=Release", "-DFAIRYC_PACKAGE_DIR=" + bundleDir}, flags...)...)
	}
	flags := []string{"-DCMAKE_" + language + "_COMPILER=" + compiler}
	wrongTarget := append(slices.Clone(flags), "-DCMAKE_"+language+"_FLAGS=-U__AARCH64EL__")
	if runtime.GOARCH == "amd64" {
		flags = []string{"-DCMAKE_" + language + "_COMPILER=aarch64-linux-gnu-" + compiler,
			"-DCMAKE_SYSTEM_NAME=Linux", "-DCMAKE_SYSTEM_PROCESSOR=aarch64"}
		wrongTarget = []string{"-DCMAKE_" + language + "_COMPILER=" + compiler}
	}
	build := filepath.Join(project, "build")
	if output, err := configure(build, flags...); err != nil {
		t.Fatalf("configure ARM64 consumer: %v\n%s", err, output)
	}
	if output, err := runCABIConsumerCMake(t, cmake, project, "--build", build, "--config", "Release"); err != nil {
		t.Fatalf("link ARM64 consumer: %v\n%s", err, output)
	}
	executable, err := os.ReadFile(filepath.Join(build, "consumer-Release.path"))
	if err != nil {
		t.Fatal(err)
	}
	executeARM64Preview(t, project, sysroot, string(executable), ExitSuccess)
	if output, err := configure(filepath.Join(project, "wrong-target"), wrongTarget...); err == nil ||
		!strings.Contains(output, "Fairy C bundle target mismatch: expected aarch64-linux-gnu") {
		t.Fatalf("wrong consumer target should be rejected at configure time: %v\n%s", err, output)
	}
}
