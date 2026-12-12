package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

func TestCABIInstalledCMakeBundle(t *testing.T) {
	testCABIInstalledCMakeBundle(t, "c_record_library", "--abi-records", cbackend.CABIStaticLibraryABI,
		"C ABI record consumer passed", cABIRecordExports("records::"))
}

func TestCABIInstalledNestedCMakeBundle(t *testing.T) {
	testCABIInstalledCMakeBundle(t, "c_nested_record_library", "--abi-nested-records", cbackend.CABINestedRecordABI,
		"C ABI nested record consumer passed", cABINestedExports("records::"))
}

func TestCABIInstalledByteArrayCMakeBundle(t *testing.T) {
	testCABIInstalledCMakeBundle(t, "c_byte_array_library", "--abi-byte-arrays", cbackend.CABIByteArrayRecordABI,
		"C ABI byte array consumer passed", cABIByteArrayExports("records::"))
}

func TestCABIInstalledIntegerArrayCMakeBundle(t *testing.T) {
	testCABIInstalledCMakeBundle(t, "c_integer_array_library", "--abi-integer-arrays", cbackend.CABIIntegerArrayABI,
		"C ABI integer array consumer passed", cABIIntegerArrayExports("records::"))
}

func testCABIInstalledCMakeBundle(t *testing.T, example, mode, abi, passed string, exports []cbackend.CABIExport) {
	t.Helper()
	compiler, cmake := os.Getenv("FAIRYC_RELEASE_COMPILER"), os.Getenv("FAIRYC_CMAKE")
	if compiler == "" || cmake == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER and FAIRYC_CMAKE to verify the installed CMake bundle")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	root := cABICopyExample(t, example, "records")
	requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "lock"), publicCLIObservation{stdout: "lock updated\n"})
	if got := observePublicCLI(t, root, compiler, "check"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("prepare lock: %+v", got)
	}
	slices.Reverse(exports)
	args := []string{"build-lib", "--release", "--locked", mode}
	var symbols []string
	for _, export := range exports {
		args = append(args, "--export", export.Function+"="+export.Symbol)
		symbols = append(symbols, export.Symbol)
	}
	slices.Sort(symbols)
	build := func(output string, flags ...string) *zip.ReadCloser {
		t.Helper()
		command := append(slices.Clone(args), "--output", output)
		requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, append(command, flags...)...), publicCLIObservation{
			stdout: "built library: " + output + " (" + string(id) + ", lock verified)\n",
		})
		archive, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(output)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = archive.Close() })
		return archive
	}
	readMember := func(bundle *zip.ReadCloser, name string) []byte {
		t.Helper()
		data, err := fs.ReadFile(bundle, name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	plain := build("build/plain.zip")
	bundle := build("build/cmake.zip", "--cmake")
	archiveName, undefineTarget := "libfairyc_exports.a", "-U__x86_64__"
	if id == target.X8664WindowsMSVC {
		archiveName, undefineTarget = "fairyc_exports.lib", "/U_M_X64"
	}
	names := []string{cbackend.CABIHeader, archiveName, "FairyCConfig.cmake", "fairyc_library.json"}
	gotNames := func(bundle *zip.ReadCloser) []string {
		var names []string
		for _, member := range bundle.File {
			names = append(names, member.Name)
		}
		return names
	}
	if !slices.Equal(gotNames(plain), names[:2]) || !slices.Equal(gotNames(bundle), names) {
		t.Fatalf("bundle members: plain %v, CMake %v", gotNames(plain), gotNames(bundle))
	}
	if !bytes.Equal(readMember(plain, cbackend.CABIHeader), readMember(bundle, cbackend.CABIHeader)) {
		t.Fatal("the CMake option changed the public header")
	}
	var metadata cABICMakeMetadata
	if err := json.Unmarshal(readMember(bundle, "fairyc_library.json"), &metadata); err != nil {
		t.Fatal(err)
	}
	want := cABICMakeMetadata{
		Schema: "fairyc.cmake-library-bundle/v1", Target: id, ABI: abi,
		Header: cbackend.CABIHeader, Archive: archiveName, Symbols: symbols, Records: true,
	}
	if !reflect.DeepEqual(metadata, want) {
		t.Fatalf("metadata: %+v, want %+v", metadata, want)
	}

	bundleDir := filepath.Join(t.TempDir(), "relocated bundle")
	if err := os.Mkdir(bundleDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(bundleDir, name), readMember(bundle, name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	consumer, err := os.ReadFile(filepath.Join(root, "consumer.c"))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	writeTestSource(t, project, "consumer.c", `#if !defined(__STDC_VERSION__) || __STDC_VERSION__ != FAIRYC_EXPECTED_C_VERSION
#error CMake did not select the requested ISO C standard
#endif
`+string(consumer))
	writeTestSource(t, project, "CMakeLists.txt", `cmake_minimum_required(VERSION 3.25)
project(IndependentConsumer LANGUAGES C)
if(DEFINED FAIRYC_TEST_FLAGS)
  set(CMAKE_C_FLAGS "${CMAKE_C_FLAGS} ${FAIRYC_TEST_FLAGS}")
endif()
if(FAIRYC_TEST_WRONG_SYSTEM)
  set(CMAKE_SYSTEM_NAME Generic)
endif()
find_package(FairyC CONFIG REQUIRED PATHS "${FAIRYC_PACKAGE_DIR}" NO_DEFAULT_PATH)
find_package(FairyC CONFIG REQUIRED PATHS "${FAIRYC_PACKAGE_DIR}" NO_DEFAULT_PATH)
add_executable(consumer consumer.c)
target_link_libraries(consumer PRIVATE FairyC::Exports)
if(DEFINED FAIRYC_TEST_C_STANDARD)
  set_target_properties(consumer PROPERTIES C_STANDARD "${FAIRYC_TEST_C_STANDARD}" C_STANDARD_REQUIRED ON C_EXTENSIONS OFF)
  target_compile_definitions(consumer PRIVATE FAIRYC_EXPECTED_C_VERSION=${FAIRYC_TEST_C_VERSION}L)
endif()
if(MSVC)
  set_property(TARGET consumer PROPERTY MSVC_RUNTIME_LIBRARY MultiThreaded)
endif()
add_custom_target(run_consumer COMMAND $<TARGET_FILE:consumer> DEPENDS consumer VERBATIM)
`)
	configure := func(name string, flags ...string) (string, string, error) {
		binaryDir := filepath.Join(project, name)
		args := []string{"-S", project, "-B", binaryDir, "-DFAIRYC_PACKAGE_DIR=" + filepath.ToSlash(bundleDir)}
		output, err := runCABIConsumerCMake(t, cmake, project, append(args, flags...)...)
		return binaryDir, output, err
	}
	for _, standard := range []struct{ level, macro string }{{"11", "201112"}, {"17", "201710"}} {
		t.Run("c"+standard.level, func(t *testing.T) {
			binaryDir, output, err := configure("c"+standard.level,
				"-DFAIRYC_TEST_C_STANDARD="+standard.level, "-DFAIRYC_TEST_C_VERSION="+standard.macro)
			if err != nil {
				t.Fatalf("configure independent consumer: %v\n%s", err, output)
			}
			output, err = runCABIConsumerCMake(t, cmake, project, "--build", binaryDir, "--config", "Release", "--target", "run_consumer")
			if err != nil || !strings.Contains(output, passed) {
				t.Fatalf("build and run independent consumer: %v\n%s", err, output)
			}
		})
	}
	for _, tc := range []struct{ name, flag string }{
		{"wrong-system", "-DFAIRYC_TEST_WRONG_SYSTEM=ON"},
		{"wrong-c-target", "-DFAIRYC_TEST_FLAGS=" + undefineTarget},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, output, err := configure(tc.name, tc.flag)
			if err == nil || !strings.Contains(output, "Fairy C bundle target mismatch:") || !strings.Contains(output, string(id)) {
				t.Fatalf("wrong target should fail at configure time: %v\n%s", err, output)
			}
		})
	}
}

func runCABIConsumerCMake(t *testing.T, cmake, project string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, cmake, args...)
	command.Dir = project
	output, err := command.CombinedOutput()
	return string(output), err
}

