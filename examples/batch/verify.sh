#!/bin/sh
# Run from examples/batch with an absolute FAIRYC binary and a fresh directory.
set -eu
root=$PWD
dest=${1:?absolute working directory required}
case "$dest" in /*) ;; *) exit 2;; esac
mkdir "$dest"
mkdir "$dest/demo"
cp -R src fairy.toml "$dest/demo"
cd "$dest/demo"
"$FAIRYC" lock
for target in x86_64-linux-gnu x86_64-windows-msvc wasm32-unknown-emscripten; do
    for layout in aos soa; do
        for fn in move_row cull checked_row; do
            dir="$dest/$target-$layout-$fn"
            "$FAIRYC" experimental emit-batch --locked --target "$target" --layout "$layout" --export "main::$fn"
            unzip -q "build/batch/$target-$layout.zip" -d "$dir"
            soa=0 cull=0 trap=0
            if [ "$layout" = soa ]; then soa=1; fi
            if [ "$fn" = cull ]; then cull=1; fi
            if [ "$fn" = checked_row ]; then trap=1; fi
            case "$target" in
                wasm*) emcc -std=c11 -O3 --no-entry -fwasm-exceptions -sSUPPORT_LONGJMP=wasm -sMODULARIZE -sALLOW_MEMORY_GROWTH -sENVIRONMENT=web -sMAXIMUM_MEMORY=32MB "$dir/batch.c" -o "$dir/kernel.mjs" ;;
                x86_64-linux*) cc -std=c11 -O3 -Wall -Werror -DSOA=$soa -DCULL=$cull -DTRAP=$trap -I"$dir" "$root/native.c" "$dir/batch.c" -o "$dir/test"
                    "$dir/test" ;;
            esac
        done
    done
done
mkdir "$dest/reference"
cp -R "$root/../sprite_batch_v2/src" "$root/../sprite_batch_v2/fairy.toml" "$dest/reference"
cd "$dest/reference"
"$FAIRYC" experimental build-lib --target wasm32-unknown-emscripten --cc emcc --frame-buffer-v2 --export main::move_axis=fairy_step --release --output build/batch.zip
unzip -q build/batch.zip -d "$dest/v2"
cp "$root/verify.mjs" "$dest"
