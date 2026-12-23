#!/usr/bin/env bash
# Run at the Fairy repository root. Only the frozen Brownie source is compiled.
set -euo pipefail
brownie=${1:?Brownie checkout}
out=${2:?new absolute directory}
[[ "$out" == /* ]]
mkdir "$out" "$out/src"
src="$out/src"
git -C "$brownie" archive b2e7fdd0c3393e1787552c59dcda6bde8f2bd185 \
  include tools/abi5 native/runtime-engine tests/embed tests/consumers | tar -C "$src" -xf -
patch --batch --fuzz=0 -s "$src/tools/abi5/host.c" tools/brownie-baseline/native-host.patch
host="$src/tools/abi5"
patch --batch --fuzz=0 -s "$host/lanes.h" tools/brownie-baseline/native-lanes.patch
runtime="$src/native/runtime-engine"
# Retain the five reviewed GNU runtime sources and the compile-session hooks.
jq -r '.runtimeInputs[]|select(.path|contains("windows")|not)|.sha256+"  "+.path' "$runtime/transport.json" |
  sha256sum --strict -c -
{
  echo '#define FY_STD_SYSTEM_HEAP_MAX_ALIGNMENT_V0 ((size_t)16)'
  sed -e 's/@TRAP_EXIT_BASE@/192/g' -e 's/@TRAP_RECEIPT_INCLUDE@//g' -e 's/@TRAP_RECEIPT_WRITE@//g' internal/cruntime/stage0_scalar.c
  echo '#include "compile_metrics.inc"'
  cat internal/cstdlib/stage0_system_heap.c
  echo '#undef FY_STD_SYSTEM_HEAP_MALLOC_V0'
  echo '#undef FY_STD_SYSTEM_HEAP_FREE_V0'
  cat internal/cstdlib/stage0_{buffer,vector_storage,text_view}.c
} >"$out/runtime.c"
