#!/bin/sh
set -eu
sdk=$(realpath "${1:?Brownie Linux ABI 5 SDK}")
site=$(realpath "${2:?built Wasm directory}")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
"${CC:-cc}" -std=c11 -O2 -I"$sdk/include" "$sdk/examples/move_x_v1.c" \
    "$sdk/lib/libbrownie.so.5" -Wl,-rpath,"$sdk/lib" -o "$tmp/native"
"$tmp/native" "$sdk/examples/move_x_v1.brc" > "$tmp/native.jsonl"
cd "$site"
node test.mjs "$sdk/examples/move_x_v1.brc" "$tmp/native.jsonl"
