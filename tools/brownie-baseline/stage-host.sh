#!/usr/bin/env bash
# Stage the reviewed Linux ABI 5 inputs in a fresh language 24 copy.
set -euo pipefail
brownie=${1:?Brownie checkout}
engine=$(realpath "${2:?converted workspace}")
[[ ! -e "$engine/host" && ! -e "$engine/fairy.host.json" ]]
node --input-type=module - "$engine" <<'JS'
import {verifyTree, migrated} from './tools/brownie-baseline/migrate24.mjs';
verifyTree(process.argv[2],migrated.engine,migrated.lock);
JS
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
bash tools/brownie-baseline/host-inputs.sh "$brownie" "$tmp/inputs"
src="$tmp/inputs/src"
dest="$engine/host"
mkdir "$dest"
cp "$src/tools/abi5/"{host.c,reference_clock.c,*.inc,*.h} "$src/include/"*.h \
   "$src/native/runtime-engine/compile_metrics.inc" "$tmp/inputs/runtime.c" tools/dev/fairyc-brownie/fc5.h "$dest/"
cp tools/dev/fairyc-brownie/bridge.c.inc "$dest/bridge.inc"
headers=$(cd "$dest" && printf '%s\n' *.h *.inc | jq -R . | jq -s 'sort')
jq --argjson headers "$headers" '{schema:"fairyc.host-library/v1",profile:"brownie-abi5",
  sources:["host.c","reference_clock.c","runtime.c"],headers:$headers,imports:.symbols}' \
  tools/dev/fairyc-brownie/web370.json >"$engine/fairy.host.json"
