#!/bin/sh
# Run from examples/engine_math. Keep all generated artifacts outside the example.
set -eu
src=$PWD
out=${1:?provide an absolute path to a new directory}
case "$out" in /*) ;; *) exit 2;; esac
mkdir "$out"
cp -R src fairy.toml "$out"
cd "$out"
"$FAIRYC" lock
"$FAIRYC" check --locked
"$FAIRYC" build --backend native --release
./build/engine-math
for fn in integrate transform; do
    for target in x86_64-linux-gnu wasm32-unknown-emscripten; do
        for variant in scalar simd128; do
            opt=--scalar suffix=-scalar feature=
            if [ "$variant" = simd128 ]; then
                opt=--simd128 suffix=-simd128 feature=-msimd128
            fi
            "$FAIRYC" experimental emit-batch --locked --layout soa --target "$target" --export "main::$fn" $opt
            d="$target-$fn-$variant"
            unzip -q "build/batch/$target-soa$suffix.zip" -d "$d"
            if [ "$variant" = simd128 ]; then
                grep -qx '#define FY_BATCH_LANES 4' "$d/batch.h"
            fi
            case "$target" in
                wasm*)
                    emcc -std=c11 -O3 -ffp-contract=off $feature --no-entry -sMODULARIZE -sENVIRONMENT=web,node \
                        -sALLOW_MEMORY_GROWTH -sMAXIMUM_MEMORY=32MB "$d/batch.c" -o "$d/kernel.mjs"
                    if [ "$variant" = simd128 ]; then
                        wasm-dis "$d/kernel.wasm" -o "$d/kernel.wat"
                        grep -q 'f32x4.mul' "$d/kernel.wat"
                        grep -q 'f32x4.add' "$d/kernel.wat"
                        if grep -q relaxed "$d/kernel.wat"; then exit 1; fi
                    fi ;;
                x86*)
                    set --
                    if [ "$variant" = simd128 ]; then
                        for symbol in open close run read size row reason; do
                            set -- "$@" "-Dfy_batch_$symbol=vector_$symbol"
                        done
                    fi
                    cc -std=c11 -Wall -Werror -O3 -ffp-contract=off "$@" -c "$d/batch.c" -o "$d/batch.o"
                    if [ "$variant" = simd128 ]; then
                        objdump -d "$d/batch.o" >"$d/kernel.s"
                        grep -qw mulps "$d/kernel.s"
                        grep -qw addps "$d/kernel.s"
                        if grep -Eq 'v(fm|fnm)(add|sub)' "$d/kernel.s"; then exit 1; fi
                    fi ;;
            esac
        done
        cmp "$target-$fn-scalar/batch.json" "$target-$fn-simd128/batch.json"
    done
    base=x86_64-linux-gnu-$fn
    cc -std=c11 -O3 -ffp-contract=off -I"$base-scalar" "$src/bench.c" \
        "$base-scalar/batch.o" "$base-simd128/batch.o" -o "$fn"
done
for trial in 1 2 3; do
    for fn in integrate transform; do
        "./$fn" >"$fn-native-$trial.csv"
        node "$src/bench.mjs" "wasm32-unknown-emscripten-$fn" >"$fn-wasm-$trial.csv"
    done
done
node "$src/report.mjs"
