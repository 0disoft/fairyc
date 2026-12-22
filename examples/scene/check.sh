#!/bin/sh
# Run after build.sh with its site directory.
set -eu
root=$PWD
node --test report.test.mjs
cd "${1:?site}/batch"
"$FAIRYC" experimental emit-batch --locked --layout aos --target x86_64-linux-gnu --export main::cull3
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
unzip -q build/batch/x86_64-linux-gnu-aos.zip -d "$dir"
cc -std=c11 -O2 -Wall -Werror -I"$dir" "$dir/batch.c" "$root/bounds.c" -o "$dir/bounds"
"$dir/bounds"
