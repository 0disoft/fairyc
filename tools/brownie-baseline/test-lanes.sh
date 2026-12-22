#!/usr/bin/env bash
# Requires the frozen native objects and host produced by link-native.sh.
set -euo pipefail
obj=$(realpath "${1:?native object directory}")
linked=$(realpath "${2:?linked profiles}")
out=$(realpath -m "${3:?new output directory}")
src=$linked/src
host=$src/tools/abi5
runtime=$src/native/runtime-engine
mkdir "$out"
(cd "$obj"; jq -er 'select(.profile=="native" and .schema=="fairyc.fc5-native/v1") | .header+"  fc5.h", .object+"  fc5.o"' fc5.json >"$out/inputs.sha256"; sha256sum --strict -c "$out/inputs.sha256")
go run -mod=readonly ./tools/brownie-baseline/lanes >"$out/lane.c"
gcc -O2 -c "$out/lane.c" -o "$out/lane.o"
objdump -d "$out/lane.o" >"$out/lane.asm"
gcc -O2 -std=gnu11 -D_GNU_SOURCE -pthread -I"$src/include" -I"$obj" -I"$runtime" -I"$src/tests/embed" \
  tools/brownie-baseline/lanes.c "$host/host.c" "$host/reference_clock.c" "$linked/runtime.c" \
  "$obj/fc5.o" "$out/lane.o" -Wl,--wrap=bc5_lane16,--wrap=bc5_stopped,--wrap=bc5_width -o "$out/lanes"
"$out/lanes" | tee "$out/test.log"
{
  echo 'operation,path,median_thread_cpu_ns_per_64KiB'
  LC_ALL=C sort -t, -k2,2 -k3,3 -k5,5n "$out/test.log" |
    awk -F, '$1=="sample" {k=$2 FS $3; if (++n[k]==4) print k FS $5}
      END {for(k in n) if(n[k]!=7) exit 1}'
} | tee "$out/medians.csv"
