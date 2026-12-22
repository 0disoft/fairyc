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
