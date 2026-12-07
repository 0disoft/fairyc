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
	runCMake := func(args ...string) (string, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()
		command := exec.CommandContext(ctx, cmake, args...)
		command.Dir = project
		output, err := command.CombinedOutput()
		return string(output), err
	}
	configure := func(name string, flags ...string) (string, string, error) {
		binaryDir := filepath.Join(project, name)
		args := []string{"-S", project, "-B", binaryDir, "-DFAIRYC_PACKAGE_DIR=" + filepath.ToSlash(bundleDir)}
		output, err := runCMake(append(args, flags...)...)
		return binaryDir, output, err
	}
	for _, standard := range []struct{ level, macro string }{{"11", "201112"}, {"17", "201710"}} {
		t.Run("c"+standard.level, func(t *testing.T) {
			binaryDir, output, err := configure("c"+standard.level,
				"-DFAIRYC_TEST_C_STANDARD="+standard.level, "-DFAIRYC_TEST_C_VERSION="+standard.macro)
			if err != nil {
				t.Fatalf("configure independent consumer: %v\n%s", err, output)
			}
			output, err = runCMake("--build", binaryDir, "--config", "Release", "--target", "run_consumer")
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
