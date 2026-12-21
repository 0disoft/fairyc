#!/bin/sh
set -eu
sdk=$(realpath "${1:?Brownie Linux ABI 5 SDK}")
site=$(realpath "${2:?built Wasm directory}")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
"${CC:-cc}" -std=c11 -O2 -I"$sdk/include" "$sdk/examples/move_x_v1.c" \
    "$sdk/lib/libbrownie.so.5" -Wl,-rpath,"$sdk/lib" -o "$tmp/native"
"$tmp/native" "$sdk/examples/move_x_v1.brc" > "$tmp/native.jsonl"
codec=${BC5_CELL_CODEC:-"$site/abi5_runtime.c"}
"${CC:-cc}" -std=c11 -O2 -include "$codec" "$(dirname "$0")/compare_cells.c" -o "$tmp/cells"
"$tmp/cells" > "$tmp/cells.txt"
cd "$site"
node test.mjs "$sdk/examples/move_x_v1.brc" "$tmp/native.jsonl" "$tmp/cells.txt"
