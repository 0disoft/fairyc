#!/usr/bin/env bash
set -euo pipefail
work=$(realpath "${1:?P0 run}")
out=$(realpath -m "${2:?new measurements}")
mkdir "$out"
src="$work/linked/src"
b=tools/brownie-baseline
for profile in native-o0 native; do
  obj="$work/objects/$profile"
  for mode in plain counted; do
    flags=()
    if [[ $mode == counted ]]; then flags=(-DCOUNT_READS -Wl,--wrap=bc5_expired,--wrap=bc5_stopped); fi
    exe="$out/$profile-$mode"
    gcc -std=gnu11 -D_GNU_SOURCE -O2 -pthread "${flags[@]}" -I"$src/include" -I"$obj" -I"$src/native/runtime-engine" \
      "$b/cost.c" "$src/tools/abi5/host.c" "$src/tools/abi5/reference_clock.c" "$work/linked/runtime.c" "$obj/fc5.o" -o "$exe"
    "$exe" >"$exe.txt"
  done
done
node "$b/cost.mjs" "$work" "$out" >"$out/cost.json"
