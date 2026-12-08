package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/target"
)

const (
	cABICMakeMetadataName = "fairyc_library.json"
)

type cABICMakeMetadata struct {
	Schema  string    `json:"schema"`
	Target  target.ID `json:"target"`
	ABI     string    `json:"abi"`
	Header  string    `json:"header"`
	Archive string    `json:"archive"`
	Symbols []string  `json:"symbols"`
	Records bool      `json:"records"`
}

func cABICMakeMembers(id target.ID, library cbackend.CABILibrary, archive string) ([]cABILibraryMember, error) {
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
	default:
		return nil, fmt.Errorf("unsupported CMake library target %q", id)
	}
	metadata, err := json.MarshalIndent(cABICMakeMetadata{
		Schema: "fairyc.cmake-library-bundle/v1", Target: id, ABI: library.ABI,
		Header: library.HeaderName(), Archive: archive, Symbols: library.ExportedSymbols, Records: library.HasRecordExports,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	pkg, metadataName := "FairyC", cABICMakeMetadataName
	if library.BundleName != "" {
		pkg += "_" + library.BundleName
		metadataName = "fairyc_" + library.BundleName + "_library.json"
	}
	version := strings.TrimPrefix(library.ABI, "fairyc.c-static-library-abi/")
	config := fmt.Sprintf(cABICMakeConfig, version, id, system, compiler, probe, archive, library.HeaderName(), pkg)
	return []cABILibraryMember{
		{pkg + "Config.cmake", []byte(config)},
		{metadataName, append(metadata, '\n')},
	}, nil
}

const cABICMakeConfig = `# Fairy C C static library ABI %s
if(CMAKE_VERSION VERSION_LESS "3.25")
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "The Fairy C bundle requires CMake 3.25 or newer.")
  return()
endif()
if(NOT CMAKE_C_COMPILER_LOADED)
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "Enable the C language before finding %[8]s.")
  return()
endif()

set(_fairyc_expected_target "%[2]s")
if(NOT CMAKE_SYSTEM_NAME STREQUAL "%[3]s" OR
    NOT CMAKE_SIZEOF_VOID_P EQUAL 8 OR
    NOT CMAKE_C_COMPILER_ID MATCHES "%[4]s")
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "Fairy C bundle target mismatch: expected ${_fairyc_expected_target}.")
  return()
endif()

# Test the configured compiler's target, which may differ from the host.
function(_fairyc_probe_c_target result)
  set(CMAKE_TRY_COMPILE_TARGET_TYPE STATIC_LIBRARY)
  try_compile(matches SOURCE_FROM_CONTENT fairyc_target.c [=[
%[5]s]=] NO_CACHE)
  set("${result}" "${matches}" PARENT_SCOPE)
endfunction()
_fairyc_probe_c_target(_fairyc_compiler_matches)
if(NOT _fairyc_compiler_matches)
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "Fairy C bundle target mismatch: expected ${_fairyc_expected_target}.")
  return()
endif()

set(_fairyc_archive "${CMAKE_CURRENT_LIST_DIR}/%[6]s")
if(NOT EXISTS "${_fairyc_archive}" OR NOT EXISTS "${CMAKE_CURRENT_LIST_DIR}/%[7]s")
  set(%[8]s_FOUND FALSE)
  set(%[8]s_NOT_FOUND_MESSAGE "The Fairy C bundle is missing its archive or header.")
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

add_library(%[8]s::Exports STATIC IMPORTED)
set_target_properties(%[8]s::Exports PROPERTIES
  IMPORTED_LOCATION "${_fairyc_archive}"
  INTERFACE_INCLUDE_DIRECTORIES "${CMAKE_CURRENT_LIST_DIR}"
  INTERFACE_COMPILE_FEATURES c_std_11)
`
