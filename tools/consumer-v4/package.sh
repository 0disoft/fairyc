#!/bin/sh
# Producer only. Build the entire kit from one clean revision.
set -eu
out=${1:?new absolute directory}
case "$out" in /*) ;; *) exit 2;; esac
test -z "$(git status --porcelain --untracked-files=all)"
rev=$(git rev-parse HEAD)
mkdir "$out" "$out/kit" "$out/kit/bin"
git archive "$rev" LICENSE NOTICE LICENSING.md THIRD_PARTY_NOTICES.md GO-LICENSE.txt LICENSE-LLVM-EXCEPTION \
    tools/consumer-v4 examples/rv64_kernel examples/rv64_irq examples/rv64_mixed examples/sv39 examples/x86_64_kernel \
    examples/frame examples/scene examples/engine_math/src examples/engine_math/fairy.toml examples/batch examples/webgpu_submit examples/webgpu_move_x/sprite.wgsl >"$out/inputs.tar"
tar xf "$out/inputs.tar" -C "$out/kit"
mkdir -p "$out/kit/share/brownie"
git archive "$rev" examples/brownie_engine/host.c examples/brownie_engine/archive.mjs \
    examples/brownie_engine/client.mjs examples/brownie_engine/session.mjs examples/brownie_engine/worker.mjs \
    examples/brownie_engine/movement.mjs internal/cstdlib/stage0_text_view.c internal/cdriver/browser_loader.mjs >"$out/web.tar"
tar xf "$out/web.tar" -C "$out/kit/share/brownie" --strip-components=2
git show "$rev:tools/dev/fairyc-brownie/pair370.json" >"$out/kit/share/brownie/pair370.json"
git show "$rev:tools/dev/fairyc-brownie/web370-24.json" >"$out/kit/share/brownie/web370-24.json"
git show "$rev:tools/dev/fairyc-brownie/web370-24-loader.json" >"$out/kit/share/brownie/web370-24-loader.json"
git show "$rev:tools/dev/fairyc-brownie/web370.json" >"$out/kit/share/brownie/web370.json"
for cmd in fairyc fairyc-lsp probe fairyc-brownie; do
    pkg=./cmd/$cmd
    if [ "$cmd" = probe ]; then pkg=./tools/dev/fairyc-rv64-boot; fi
    if [ "$cmd" = fairyc-brownie ]; then pkg=./tools/dev/fairyc-brownie; fi
    go build -mod=readonly -trimpath -buildvcs=true -o "$out/kit/bin/$cmd" "$pkg"
done
test "$rev" = "$(git rev-parse HEAD)"
test -z "$(git status --porcelain --untracked-files=all)"
cd "$out/kit"
echo "$rev" >REVISION
bin/fairyc --version >IDENTITY
grep -Fx "revision: $rev" IDENTITY
grep -Fx "modified: false" IDENTITY
find . -type f ! -name SHA256SUMS -print0 | LC_ALL=C sort -z | xargs -0 sha256sum >SHA256SUMS
tar czf ../fairyc-consumer-linux-amd64.tar.gz .
cd ..
sha256sum fairyc-consumer-linux-amd64.tar.gz
