#!/usr/bin/env bash
set -euo pipefail
cli=$(realpath "${1:?fairyc}")
codec=$(realpath "${2:?Brownie tools/abi5/cell_codec.h}")
work=$(realpath -m "${3:?new directory}")
b=$PWD/tools/brownie-baseline
mkdir "$work"
cp -r examples/fixed_integer/{src,fairy.toml} "$work"
cp "$codec" "$work/cell_codec.h"
cd "$work"
echo '730a9a06822c2099f39eea6c350604f6356c735a3988f265c3b392b9f5ac0161  cell_codec.h' | sha256sum --strict -c -
"$cli" lock
"$cli" effects --json --trace >effects.json
"$cli" run
"$cli" run --release
flags=(--export main::calculate=fairy_calculate --export main::status=fairy_status --release)
"$cli" build-lib "${flags[@]}" --output build/native.zip
"$cli" experimental build-lib --target wasm32-unknown-emscripten --cc emcc "${flags[@]}" --export main::probe=fairy_probe --output build/wasm.zip
unzip -q build/native.zip -d native
unzip -q build/wasm.zip -d wasm
gcc -std=c11 -Wall -Wextra -Werror -O2 -I. -Inative "$b/fixed.c" native/libfairyc_exports.a -o compare
./compare >native.txt
node "$b/fixed.mjs"
