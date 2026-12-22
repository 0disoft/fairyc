#!/bin/sh
# Run from the kit root. Finish the native lane before starting web tools.
set -eu
out=${1:?fresh absolute output directory}
case "$out" in /*) ;; *) exit 2;; esac
mkdir "$out"
tools=$PWD/tools/consumer-v4
(unset BROWNIE BROWNIE_SHA256 NODE_PATH; sh "$tools/native.sh" "$out/native")
sh "$tools/game.sh" "$out/web"
(cd "$out/web"; node "$tools/browser.cjs" --compare "$out/native/native.json" >web.json)
node "$tools/loop.mjs" "$out/native" "$out/web/web.json" >"$out/comparison.json"
cat "$out/comparison.json"
