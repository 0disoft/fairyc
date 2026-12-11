package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

const cABISharedCMakeSchema = "fairyc.cmake-shared-library-bundle/v1"
const cABICMakeSchema = "fairyc.cmake-library-bundle/v1"

type cABICMakeMetadata struct {
	Schema  string    `json:"schema"`
	Target  target.ID `json:"target"`
	ABI     string    `json:"abi"`
	Header  string    `json:"header"`
	Archive string    `json:"archive"`
	Symbols []string  `json:"symbols"`
	Records bool      `json:"records"`
}

type cABISharedCMakeMetadata struct {
	Schema  string                   `json:"schema"`
	Target  target.ID                `json:"target"`
	ABI     string                   `json:"abi"`
	Header  string                   `json:"header"`
	Library string                   `json:"library"`
	Loader  cdriver.CABISharedLoader `json:"loader"`
	Symbols []string                 `json:"symbols"`
	Records bool                     `json:"records"`
}

func cABICMakeMembers(id target.ID, library cbackend.CABILibrary, archive string, cxx23 bool) ([]cABILibraryMember, error) {
	return renderCMakeMembers(id, library, archive, cxx23, nil)
}

func renderCMakeMembers(id target.ID, library cbackend.CABILibrary, archive string, cxx23 bool, loader *cdriver.CABISharedLoader) ([]cABILibraryMember, error) {
	var system, compiler, probe string
	switch id {
	case target.X8664WindowsMSVC:
		system, compiler = "Windows", "^MSVC$"
		probe = `#if !defined(_M_X64) || defined(_M_ARM64EC)
#error "Fairy C requires x64 MSVC"
#endif
int fairyc_target_probe;
`
	case target.X8664LinuxGNU:
		system, compiler = "Linux", "^(GNU|Clang)$"
		probe = `#include <features.h>
#if !defined(__linux__) || !defined(__x86_64__) || !defined(__GLIBC__)
#error "Fairy C requires x86-64 Linux with glibc"
#endif
int fairyc_target_probe;
`
	case target.AArch64LinuxGNU:
		system, compiler = "Linux", "^GNU$"
		probe = `#include <features.h>
#if !defined(__linux__) || !defined(__aarch64__) || !defined(__AARCH64EL__) || !defined(__LP64__) || !defined(__GLIBC__)
#error "Fairy C requires little-endian AArch64 Linux with LP64 and glibc"
#endif
#if __GNUC__ < 13 || __GLIBC__ < 2 || (__GLIBC__ == 2 && __GLIBC_MINOR__ < 39)
#error "Fairy C requires GCC 13 and glibc 2.39 or newer"
#endif
int fairyc_target_probe;
`
	default:
		return nil, fmt.Errorf("unsupported CMake library target %q", id)
	}
	var description any
	kind, properties, fileKind := "STATIC", "", "archive"
	if loader == nil {
		description = cABICMakeMetadata{
			Schema: cABICMakeSchema, Target: id, ABI: library.ABI,
			Header: library.HeaderName(), Archive: archive, Symbols: library.ExportedSymbols, Records: library.HasRecordExports,
		}
	} else {
		kind, fileKind = "SHARED", "shared library"
		description = cABISharedCMakeMetadata{
			Schema: cABISharedCMakeSchema, Target: id, ABI: library.ABI,
			Header: library.HeaderName(), Library: archive, Loader: *loader,
			Symbols: library.ExportedSymbols, Records: library.HasRecordExports,
		}
		// The ELF verifier restricts every element to a portable token.
		// DT_NEEDED describes runtime requirements, not consumer link flags.
		properties = fmt.Sprintf(`  IMPORTED_SONAME "%s"
  FAIRYC_EXPORTED_SYMBOLS "%s"
  FAIRYC_NEEDED "%s"
`, loader.SONAME, strings.Join(library.ExportedSymbols, ";"), strings.Join(loader.Needed, ";"))
	}
	metadata, err := json.MarshalIndent(description, "", "  ")
	if err != nil {
		return nil, err
	}
	pkg, metadataName := cABICMakeNames(library.BundleName)
	version := strings.TrimPrefix(library.ABI, "fairyc.c-static-library-abi/")
	config := fmt.Sprintf(cABICMakeConfig, version, id, system, compiler, probe, archive, library.HeaderName(), pkg,
		strconv.FormatBool(cxx23), library.ExportedSymbols[0], kind, properties, strings.ToLower(kind), fileKind)
	return []cABILibraryMember{
		{pkg + "Config.cmake", []byte(config)},
		{metadataName, append(metadata, '\n')},
	}, nil
}

func cABICMakeNames(bundleName string) (string, string) {
	pkg := "FairyC"
	if bundleName != "" {
		pkg += "_" + bundleName
	}
	return pkg, cABIBundleStem(bundleName) + "_library.json"
}

