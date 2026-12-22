#!/bin/sh
# Run in examples/frame after verify.sh. Bind to four physical cores externally.
set -eu
root=$PWD
dest=${1:?absolute verification directory}
mkdir "$dest/math"
cp -R ../engine_math/src ../engine_math/fairy.toml "$dest/math"
cd "$dest/math"
"$FAIRYC" lock
"$FAIRYC" experimental emit-batch --locked --target x86_64-linux-gnu --workers 4 --layout soa --export main::integrate
unzip -q build/batch/x86_64-linux-gnu-soa-w4.zip
grep -q '^#define FY_BATCH_LANES 4' batch.h
for dir in "$dest/x86_64-linux-gnu-aos-w4" "$dest/math"; do
    echo "$dir"
    cc -std=c11 -O3 -Wall -Werror -pthread -I"$dir" "$root/bench.c" "$dir/batch.c" -o "$dir/bench"
    for run in 1 2 3; do "$dir/bench"; done
done
