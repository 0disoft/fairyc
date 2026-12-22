#!/usr/bin/env bash
set -euo pipefail
kit=$(realpath "${1:?consumer kit}")
objects=$(realpath "${2:?objects}")
out=$(realpath "${3:?linked profiles}")
src="$out/src"
base=tools/brownie-baseline
work=$(mktemp -d "$out/observation.XXXXXXXX")
cp -R "$base/host-poll" "$work/"
(
  cd "$work/host-poll"
  "$kit/bin/fairyc" effects --json --trace > ../allowed.json
  jq -e '.accepted and any(.functions[]; (.function|endswith("::due")) and .effects==[]) and any(.functions[]; (.function|endswith("::poll")) and .effects==["unknown"])' ../allowed.json >/dev/null
  echo '"main::poll" = "frame.update"' >> fairy.toml
  if "$kit/bin/fairyc" effects --json --trace > ../blocked.json 2> ../blocked.err; then exit 1; fi
  jq -e '.accepted==false and any(.diagnostics[]; .code=="E7103" and .related[0].role=="execution-call")' ../blocked.json >/dev/null
)
for p in native-o0 native reference; do
  obj="$objects/$p"
  opt=-O2
  if [[ $p == native-o0 ]]; then opt=-O0; fi
  jq -e --arg profile "$p" --arg opt "$opt" '.profile==$profile and (.flags|index($opt)!=null)' "$obj/fc5.json" >/dev/null
  (cd "$obj"; jq -r '.header+"  fc5.h",.object+"  fc5.o"' fc5.json | sha256sum --strict -c -)
  jq -S '.executionAudit' "$obj/fc5.json" > "$work/$p.json"
  cmp "$work/native-o0.json" "$work/$p.json"
  flags=(-pthread)
  if [[ $p == reference ]]; then flags=(-DBC5_REFERENCE -fno-tree-vectorize); fi
  gcc -std=gnu11 -D_GNU_SOURCE "$opt" -I"$src/include" -I"$obj" -I"$src/native/runtime-engine" "${flags[@]}" \
    "$base/observation.c" "$src/tools/abi5/host.c" "$src/tools/abi5/reference_clock.c" "$out/runtime.c" \
    "$obj/fc5.o" -Wl,--wrap=bc5_expired,--wrap=bc5_stopped -o "$work/$p"
  "$work/$p" > "$work/$p.events"
  cmp "$work/native-o0.events" "$work/$p.events"
done
cmp "$base/observation.events" "$work/native.events"
for t in abi5_deadline abi5_tick_interrupt abi5_tick priority; do
  file="$src/tests/embed/$t.c"
  if [[ $t == priority ]]; then file="$base/priority.c"; fi
  gcc -std=gnu11 -O2 -I"$src/include" "$file" -L"$out/native" -lbrownie -pthread -o "$work/$t"
  LD_LIBRARY_PATH="$out/native" "$work/$t"
  echo "PASS $t"
done
echo "PASS observation traces in $work"
