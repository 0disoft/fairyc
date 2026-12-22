#!/bin/sh
# Run here with an absolute FAIRYC, DAWN SDK, Node and Playwright.
set -eu
out=${1:?fresh absolute output directory}
case "$out" in /*) ;; *) exit 2;; esac
root=$PWD
mkdir "$out" "$out/src"
cp fairy.toml "$out"
cat vertex2.wgsl bindings.wgsl > "$out/scene.wgsl"
cd "$out"
for spec in '1 64 64 scene' '2 1280 720 hd' '3 1920 1080 full' '4 129 71 odd'; do
    set -- $spec
    sed -e 's/\[22\]/[25]/g' -e "s/return \\[1, n/return [2, $1, 1, 1, n/" \
        -e "s/2, 64, 64/2, $2, $3/" "$root/src/main.fy" >src/main.fy
    "$FAIRYC" lock
    "$FAIRYC" experimental emit-webgpu --locked
    cp build/webgpu/scene.bin "$4.bin"
done
cc -O2 -std=c11 -Wall -Werror -I"$DAWN/include" "$root/dawn.c" \
    "$DAWN/lib64/libwebgpu_dawn.a" -l:libstdc++.so.6 -ldl -lm -lpthread -o render
./render hd.bin full.bin odd.bin
echo 'f8cdc9e02e2c5f2b3333b13f3d1a43cfa71cdf2e32e86d18b19ebc19a2c6d8d4  native.rgba' | sha256sum -c -
for size in hd full odd; do
    mkdir "$size"
    cp "$size.bin" "$size/scene.bin"
    cp scene.wgsl "$size"
    (cd "$size" && ../render)
done
mkdir invalid
cp scene.wgsl invalid/
for offset in 4 8 12 16 20 68 76 140; do
    cp scene.bin invalid/scene.bin
    printf "\000\000\000\000" | dd of=invalid/scene.bin bs=1 seek="$offset" conv=notrunc status=none
    if (cd invalid && ../render) >invalid/log 2>&1; then exit 1; fi
    grep -q "^failed at line" invalid/log
done
node "$root/check.cjs" --v2
