#!/usr/bin/env bash
# Run at the Fairy repository root with an installed Linux kit.
set -euo pipefail
kit=$(realpath "${1:?installed kit}")
brownie=$(realpath "${2:?Brownie checkout}")
bundle=$(realpath "${3:?3.70 control bundle}")
control=$(realpath "${4:?control.json}")
work=$(realpath -m "${5:?new work directory}")
digest=${6:?approved review SHA-256}
paired=()
case ${7:-control} in
  control) ;;
  --paired24) paired=(--paired24) ;;
  *) exit 2 ;;
esac
b=tools/brownie-baseline
engine="$bundle/engine"
mkdir "$work"
mkdir "$work/objects" "$work/pkg"
ln -s "$kit" "$work/pkg/kit"
(cd "$kit"; sha256sum --quiet -c SHA256SUMS)
status=0
node "$b/migration.mjs" "$kit/bin/fairyc" "$control" "$brownie" "$engine" "$work/migration.json" || status=$?
[[ $status == 1 || $status == 3 || $status == 7 ]]
test -s "$work/migration.json"
node "$b/migrate24.mjs" "$kit/bin/fairyc" "$control" "$engine" "$work/engine24" >"$work/effects24.json"
if (( ${#paired[@]} )); then
  test "$digest" = "$(jq -r .web24 "$kit/share/brownie/pair370.json")"
  test "$(git rev-parse HEAD)" = "$(cat "$kit/REVISION")"
  test "$(sha256sum <"$bundle/bundle.json" | cut -d" " -f1)" = "$(jq -r .controlManifest tools/dev/fairyc-brownie/pair370.json)"
  (cd "$bundle"; jq -r '.files|to_entries[]|select(.value.sha256)|.value.sha256+"  "+.key' bundle.json | sha256sum --strict --quiet -c -)
  bash "$b/test-web.sh" "$kit" "$work/engine24" "$brownie/tools/web" "$digest" "$work/web" 24 >"$work/build-web.log" 2>&1 &
  jobs=("$!")
  for p in native-o0 native reference; do
    "$kit/bin/fairyc-brownie" --"$p" "$work/engine24" "$work/objects/$p" &
    jobs+=("$!")
  done
  status=0
  for pid in "${jobs[@]}"; do wait "$pid" || status=$?; done
  test "$status" = 0
else
  for p in native-o0 native reference; do
    "$kit/bin/fairyc-brownie" --"$p" "$work/engine24" "$work/objects/$p"
  done
fi
bash "$b/link-native.sh" "$brownie" "$work/objects" "$work/linked"
bash "$b/test-native.sh" "$work/objects" "$work/linked" "$bundle/native"
bash "$b/test-observation.sh" "$kit" "$work/objects" "$work/linked" | tee "$work/interrupt.log"
node "$b/record-native.mjs" "$kit" "$control" "$bundle" "$work/objects" "$work/linked" "$work/brownie" --language24
candidate="$work/candidate"
manifest="$candidate/bundle.json"
if (( ${#paired[@]} )); then
  node "$b/web24.mjs" "$work/web" "$control" "$bundle/web/parity.json"
  node "$b/candidate.mjs" "$work" "$brownie" "$bundle"
  manifest="$work/pair.json"
else
  bash "$b/test-web.sh" "$kit" "$engine" "$brownie/tools/web" "$digest" "$work/web"
  mkdir -p "$candidate/.build/native"
  cp -a "$bundle/native" "$bundle/reference" "$candidate/"
  cp -a "$engine" "$candidate/.build/native/"
  node "$b/stage-web.mjs" "$bundle/web" "$work/web" "$candidate/web"
  (cd "$brownie"; python3 -B -c 'from tools.abi5.bundle import verify; from pathlib import Path; import sys; print(verify(Path(sys.argv[1])))' "$candidate")
fi
mkdir -p "$work/sprite/build"
cp -r examples/sprite_batch_v2/{fairy.toml,src,fixture.json,positions.mjs} "$work/sprite/"
(
 cd "$work/sprite"
 "$kit/bin/fairyc" experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
    --frame-buffer-v2 --export main::move_axis=fairy_step --release --bindings --output build/checked.zip
 unzip -q build/checked.zip -d build/checked
)
node "$brownie/tools/web/verify-sprite-frames.mjs" "$manifest" "$work/sprite/build/checked" "$work/sprite" | tee "$work/frames.log"
for p in native reference; do
  lib="$work/linked/$p"
  gcc -I"$bundle/native/include" "$b/stream.c" -L"$lib" -lbrownie -o "$lib/stream"
  LD_LIBRARY_PATH="$lib" "$lib/stream" >"$lib/stream.txt"
done
printf 'native=%s reference=%s\n' "$(cat "$work/linked/native/stream.txt")" "$(cat "$work/linked/reference/stream.txt")" >"$work/stream.log"
node "$b/gate.mjs" "$work" "${paired[@]}" | tee "$work/gate.json"
