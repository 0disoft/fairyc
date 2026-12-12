package cli

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

func TestCABILibraryCXXReservedNames(t *testing.T) {
	root := cABIExampleWorkspace(t)
	writeTestSource(t, root, "src/rejections.fy", `module rejections;
@repr(C) struct class { i32 value; }
@repr(C) struct int64_t { i32 value; }
@repr(C) struct Record { i32[3] template; }
@repr(C) struct Box { Record record; }
fn class tag(class value) { return value; }
fn int64_t header_name(int64_t value) { return value; }
fn Box field(Box value) { return value; }
`)
	program, prefix := cABIExampleProgram(t, root, "rejections")
	for _, tc := range []struct{ fn, diagnostic string }{
		{"tag", `record "class"`},
		{"header_name", `record "int64_t"`},
		{"field", `record "Record" field "template"`},
	} {
		t.Run(tc.fn, func(t *testing.T) {
			exports := []cbackend.CABIExport{{Function: prefix + tc.fn, Symbol: "fairy_identity"}}
			options := cbackend.CABILibraryOptions{IntegerArrays: true}
			if _, err := cbackend.EmitCABILibraryWithOptions(program, exports, cbackend.Stage0Profile(), options); err != nil {
				t.Fatalf("existing C export rejected: %v", err)
			}
			options.CXX23 = true
			if _, err := cbackend.EmitCABILibraryWithOptions(program, exports, cbackend.Stage0Profile(), options); err == nil ||
				!strings.Contains(err.Error(), tc.diagnostic+": reserved identifier") {
				t.Fatalf("wrong C++23 diagnostic: %v", err)
			}
		})
	}
}

