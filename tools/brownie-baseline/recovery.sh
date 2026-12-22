#!/usr/bin/env bash
# Never change the consumer's live installation or synthesize an approval.
set -euo pipefail
work=$(realpath "${1:?verification directory}")
brownie=$(realpath "${2:?Brownie checkout}")
bundle=$(realpath "${3:?3.70 control}")
previous=$(realpath "${4:?3.60 control}")
out="$work/recovery"
kit="$work/pkg/kit"
t=tools/brownie-baseline
mkdir "$out"
node "$t/gate.mjs" "$work/p0" --paired24 | cmp - "$work/p0/gate.json"
check_manifest() {
  test "$(sha256sum <"$1/bundle.json" | cut -d' ' -f1)" = "$2"
  (cd "$1"; jq -r '.files|to_entries[]|select(.value.sha256)|.value.sha256+"  "+.key' bundle.json | sha256sum -c --quiet --strict -)
}
check_manifest "$previous" f2215a7d21fb9c1b88222f729df7b1d4813edad9cad36ad4e0727ea023e7654c
check_manifest "$bundle" "$(jq -r .controlManifest "$kit/share/brownie/pair370.json")"
cp "$bundle/engine/fairy.lock" "$out/before.lock"
cp "$work/p0/engine24/fairy.lock" "$out/candidate.lock"
cp "$work/p0/gate.json" "$out/paired.json"
# Exercise actual candidate C, Rust and browser consumers between two prior installs.
tar -C "$previous" -czf "$out/previous.tar.gz" native web
tar -C "$work/p0/candidate" -czf "$out/candidate.tar.gz" native web
(cd "$out"; sha256sum *.tar.gz >archives.sha256)
python3 -B "$brownie/tools/verify-abi5-consumers.py" "$out/candidate.tar.gz" --previous "$out/previous.tar.gz" --report "$out/consumers.json" >"$out/consumers.log"
(cd "$out"; sha256sum -c --quiet archives.sha256)
# Brownie's current deployment authority pins language 21. Reproduce that control
# separately, then test the real switch and rollback implementation on fresh slots.
control="$out/control"
mkdir -p "$control/.build/native"
cp -a "$bundle/native" "$bundle/reference" "$control/"
cp -a "$bundle/engine" "$control/.build/native/"
bash "$t/test-web.sh" "$kit" "$bundle/engine" "$brownie/tools/web" "$(jq -r .web21 "$kit/share/brownie/pair370.json")" "$out/web21" >"$out/web.log"
node "$t/stage-web.mjs" "$bundle/web" "$out/web21" "$control/web"
(cd "$brownie"; python3 -B tools/abi5-bundle.py verify "$control") >"$out/verify.log"
python3 -B "$brownie/tools/verify-abi5-bundle.py" "$control" --previous "$previous" --upgrade-from-360 >"$out/switch.log"
python3 -B "$brownie/tools/verify-abi5-bundle.py" "$control" --previous "$bundle" >>"$out/switch.log"
cmp "$bundle/engine/fairy.lock" "$out/before.lock"
cmp "$work/p0/engine24/fairy.lock" "$out/candidate.lock"
cmp "$work/p0/gate.json" "$out/paired.json"
sha256sum "$out"/{before.lock,candidate.lock,paired.json,consumers.json,switch.log,control/bundle.json} >"$out/complete"
