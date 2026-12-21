#!/bin/sh
set -eu
# Run from the Fairy C root. Pass the staged Brownie SDK source tree.
engine=${1:?expected path to Brownie engine directory}
out=${2:?expected fresh output directory}
emcc --version | head -1 | grep -F ' 3.1.69 ' >/dev/null
mkdir "$out"
go run ./tools/dev/fairyc-brownie "$engine" "$out"
cp examples/brownie_engine/host.c internal/cstdlib/stage0_text_view.c "$out/"
cp examples/brownie_engine/*.mjs "$out/"
cp internal/cdriver/browser_loader.mjs "$out/inspect.mjs"
cd "$out"
node build.mjs
node test.mjs
