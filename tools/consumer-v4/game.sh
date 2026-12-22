#!/bin/sh
set -eu
out=$1
mkdir "$out"
cp -R examples/batch "$out/kernel"
cp -R examples/webgpu_submit "$out/scene"
cp examples/webgpu_submit/renderer.mjs "$out/"
cp tools/consumer-v4/scenario.mjs tools/consumer-v4/game.mjs "$out/"
cat examples/webgpu_move_x/sprite.wgsl examples/webgpu_submit/bindings.wgsl >"$out/scene.wgsl"
(
  cd "$out/kernel"
  "$FAIRYC" lock
  "$FAIRYC" experimental emit-batch --locked --target wasm32-unknown-emscripten --layout aos --workers 2 --export main::move_row
  unzip -q build/batch/wasm32-unknown-emscripten-aos-w2.zip -d ..
  cd ../scene
  "$FAIRYC" lock
  "$FAIRYC" experimental emit-webgpu --locked
  cp build/webgpu/scene.bin ..
)
cd "$out"
emcc -std=c11 -O3 --no-entry -fwasm-exceptions -sSUPPORT_LONGJMP=wasm -sMODULARIZE -sALLOW_MEMORY_GROWTH -sMAXIMUM_MEMORY=32MB -sENVIRONMENT=worker batch.c -o kernel.mjs
