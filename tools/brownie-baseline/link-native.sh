#!/usr/bin/env bash
# Run at the Fairy repository root. Only the frozen Brownie source is compiled.
set -euo pipefail
brownie=${1:?Brownie checkout}
objects=$(realpath "${2:?parent of native and reference object directories}")
out=${3:?new absolute directory}
bash tools/brownie-baseline/host-inputs.sh "$brownie" "$out"
src="$out/src"
host="$src/tools/abi5"
runtime="$src/native/runtime-engine"
cmp "$objects/native/fc5.h" "$objects/reference/fc5.h"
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
