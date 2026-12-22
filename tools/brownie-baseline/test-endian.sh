#!/usr/bin/env bash
# Ubuntu AMD64. Build and run both examples outside their tracked directories.
set -euo pipefail
cli=$(realpath "${1:?fairyc}")
out=$(realpath -m "${2:?new output directory}")
mkdir "$out"
for example in endian_reads borrowed_workspace; do
  root="$out/$example"
  mkdir "$root"
  cp -r "examples/$example/src" "examples/$example/fairy.toml" "$root"
  (
    cd "$root"
    "$cli" lock
    "$cli" effects --json --trace >effects.json
    for backend in c native; do
      "$cli" build --backend "$backend" --release
      "build/${example//_/-}"
      echo "PASS $backend $example"
    done
  )
done
cd "$out/endian_reads"
"$cli" experimental build-lib --target wasm32-unknown-emscripten --cc emcc --release \
  --export main::probe=fairy_probe --export main::value=fairy_value --output build/read.zip
unzip -q build/read.zip -d build/web
node --input-type=module <<'JS'
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const {instance:{exports:e}}=await WebAssembly.instantiate(readFileSync('build/web/fairyc.wasm'));
e._initialize();
assert.equal(e.fairy_probe(),0);
const bytes=Uint8Array.fromHex('0080e1f2ff007ff801100223456789');
const view=new DataView(bytes.buffer);
for(let offset=0;offset<8;offset++)
  assert.equal(BigInt.asUintN(64,e.fairy_value(offset)),view.getBigUint64(offset,false));
for(const offset of [8,15,16,0xfffffffe,0xffffffff]) assert.equal(e.fairy_value(offset),0n);
console.log('PASS Wasm probe and DataView offsets 0..7, short, end and invalid inputs');
JS
