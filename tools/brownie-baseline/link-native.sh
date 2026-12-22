#!/usr/bin/env bash
# Run at the Fairy repository root. Only the frozen Brownie source is compiled.
set -euo pipefail
brownie=${1:?Brownie checkout}
objects=$(realpath "${2:?parent of native and reference object directories}")
out=${3:?new absolute directory}
[[ "$out" == /* ]]
mkdir "$out" "$out/src"
src="$out/src"
cmp "$objects/native/fc5.h" "$objects/reference/fc5.h"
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
for profile in native reference; do
  obj="$objects/$profile"
  (cd "$obj"; jq -e --arg profile "$profile" '.profile==$profile and .schema=="fairyc.fc5-native/v1"' fc5.json >/dev/null; jq -r '.header+"  fc5.h",.object+"  fc5.o"' fc5.json | sha256sum --strict -c -)
  nm -g --defined-only "$obj/fc5.o" | awk '$3 !~ /^fc5_/ {exit 1} END {if(NR!=11)exit 1}'
  flags=(-pthread)
  if [[ $profile == reference ]]; then flags=(-DBC5_REFERENCE -fno-tree-vectorize); fi
  lib="$out/$profile"
  mkdir "$lib"
  gcc -std=gnu11 -D_GNU_SOURCE -O2 -fPIC "${flags[@]}" -shared -ffunction-sections -fdata-sections \
    -I"$src/include" -I"$obj" -I"$runtime" -Wl,--gc-sections,-z,defs,-soname,libbrownie.so.5,--version-script="$host/exports.map" \
    "$host/host.c" "$host/reference_clock.c" "$out/runtime.c" "$obj/fc5.o" -o "$lib/libbrownie.so.5"
  ln -s libbrownie.so.5 "$lib/libbrownie.so"
done
