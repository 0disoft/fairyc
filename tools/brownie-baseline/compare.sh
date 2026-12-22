#!/usr/bin/env bash
# Trusted 3.70 SDK and the native library from the same run as record-native.
set -euo pipefail
repo=$(realpath "${1:?Brownie checkout}")
sdk=$(realpath "${2:?control native SDK}")
lib=$(realpath "${3:?candidate libbrownie.so.5}")
out=$(realpath -m "${4:?fresh results directory}")
base=$sdk/lib/libbrownie.so.5
mkdir "$out"
sha256sum "$base" "$lib" >"$out/libraries.sha256"
[[ $(cut -d' ' -f1 <"$out/libraries.sha256" | head -1) == 3dda70e8d4bff8f13191385b0d36eda07093cea6f911ebcb44a0875d2036740c ]]
[[ $(cut -d' ' -f1 <"$out/libraries.sha256" | sort -u | wc -l) == 2 ]]
for name in packets scalars; do
  git -C "$repo" show "b2e7fdd0c3393e1787552c59dcda6bde8f2bd185:tools/bench-abi5-$name.c" >"$out/$name.c"
  gcc -O2 -I"$sdk/include" "$out/$name.c" -ldl -o "$out/$name"
done
gcc -O2 -I"$sdk/include" tools/brownie-baseline/latency.c -ldl -o "$out/latency"
for i in {1..5}; do
  pair=("$base" "$lib")
  if ((i%2==0)); then pair=("$lib" "$base"); fi
  "$out/scalars" "${pair[@]}" "$sdk/examples/"{shipping,checkout,ratio}.brc >"$out/$i.cpu"
  "$out/packets" "${pair[@]}" >>"$out/$i.cpu"
  for j in 0 1; do "$out/latency" "${pair[j]}" >"$out/$i.$j.wall"; done
done
sha256sum --quiet -c "$out/libraries.sha256"
node tools/brownie-baseline/compare.mjs "$out" "$base" "$lib" | tee "$out/summary.json"
