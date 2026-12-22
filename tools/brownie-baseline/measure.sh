#!/usr/bin/env bash
# Run on an otherwise idle Linux host, with one affinity for all sets.
set -euo pipefail
work=$(realpath "${1:?verification directory}")
brownie=$(realpath "${2:?Brownie checkout}")
bundle=$(realpath "${3:?3.70 baseline}")
t=tools/brownie-baseline
root="$work/p0"
node "$t/gate.mjs" "$root" --paired24 | cmp - "$root/gate.json"
out="$work/performance"
mkdir "$out"
sha256sum "$root/gate.json" "$work/pkg/fairyc-consumer-linux-amd64.tar.gz" >"$out/inputs"
cp "$bundle/native/lib/libbrownie.so.5" "$out/control.so"
for i in 1 2 3; do
  cat /proc/sys/kernel/random/boot_id >"$out/$i.boot"
  grep '^Cpus_allowed_list:' /proc/self/status >>"$out/$i.boot"
  bash "$t/compare.sh" "$brownie" "$bundle/native" "$root/candidate/native/lib/libbrownie.so.5" "$out/$i"
done
sha256sum --quiet -c "$out/inputs"
