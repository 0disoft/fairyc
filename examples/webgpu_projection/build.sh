#!/bin/sh
set -eu
cd "$(dirname "$0")"
fairyc="${FAIRYC:-fairyc}"
"$fairyc" experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --release --f32-bits --export main::sine=fairy_sin --export main::cosine=fairy_cos \
  --export main::distance=fairy_distance --export main::bearing=fairy_bearing \
  --export main::screen_x=fairy_x --export main::screen_y=fairy_y --output build/projection.zip
unzip -oq build/projection.zip -d build/site
cp index.html verify.mjs ../webgpu_move_x/renderer.mjs ../webgpu_move_x/sprite.wgsl build/site/
node measure.mjs
