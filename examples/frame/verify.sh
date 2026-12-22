#!/bin/sh
set -eu
root=$PWD
dest=${1:?absolute fresh directory}
case "$dest" in /*) ;; *) exit 2;; esac
mkdir "$dest" "$dest/demo"
sha256sum <"$FAIRYC" >"$dest/compiler.sha256"
cp -R src fairy.toml "$dest/demo"
cd "$dest/demo"
"$FAIRYC" lock
for layout in aos soa; do
    for width in 1 2 4 8; do
        for triple in x86_64-linux-gnu wasm32-unknown-emscripten; do
            dir="$dest/$triple-$layout-w$width"
            "$FAIRYC" experimental emit-batch --locked --target "$triple" --layout "$layout" --workers "$width" --export main::advance
            unzip -q "build/batch/$triple-$layout-w$width.zip" -d "$dir"
            case "$triple" in
                wasm*) emcc -std=c11 -O3 --no-entry -fwasm-exceptions -sSUPPORT_LONGJMP=wasm -sMODULARIZE -sALLOW_MEMORY_GROWTH -sMAXIMUM_MEMORY=32MB -sENVIRONMENT=worker "$dir/batch.c" -o "$dir/kernel.mjs" ;;
                *) cc -std=c11 -O3 -Wall -Werror -pthread -D"$layout" -I"$dir" "$root/native.c" "$dir/batch.c" -o "$dir/test"
                   "$dir/test" ;;
            esac
        done
    done
done
cd "$dest"
node "$root/check.cjs"
