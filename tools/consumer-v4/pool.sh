#!/bin/sh
set -eu
out=$1
mkdir "$out"
cp -R examples/frame/src examples/frame/fairy.toml examples/frame/native.c "$out/"
cd "$out"
"$FAIRYC" lock
for n in 1 2 4 8; do
    "$FAIRYC" experimental emit-batch --locked --target x86_64-linux-gnu --layout soa --workers "$n" --export main::advance
    unzip -q "build/batch/x86_64-linux-gnu-soa-w$n.zip" -d "$n"
    cc -std=c11 -O3 -Wall -Werror -pthread -Dsoa -I"$n" native.c "$n/batch.c" -o "$n/test"
    "./$n/test"
    sha256sum "$n/test"
done
