#!/bin/sh
# Run from examples/scene with an absolute FAIRYC and Emscripten on PATH.
set -eu
out=${1:?fresh absolute directory}
case "$out" in /*) ;; *) exit 2;; esac
mkdir "$out"
cp scene.mjs ../webgpu_submit/renderer.mjs "$out"
cat ../webgpu_submit/vertex2.wgsl ../webgpu_submit/bindings.wgsl >"$out/scene.wgsl"
for name in batch engine_math webgpu_submit; do
    mkdir "$out/$name"
    cp -R "../$name/src" "../$name/fairy.toml" "$out/$name/"
    if [ "$name" != webgpu_submit ]; then (cd "$out/$name" && "$FAIRYC" lock); fi
done
cd "$out"
for fn in move_row cull3 transform; do
    set -- batch aos '' ''
    if [ "$fn" = transform ]; then set -- engine_math soa --simd128 -msimd128; fi
    (
        cd "$1"
        "$FAIRYC" experimental emit-batch --locked --target wasm32-unknown-emscripten \
          --layout "$2" --export "main::$fn" ${3:+"$3"}
        suffix=
        if [ "$fn" = transform ]; then suffix=-simd128; fi
        unzip -q "build/batch/wasm32-unknown-emscripten-$2$suffix.zip" -d "../$fn"
        cd "../$fn"
        if [ "$fn" = transform ]; then grep -qx '#define FY_BATCH_LANES 4' batch.h; fi
        emcc -std=c11 -O3 -ffp-contract=off ${4:+"$4"} --no-entry -fwasm-exceptions \
          -sSUPPORT_LONGJMP=wasm -sMODULARIZE -sENVIRONMENT=web -sALLOW_MEMORY_GROWTH \
          -sMAXIMUM_MEMORY=32MB batch.c -o kernel.mjs
    )
done
cd webgpu_submit
sed -i -e 's/\[22\]/[25]/g' -e 's/return \[1, n/return [2, 1, 1, 1, n/' \
    -e 's/2, 64, 64/2, 1920, 1080/' src/main.fy
"$FAIRYC" lock
"$FAIRYC" experimental emit-webgpu --locked
cp build/webgpu/scene.bin ..
