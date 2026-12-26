#!/usr/bin/env bash
# Producer only. Run from a clean Fairy checkout on Linux x86-64.
set -euo pipefail
[[ ( $# == 4 || ( $# == 6 && $5 == --published ) ) && $(uname -sm) == 'Linux x86_64' ]]
brownie=$(realpath "$1")
bundle=$(realpath "$2")
control=$(realpath "$3")
out=$(realpath -m "$4")
revision=$(git rev-parse HEAD)
[[ -z $(git status --porcelain --untracked-files=all) ]]
mkdir "$out"
kit="$out/verification-sdk"
mkdir "$kit" "$kit/bin" "$kit/inputs" "$kit/brownie"
git archive "$revision" LICENSE NOTICE LICENSING.md THIRD_PARTY_NOTICES.md GO-LICENSE.txt LICENSE-LLVM-EXCEPTION \
  tools/verification-sdk/{README.md,verify.mjs} tools/consumer-v4/decision.mjs \
  tools/brownie-baseline/{review.mjs,migrate24.mjs,pair.mjs,run.mjs,scalar-rows.mjs,probe.c,ranges.c} \
  tools/dev/fairyc-brownie/{pair370,web370,web370-24,web370-24-loader}.json | tar -xf - -C "$kit"
mv "$kit"/tools/verification-sdk/README.md "$kit/"
if [[ $# == 6 ]]; then
  node tools/verification-sdk/published.mjs "$6" "$kit"
else
  go build -mod=readonly -trimpath -buildvcs=true -o "$kit/bin/fairyc" ./cmd/fairyc
fi
cp "$control" "$kit/inputs/control.json"
cp "$bundle/web/parity.json" "$kit/inputs/parity.json"
mkdir -p "$kit/inputs/engine/src"
cp "$bundle"/engine/fairy.{toml,lock} "$kit/inputs/engine/"
cp "$bundle"/engine/src/*.fy "$kit/inputs/engine/src/"
node tools/brownie-baseline/migrate24.mjs "$kit/bin/fairyc" "$control" "$kit/inputs/engine" "$out/stage" >"$out/effects.json"
bash tools/brownie-baseline/stage-host.sh "$brownie" "$out/stage"
mv "$out/stage/"{host,fairy.host.json} "$kit/inputs/"
git -C "$brownie" archive "$(jq -r .identity.revision "$control")" LICENSE NOTICE LICENSE-LLVM-EXCEPTION \
  THIRD_PARTY_NOTICES.md tools/abi5/cell_codec.h tests/embed/{abi5_cells.c,abi5_cells.mjs,abi5_reference.c} | tar -xf - -C "$kit/brownie"
gcc -std=c11 -fsyntax-only -I"$kit/inputs/host" "$kit"/brownie/tests/embed/*.c
[[ $revision == "$(git rev-parse HEAD)" && -z $(git status --porcelain --untracked-files=all) ]]
node tools/verification-sdk/seal.mjs "$kit" "$revision" "$bundle/bundle.json"
cd "$out"
tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner --mode='u+rwX,go+rX,go-w' -cf - verification-sdk | gzip -n >verification-sdk.tar.gz
sha256sum verification-sdk.tar.gz verification-sdk/manifest.json >SHA256SUMS
cat SHA256SUMS
