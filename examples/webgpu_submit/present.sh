#!/bin/sh
# Run from examples/webgpu_submit with verify2.sh output.
set -eu
out=${1:?verified directory}
cc -O2 -std=c11 -Wall -Werror -DFY_X11 -I"$DAWN/include" dawn.c \
    "$DAWN/lib64/libwebgpu_dawn.a" -l:libX11.so.6 -l:libstdc++.so.6 -ldl -lm -lpthread -o "$out/present"
cd "$out"
./present --present hd.bin full.bin odd.bin