func TestCABIInstalledNamedCMakeBundles(t *testing.T) {
	compiler, cmake := os.Getenv("FAIRYC_RELEASE_COMPILER"), os.Getenv("FAIRYC_CMAKE")
	if compiler == "" || cmake == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER and FAIRYC_CMAKE to verify named CMake bundles")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	bundleDir := filepath.Join(t.TempDir(), "two relocated bundles")
	if err := os.Mkdir(bundleDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"alpha", "beta"} {
		root := cABICopyExample(t, "c_byte_array_library", "records")
		if name == "beta" {
			source := filepath.Join(root, "src", "records.fy")
			data, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			writeTestSource(t, root, "src/records.fy", strings.ReplaceAll(string(data), "u8[32]", "u8[17]"))
		}
		requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "lock"), publicCLIObservation{stdout: "lock updated\n"})
		if got := observePublicCLI(t, root, compiler, "check"); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("prepare %s lock: %+v", name, got)
		}
		const output = "build/library.zip"
		requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "build-lib", "--release", "--locked",
			"--abi-byte-arrays", "--cmake", "--bundle-name", name, "--export", "records::wrap=fairy_"+name+"_wrap",
			"--output", output), publicCLIObservation{
			stdout: "built library: " + output + " (" + string(id) + ", lock verified)\n",
		})
		bundle, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(output)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = bundle.Close() })
		stem := "fairyc_" + name + "_exports"
		archive := "lib" + stem + ".a"
		if id == target.X8664WindowsMSVC {
			archive = stem + ".lib"
		}
		header := stem + ".h"
		metadataFile := "fairyc_" + name + "_library.json"
		names := []string{header, archive, "FairyC_" + name + "Config.cmake", metadataFile}
		if len(bundle.File) != len(names) {
			t.Fatalf("unexpected %s ZIP members: %v", name, bundle.File)
		}
		for _, member := range names {
			data, err := fs.ReadFile(bundle, member)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bundleDir, member), data, 0o600); err != nil {
				t.Fatal(err)
			}
			if member != metadataFile {
				continue
			}
			var metadata cABICMakeMetadata
			if err := json.Unmarshal(data, &metadata); err != nil {
				t.Fatal(err)
			}
			want := cABICMakeMetadata{
				Schema: "fairyc.cmake-library-bundle/v1", Target: id, ABI: cbackend.CABIByteArrayRecordABI,
				Header: header, Archive: archive, Symbols: []string{"fairy_" + name + "_wrap"}, Records: true,
			}
			if !reflect.DeepEqual(metadata, want) {
				t.Fatalf("metadata: %+v, want %+v", metadata, want)
			}
		}
	}

	project := t.TempDir()
	writeTestSource(t, project, "consumer.c", `#include "fairyc_alpha_exports.h"
#include "fairyc_beta_exports.h"
#include <stdio.h>
#if !defined(__STDC_VERSION__) || __STDC_VERSION__ != FAIRYC_EXPECTED_C_VERSION
#error CMake did not select the requested ISO C standard
#endif
_Static_assert(offsetof(struct fairyc_alpha_FairyDigest, generation) == 32, "alpha layout");
_Static_assert(offsetof(struct fairyc_beta_FairyDigest, generation) == 20, "beta layout");
_Static_assert(sizeof(((struct fairyc_alpha_FairyDigest *)0)->bytes) == 32, "alpha bytes");
_Static_assert(sizeof(((struct fairyc_beta_FairyDigest *)0)->bytes) == 17, "beta bytes");
int main(void) {
    struct fairyc_alpha_FairyDigest a = {{19}, 123};
    struct fairyc_beta_FairyDigest b = {{31}, 456};
    struct fairyc_alpha_FairyDigestEnvelope ar = fairy_alpha_wrap(a, 5);
    struct fairyc_beta_FairyDigestEnvelope br = fairy_beta_wrap(b, 8);
    if (ar.digest.bytes[0] != 19 || ar.digest.generation != 123 || ar.format != 5 ||
        br.digest.bytes[0] != 31 || br.digest.generation != 456 || br.format != 8) {
        return 1;
    }
    puts("two Fairy C libraries passed");
    return 0;
}
`)
	writeTestSource(t, project, "CMakeLists.txt", `cmake_minimum_required(VERSION 3.25)
project(TwoFairyLibraries LANGUAGES C)
find_package(FairyC_alpha CONFIG REQUIRED PATHS "${FAIRYC_PACKAGE_DIR}" NO_DEFAULT_PATH)
find_package(FairyC_beta CONFIG REQUIRED PATHS "${FAIRYC_PACKAGE_DIR}" NO_DEFAULT_PATH)
find_package(FairyC_alpha CONFIG REQUIRED PATHS "${FAIRYC_PACKAGE_DIR}" NO_DEFAULT_PATH)
add_executable(consumer consumer.c)
target_link_libraries(consumer PRIVATE FairyC_alpha::Exports FairyC_beta::Exports)
set_target_properties(consumer PROPERTIES C_STANDARD "${C_STANDARD}" C_STANDARD_REQUIRED ON C_EXTENSIONS OFF)
target_compile_definitions(consumer PRIVATE FAIRYC_EXPECTED_C_VERSION=${C_VERSION}L)
if(MSVC)
  set_property(TARGET consumer PROPERTY MSVC_RUNTIME_LIBRARY MultiThreaded)
endif()
add_custom_target(run_consumer COMMAND $<TARGET_FILE:consumer> DEPENDS consumer VERBATIM)
`)
	for _, standard := range []struct{ level, macro string }{{"11", "201112"}, {"17", "201710"}} {
		t.Run("c"+standard.level, func(t *testing.T) {
			build := filepath.Join(project, "build"+standard.level)
			output, err := runCABIConsumerCMake(t, cmake, project, "-S", project, "-B", build,
				"-DFAIRYC_PACKAGE_DIR="+filepath.ToSlash(bundleDir), "-DC_STANDARD="+standard.level, "-DC_VERSION="+standard.macro)
			if err != nil {
				t.Fatalf("configure independent consumer: %v\n%s", err, output)
			}
			output, err = runCABIConsumerCMake(t, cmake, project, "--build", build, "--config", "Release", "--target", "run_consumer")
			if err != nil || !strings.Contains(output, "two Fairy C libraries passed") {
				t.Fatalf("build and run independent consumer: %v\n%s", err, output)
			}
		})
	}
}
