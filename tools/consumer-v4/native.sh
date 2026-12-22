#!/bin/sh
set -eu
if [ "$#" -eq 1 ]; then
  exec node "$(dirname "$0")/loop.mjs" "$1"
fi
# Two-argument legacy dawnReplay. Never used for independent game evidence.
mkdir "$1"
cp "$2/scene.wgsl" "$1/"
cp "$2/committed.bin" "$1/scene.bin"
cc -O2 -std=c11 -Wall -Werror -I"$DAWN/include" examples/webgpu_submit/dawn.c \
  "$DAWN/lib64/libwebgpu_dawn.a" -l:libstdc++.so.6 -ldl -lm -lpthread -o "$1/render"
cd "$1"
./render
echo 'f8cdc9e02e2c5f2b3333b13f3d1a43cfa71cdf2e32e86d18b19ebc19a2c6d8d4  native.rgba' | sha256sum -c -
