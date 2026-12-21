#!/bin/sh
set -eu
cd "$(dirname "$0")"
set -- experimental build-lib --target wasm32-unknown-emscripten --cc emcc --release --abi5-runtime
for name in roundtrip word width add sub mul div rem extend; do
    set -- "$@" --export "main::${name}=fairy_${name}"
done
"${FAIRYC:-fairyc}" "$@" --output build/runtime.zip
unzip -oq build/runtime.zip -d build/site
cp verify.mjs build/site/
node measure.mjs