const cABICMakeConfig = `# Fairy C C %[13]s library ABI %[1]s
if(CMAKE_VERSION VERSION_LESS "3.25")
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "The Fairy C bundle requires CMake 3.25 or newer.")
  return()
endif()
if(NOT CMAKE_C_COMPILER_LOADED AND NOT (%[9]s AND CMAKE_CXX_COMPILER_LOADED))
  set(%[8]s_FOUND FALSE)
  if(%[9]s)
    set(%[8]s_NOT_FOUND_MESSAGE "Enable C or CXX before finding %[8]s.")
  else()
    set(%[8]s_NOT_FOUND_MESSAGE "Enable the C language before finding %[8]s.")
  endif()
  return()
endif()

set(_fairyc_expected_target "%[2]s")
if(NOT CMAKE_SYSTEM_NAME STREQUAL "%[3]s" OR
    NOT CMAKE_SIZEOF_VOID_P EQUAL 8)
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "Fairy C bundle target mismatch: expected ${_fairyc_expected_target}.")
  return()
endif()

# Test the configured compiler's target, which may differ from the host.
function(_fairyc_probe_target compiler_id extension result)
  if(NOT compiler_id MATCHES "%[4]s")
    set("${result}" FALSE PARENT_SCOPE)
    return()
  endif()
  set(CMAKE_TRY_COMPILE_TARGET_TYPE STATIC_LIBRARY)
  try_compile(matches SOURCE_FROM_CONTENT "fairyc_target.${extension}" [=[
%[5]s]=] NO_CACHE)
  set("${result}" "${matches}" PARENT_SCOPE)
endfunction()
set(_fairyc_c_matches TRUE)
set(_fairyc_cxx_matches TRUE)
if(CMAKE_C_COMPILER_LOADED)
  _fairyc_probe_target("${CMAKE_C_COMPILER_ID}" c _fairyc_c_matches)
endif()
if(%[9]s AND CMAKE_CXX_COMPILER_LOADED)
  _fairyc_probe_target("${CMAKE_CXX_COMPILER_ID}" cpp _fairyc_cxx_matches)
endif()
if(NOT _fairyc_c_matches OR NOT _fairyc_cxx_matches)
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "Fairy C bundle target mismatch: expected ${_fairyc_expected_target}.")
  return()
endif()

set(_fairyc_archive "${CMAKE_CURRENT_LIST_DIR}/%[6]s")
if(NOT EXISTS "${_fairyc_archive}" OR NOT EXISTS "${CMAKE_CURRENT_LIST_DIR}/%[7]s")
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "The Fairy C bundle is missing its %[14]s or header.")
  return()
endif()
if(TARGET %[8]s::Exports)
  get_target_property(_fairyc_imported_archive %[8]s::Exports IMPORTED_LOCATION)
  if(NOT _fairyc_imported_archive STREQUAL _fairyc_archive)
    set(%[8]s_FOUND FALSE)
    set(%[8]s_NOT_FOUND_MESSAGE "%[8]s::Exports already points to a different library.")
  endif()
  return()
endif()

set(_fairyc_features "")
if(CMAKE_C_COMPILER_LOADED)
  list(APPEND _fairyc_features c_std_11)
endif()
if(%[9]s AND CMAKE_CXX_COMPILER_LOADED)
  # Link one symbol to check both the consumer language and this archive.
  function(_fairyc_probe_cxx result)
    set(CMAKE_TRY_COMPILE_TARGET_TYPE EXECUTABLE)
    if(MSVC)
      set(CMAKE_MSVC_RUNTIME_LIBRARY MultiThreaded)
    endif()
    try_compile(matches SOURCE_FROM_CONTENT fairyc_link.cpp [=[
#include "%[7]s"
static auto* volatile fairyc_probe_symbol = &%[10]s;
int main() { return fairyc_probe_symbol == nullptr; }
]=] NO_CACHE
      CMAKE_FLAGS "-DINCLUDE_DIRECTORIES=${CMAKE_CURRENT_LIST_DIR}"
      LINK_LIBRARIES "${_fairyc_archive}"
      CXX_STANDARD 23 CXX_STANDARD_REQUIRED ON CXX_EXTENSIONS OFF
      OUTPUT_VARIABLE output)
    set("${result}" "${matches}" PARENT_SCOPE)
    set(_fairyc_cxx_output "${output}" PARENT_SCOPE)
  endfunction()
  _fairyc_probe_cxx(_fairyc_cxx_links)
  if(NOT _fairyc_cxx_links)
    set(%[8]s_FOUND FALSE)
    set(%[8]s_NOT_FOUND_MESSAGE "Fairy C bundle C++23 compile/link probe failed:\n${_fairyc_cxx_output}")
    return()
  endif()
  list(APPEND _fairyc_features cxx_std_23)
endif()

add_library(%[8]s::Exports %[11]s IMPORTED)
set_target_properties(%[8]s::Exports PROPERTIES
%[12]s  IMPORTED_LOCATION "${_fairyc_archive}"
  INTERFACE_INCLUDE_DIRECTORIES "${CMAKE_CURRENT_LIST_DIR}"
  INTERFACE_COMPILE_FEATURES "${_fairyc_features}")
`
