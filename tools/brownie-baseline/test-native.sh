#!/usr/bin/env bash
set -euo pipefail
objects=$(realpath "${1:?object directories}")
out=$(realpath "${2:?linked profiles}")
sdk=$(realpath "${3:?reviewed Brownie SDK}")
src="$out/src"
tests="$src/tests/embed"
for p in native reference; do
  lib="$out/$p"
  export LD_LIBRARY_PATH="$lib"
  flags=(-pthread)
  if [[ $p == reference ]]; then flags=(-DBC5_REFERENCE -fno-tree-vectorize); fi
  gcc -std=gnu11 -D_GNU_SOURCE -O2 -I"$src/include" -I"$objects/$p" -I"$src/native/runtime-engine" \
    "${flags[@]}" tools/brownie-baseline/boundary.c "$src/tools/abi5/host.c" "$src/tools/abi5/reference_clock.c" \
    "$out/runtime.c" "$objects/$p/fc5.o" -o "$lib/boundary"
  "$lib/boundary"
  gcc -std=c11 -O2 -I"$src/include" tools/brownie-baseline/ranges.c -L"$lib" -lbrownie -o "$lib/ranges"
  "$lib/ranges"
  echo "PASS signed ranges ($p)"
  for t in abi5_cells abi5_reference; do
    gcc -std=c11 -O2 -I"$src/include" "$tests/$t.c" -L"$lib" -lbrownie -o "$lib/$t"
  done
  "$lib/abi5_cells" --dump | node "$tests/abi5_cells.mjs"
  arg=native
  if [[ $p == reference ]]; then arg=scalar-reference; fi
  "$lib/abi5_reference" "$arg" > "$lib/events"
done
cmp "$out/native/events" "$out/reference/events"
wc -l "$out/native/events"
export LD_LIBRARY_PATH="$out/native"
for t in abi5 abi5_engine abi5_proof abi5_extensions abi5_bulk abi5_dispatch abi5_tick abi5_composition abi5_route abi5_encoding; do
  gcc -std=gnu11 -O2 -I"$src/include" "$tests/$t.c" -L"$out/native" -lbrownie -pthread -o "$out/$t"
  "$out/$t" > "$out/$t.log"
  echo "PASS $t"
done
mkdir -p "$out/native/examples"
cp "$sdk/examples/move_x_v1.brc" "$out/native/examples/"
rustc --edition=2021 --crate-type=rlib --crate-name brownie_embed "$sdk/bindings/rust-v5/src/lib.rs" -o "$out/libbrownie_embed.rlib"
mkdir -p "$out/consumer"
cp "$src/tests/consumers/main.rs" "$out/consumer/"
rustc --edition=2021 "$out/consumer/main.rs" --extern brownie_embed="$out/libbrownie_embed.rlib" -Lnative="$out/native" -o "$out/consumer/run"
"$out/consumer/run"