func TestCABIInstalledCXX23Bundle(t *testing.T) {
	compiler, cmake := os.Getenv("FAIRYC_RELEASE_COMPILER"), os.Getenv("FAIRYC_CMAKE")
	if compiler == "" || cmake == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER and FAIRYC_CMAKE to verify the installed C++23 bundle")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	root := cABICopyExample(t, "c_integer_array_library", "records")
	writeTestSource(t, root, "src/scalar.fy", "module scalar; fn i32 keep(i32 value) { return value; }\n")
	requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "lock"), publicCLIObservation{stdout: "lock updated\n"})
	if got := observePublicCLI(t, root, compiler, "check"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("prepare lock: %+v", got)
	}
	const output = "build/cxx.zip"
	args := []string{"build-lib", "--release", "--locked", "--abi-integer-arrays", "--verify-bundle",
		"--cxx23", "--cmake", "--bundle-name", "arrays", "--output", output, "--export", "scalar::keep=fairy_keep"}
	for _, export := range cABIIntegerArrayExports("records::") {
		args = append(args, "--export", export.Function+"="+export.Symbol)
	}
	requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, args...), publicCLIObservation{
		stdout: "built library: " + output + " (" + string(id) + ", lock verified)\n",
	})
	bundle, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(output)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bundle.Close() })
	archive, undefineTarget := "libfairyc_arrays_exports.a", "-U__x86_64__"
	if id == target.X8664WindowsMSVC {
		archive, undefineTarget = "fairyc_arrays_exports.lib", "/U_M_X64"
	}
	bundleDir := filepath.Join(t.TempDir(), "relocated bundle")
	if err := os.Mkdir(bundleDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"FairyC_arraysConfig.cmake", "fairyc_arrays_exports.h", archive} {
		data, err := fs.ReadFile(bundle, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bundleDir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	project := t.TempDir()
	writeTestSource(t, project, "consumer.cpp", `#include "fairyc_arrays_exports.h"
#include <cstdio>
#include <type_traits>

#if !defined(__cpp_if_consteval)
#error CMake did not select C++23
#endif
static_assert(std::is_standard_layout_v<fairyc_arrays_FairyBatch>);
static_assert(alignof(fairyc_arrays_FairyWords) == 2);
static_assert(offsetof(fairyc_arrays_FairyBatch, version) == 24);
#ifdef FAIRYC_TEST_MIXED
extern "C" int check_from_c(void);
#endif
int main() {
    const fairyc_arrays_FairyWords words{{13, 65535, 17}, 81};
    const fairyc_arrays_FairyReadings readings{{INT32_MIN, 0, INT32_MAX}, 9};
    const auto updated = fairy_words_replace_marker(words, 61);
    const auto batch = fairy_integer_arrays_wrap(readings, updated, 42);
    if (fairy_keep(-37) != -37 || updated.marker != 61 || batch.words.marker != 61 ||
        batch.words.words[0] != 13 || batch.words.words[1] != 65535 || batch.words.words[2] != 17 ||
        batch.readings.values[0] != INT32_MIN || batch.readings.values[1] != 0 ||
        batch.readings.values[2] != INT32_MAX || batch.readings.flags != 9 || batch.version != 42) {
        return 1;
    }
#ifdef FAIRYC_TEST_MIXED
    if (!check_from_c()) return 2;
#endif
    std::puts("Fairy C C++23 consumer passed");
}
`)
	writeTestSource(t, project, "consumer.c", `#include "fairyc_arrays_exports.h"
#if !defined(__STDC_VERSION__) || __STDC_VERSION__ != 201710L
#error CMake did not select C17
#endif
int check_from_c(void) { return fairy_keep(31) == 31; }
`)
	writeTestSource(t, project, "CMakeLists.txt", `cmake_minimum_required(VERSION 3.25)
project(FairyConsumer LANGUAGES CXX)
if(FAIRYC_TEST_MIXED)
  enable_language(C)
endif()
if(DEFINED FAIRYC_TEST_FLAGS)
  set(CMAKE_CXX_FLAGS "${CMAKE_CXX_FLAGS} ${FAIRYC_TEST_FLAGS}")
endif()
find_package(FairyC_arrays CONFIG REQUIRED PATHS "${FAIRYC_PACKAGE_DIR}" NO_DEFAULT_PATH)
add_executable(consumer consumer.cpp)
target_link_libraries(consumer PRIVATE FairyC_arrays::Exports)
set_target_properties(consumer PROPERTIES CXX_EXTENSIONS OFF)
if(FAIRYC_TEST_MIXED)
  target_sources(consumer PRIVATE consumer.c)
  target_compile_definitions(consumer PRIVATE FAIRYC_TEST_MIXED)
  set_target_properties(consumer PROPERTIES C_STANDARD 17 C_STANDARD_REQUIRED ON C_EXTENSIONS OFF)
endif()
if(MSVC)
  set_property(TARGET consumer PROPERTY MSVC_RUNTIME_LIBRARY MultiThreaded)
endif()
add_custom_target(run_consumer COMMAND $<TARGET_FILE:consumer> DEPENDS consumer VERBATIM)
`)
	configure := func(name string, flags ...string) (string, string, error) {
		t.Helper()
		buildDir := filepath.Join(project, name)
		args := []string{"-S", project, "-B", buildDir, "-DFAIRYC_PACKAGE_DIR=" + filepath.ToSlash(bundleDir)}
		log, err := runCABIConsumerCMake(t, cmake, project, append(args, flags...)...)
		return buildDir, log, err
	}
	for _, tc := range []struct{ name, mixed string }{{"cxx-only", "OFF"}, {"c-and-cxx", "ON"}} {
		t.Run(tc.name, func(t *testing.T) {
			buildDir, log, err := configure(tc.name, "-DFAIRYC_TEST_MIXED="+tc.mixed)
			if err != nil {
				t.Fatalf("configure C++23 consumer: %v\n%s", err, log)
			}
			log, err = runCABIConsumerCMake(t, cmake, project, "--build", buildDir, "--config", "Release", "--target", "run_consumer")
			if err != nil || !strings.Contains(log, "Fairy C C++23 consumer passed") {
				t.Fatalf("build and run C++23 consumer: %v\n%s", err, log)
			}
		})
	}
	t.Run("wrong-cxx-target", func(t *testing.T) {
		_, log, err := configure("wrong-target", "-DFAIRYC_TEST_FLAGS="+undefineTarget)
		if err == nil || !strings.Contains(log, "Fairy C bundle target mismatch:") || !strings.Contains(log, string(id)) {
			t.Fatalf("wrong C++ compiler target should fail at configure time: %v\n%s", err, log)
		}
	})
}
